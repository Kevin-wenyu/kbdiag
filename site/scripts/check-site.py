#!/usr/bin/env python3
"""Build and validate bilingual sources, canonical cards and local output links."""
import argparse
import json
import math
import posixpath
import re
import subprocess
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

# Default fallback list; authoritative list is loaded from cmd/kbdiag/testdata/cli-manifest.json.
DEFAULT_COMMANDS = frozenset('status check session lock txn sql space object maint wal ha server'.split())
GROUP_ZH = {
    'entry': '总入口',
    'runtime': '运行与并发',
    'workload': '工作负载',
    'storage': '存储、对象与维护',
    'durability': '持久化与刷盘',
    'server': '复制与实例',
}
LEGACY = {
    'status': ('profile',),
    'session': ('sessions', 'waits', 'progress'),
    'lock': ('locks',),
    'sql': ('top',),
    'object': ('obj', 'table', 'top-objects', 'seq'),
    'maint': ('vacuum', 'freeze'),
    'wal': ('archive', 'checkpoint'),
    'ha': ('repl', 'slots', 'cluster'),
    'server': ('inst', 'params', 'license'),
}
CORE = {route: () for route in (
    '', 'docs/', 'docs/about/', 'docs/connection/', 'docs/get-started/',
    'docs/get-started/reading-results/', 'docs/scenarios/',
    'docs/scenarios/slow-sql/', 'docs/scenarios/lock-waits/',
    'docs/scenarios/disk-and-wal/', 'docs/scenarios/ha-and-replication/',
    'docs/scenarios/vacuum-and-freeze/', 'docs/scenarios/connections-and-sessions/',
    'docs/scenarios/patrol-and-inventory/',
    'docs/reference/', 'docs/cli-reference/', 'docs/command-matrix/',
    *(f'docs/reference/{command}/' for command in sorted(DEFAULT_COMMANDS)),
)}
MANIFEST_PATH = Path(__file__).resolve().parents[2] / 'cmd' / 'kbdiag' / 'testdata' / 'cli-manifest.json'
GOLDEN_CHECK_PATH = Path(__file__).resolve().parents[2] / 'internal' / 'scenario' / 'testdata' / 'check_warn_fail.txt.golden'
CASES_PATH = Path(__file__).resolve().parents[2] / 'e2e' / 'matrix' / 'cases.json'


def load_manifest_spec(manifest_path=MANIFEST_PATH):
    """Load canonical visible commands, groups, subcommands, and flags from cli-manifest.json."""
    if not manifest_path.is_file():
        return set(DEFAULT_COMMANDS), [], {}
    try:
        entries = json.loads(manifest_path.read_text())
    except (OSError, ValueError):
        return set(DEFAULT_COMMANDS), [], {}
    root = next((e for e in entries if e.get('path') == 'kbdiag'), {})
    visible_top = set()
    top_entries = []
    visible_subs = []
    for entry in entries:
        if entry.get('hidden'):
            continue
        parts = entry.get('path', '').split()
        if len(parts) == 2 and parts[0] == 'kbdiag':
            visible_top.add(parts[1])
            top_entries.append(entry)
        elif len(parts) >= 3 and parts[0] == 'kbdiag':
            visible_subs.append(entry)
    groups = []
    for g in root.get('groups') or []:
        cmds = [e['path'].split()[1] for e in top_entries if e.get('group') == g['id']]
        groups.append({'id': g['id'], 'title': g['title'], 'commands': cmds})
    return visible_top, groups, {'root': root, 'top': top_entries, 'subs': visible_subs}


COMMANDS = frozenset(load_manifest_spec()[0])


PLACEHOLDER_NAMES = (
    'pid', 'table', 'int64', 'signed-int64', 'name', 't', 'file', 'gid',
    'db', 'host', 'port', 'user', 'sec', 'n', 'queryid', 'negative',
    'root_pid', 'blocker_pid', 'id',
)
PLACEHOLDER_RE = re.compile(
    r'<(?:' + '|'.join(re.escape(x) for x in PLACEHOLDER_NAMES) + r')>',
    re.IGNORECASE,
)
# Exclude 'table' from HTML tag ban because Markdown tables render as HTML <table>.
HTML_PLACEHOLDER_TAGS = frozenset(PLACEHOLDER_NAMES) - {'table'}


def strip_markdown_code(text):
    """Remove frontmatter, fenced code blocks, and inline code spans."""
    if text.startswith('---\n'):
        parts = text.split('\n---\n', 1)
        if len(parts) == 2:
            text = parts[1]
    text = re.sub(r'```[\s\S]*?```', '', text)
    text = re.sub(r'``[\s\S]*?``', '', text)
    return re.sub(r'`[^`\n]+`', '', text)


def validate_manifest(manifest_path):
    errors = []
    if not manifest_path.is_file():
        return [f'Missing pinned CLI manifest: {manifest_path.name}']
    try:
        entries = json.loads(manifest_path.read_text())
    except (OSError, ValueError) as exc:
        return [f'Invalid CLI manifest {manifest_path.name}: {exc}']
    root = next((e for e in entries if e.get('path') == 'kbdiag'), None)
    if root is None or not root.get('groups') or not root.get('local_flags'):
        errors.append(f'Manifest missing root groups/global-flags metadata: {manifest_path.name}')
    group_ids = {g.get('id') for g in (root or {}).get('groups') or []}
    grouped_cmds = {gid: 0 for gid in group_ids}
    visible_top = set()
    for entry in entries:
        if entry.get('hidden'):
            continue
        parts = entry.get('path', '').split()
        if len(parts) == 2 and parts[0] == 'kbdiag':
            visible_top.add(parts[1])
            gid = entry.get('group')
            if gid not in group_ids:
                errors.append(f'Manifest command {parts[1]} has unknown group {gid!r}')
            else:
                grouped_cmds[gid] += 1
    for gid, count in grouped_cmds.items():
        if count == 0:
            errors.append(f'Manifest group {gid!r} has zero visible commands')
    if visible_top != COMMANDS:
        errors.append(
            f'Manifest command drift: missing={sorted(COMMANDS - visible_top)}, extra={sorted(visible_top - COMMANDS)}'
        )
    return errors


def _split_group_sections(text):
    """Return ordered list of (heading_title, group_index, body) for ## ... {#group-N} sections."""
    matches = list(re.finditer(r'(?m)^## (.+?) \{#group-(\d+)\}\s*$', text))
    sections = []
    for i, m in enumerate(matches):
        start = m.end()
        end = matches[i + 1].start() if i + 1 < len(matches) else len(text)
        sections.append((m.group(1), int(m.group(2)), text[start:end]))
    return sections


def validate_reconciliation(repo_root, manifest_path=MANIFEST_PATH, golden_path=GOLDEN_CHECK_PATH):
    """Verify home cards, group overview pages, CLI reference, prose pages, and README match cli-manifest.json."""
    errors = []
    visible_top, groups, details = load_manifest_spec(manifest_path)
    if not groups:
        return [f'Cannot reconcile without groups in {manifest_path.name}']

    expected_count = len(visible_top)
    expected_groups = len(groups)
    expected_code_bytes = None
    if golden_path is not None:
        if not golden_path.is_file():
            errors.append(f'Missing golden fixture: {golden_path.name}')
        else:
            expected_code_bytes = golden_path.read_bytes()

    # 1. Home YAML cards, hero lead, and code-plate golden parity
    for lang, rel in (('en', 'data/home/en.yaml'), ('zh', 'data/home/zh.yaml')):
        path = repo_root / rel
        if not path.is_file():
            errors.append(f'Missing home data file: {rel}')
            continue
        try:
            data = json.loads(path.read_text())
        except (OSError, ValueError) as exc:
            errors.append(f'Invalid home data {rel}: {exc}')
            continue
        if expected_code_bytes is not None:
            code = data.get('code-plate', {}).get('code')
            if not isinstance(code, str):
                errors.append(f'{rel}: code-plate.code missing or not a string')
            else:
                got_bytes = code.encode('utf-8')
                if got_bytes != expected_code_bytes:
                    errors.append(
                        f'{rel}: code-plate.code byte mismatch with {golden_path.name} '
                        f'(got {len(got_bytes)} bytes, want {len(expected_code_bytes)} bytes)'
                    )
        lead = data.get('hero', {}).get('lead', '')
        lead_token = f'{expected_count} canonical commands' if lang == 'en' else f'{expected_count} 个规范命令'
        if lead_token not in lead:
            errors.append(f'{rel}: hero.lead missing {lead_token!r}')
        cards = data.get('cards', {})
        title = cards.get('title', '')
        if str(expected_count) not in title or str(expected_groups) not in title:
            errors.append(f'{rel}: cards.title {title!r} must reflect {expected_count} commands and {expected_groups} groups')
        items = cards.get('items') or []
        if len(items) != expected_groups:
            errors.append(f'{rel}: cards.items count {len(items)} != {expected_groups}')
            continue
        for idx, (item, grp) in enumerate(zip(items, groups)):
            want_title = grp['title'] if lang == 'en' else GROUP_ZH.get(grp['id'], '')
            want_url = f'docs/reference/#group-{idx}'
            if item.get('title') != want_title:
                errors.append(f'{rel}: card[{idx}] title {item.get("title")!r} != {want_title!r}')
            if item.get('url') != want_url:
                errors.append(f'{rel}: card[{idx}] url {item.get("url")!r} != {want_url!r}')
            desc = item.get('desc', '')
            if not isinstance(desc, str) or ' — ' not in desc:
                errors.append(f'{rel}: card[{idx}] desc {desc!r} missing " — " summary separator')
                continue
            cmd_part, note = desc.split(' — ', 1)
            if not note.strip():
                errors.append(f'{rel}: card[{idx}] desc {desc!r} has empty summary after " — "')
            raw_cmds = [c.strip() for c in cmd_part.split(',')]
            if any(not c for c in raw_cmds):
                errors.append(f'{rel}: card[{idx}] desc {desc!r} has empty command entry')
            elif raw_cmds != grp['commands']:
                errors.append(f'{rel}: card[{idx}] commands {raw_cmds} != {grp["commands"]}')

    # 2. Scoped per-section check for canonical group overview pages (reference/_index)
    for rel, lang in (
        ('content/docs/reference/_index.md', 'en'),
        ('content/docs/reference/_index.zh.md', 'zh'),
    ):
        path = repo_root / rel
        if not path.is_file():
            errors.append(f'Missing overview page: {rel}')
            continue
        text = path.read_text()
        sections = _split_group_sections(text)
        if len(sections) != expected_groups:
            errors.append(f'{rel}: expected {expected_groups} group sections, got {len(sections)}')
            continue
        for idx, ((sec_title, sec_idx, sec_body), grp) in enumerate(zip(sections, groups)):
            want_title = grp['title'] if lang == 'en' else GROUP_ZH.get(grp['id'], '')
            if sec_idx != idx or sec_title != want_title:
                errors.append(f'{rel}: section {idx} is {sec_title!r} (#group-{sec_idx}), want {want_title!r} (#group-{idx})')
            got_cmds = re.findall(r'relref\s+"/docs/reference/([a-z-]+)"', sec_body)
            if got_cmds != grp['commands']:
                errors.append(f'{rel}: group-{idx} commands {got_cmds} != {grp["commands"]}')

    # 3. Auto-generated CLI reference pages (scoped sections, global flags, subcommands, and local flag defaults)
    root_entry = details.get('root') or {}
    subs_by_cmd = {}
    for sub in details.get('subs', []):
        subs_by_cmd.setdefault(sub['path'].split()[1], []).append(sub)
    top_by_cmd = {e['path'].split()[1]: e for e in details.get('top', [])}

    for rel, lang in (
        ('content/docs/cli-reference.md', 'en'),
        ('content/docs/cli-reference.zh.md', 'zh'),
    ):
        path = repo_root / rel
        if not path.is_file():
            errors.append(f'Missing CLI reference page: {rel}')
            continue
        text = path.read_text()
        for gf in root_entry.get('local_flags') or []:
            short_cell = f'`-{gf["shorthand"]}`' if gf.get('shorthand') else '—'
            default_cell = f'`{gf["default"]}`' if gf.get('default') else '—'
            row_prefix = f'| `--{gf["name"]}` | {short_cell} | {default_cell} |'
            if row_prefix not in text:
                errors.append(f'{rel}: missing or drifted global flag row {row_prefix}')

        sections = _split_group_sections(text)
        if len(sections) != expected_groups:
            errors.append(f'{rel}: expected {expected_groups} group sections, got {len(sections)}')
            continue
        for idx, ((sec_title, sec_idx, sec_body), grp) in enumerate(zip(sections, groups)):
            want_title = grp['title'] if lang == 'en' else GROUP_ZH.get(grp['id'], '')
            if sec_idx != idx or sec_title != want_title:
                errors.append(f'{rel}: section {idx} is {sec_title!r} (#group-{sec_idx}), want {want_title!r} (#group-{idx})')
            got_cmds = re.findall(r'(?m)^### `([a-z-]+)`', sec_body)
            if got_cmds != grp['commands']:
                errors.append(f'{rel}: group-{idx} command headings {got_cmds} != {grp["commands"]}')
            for cmd in grp['commands']:
                entry = top_by_cmd[cmd]
                for lf in entry.get('local_flags') or []:
                    default_cell = _display_flag_default(lf)
                    row_prefix = f'| `{entry["path"]}` | `--{lf["name"]}` | {default_cell} |'
                    if row_prefix not in sec_body:
                        errors.append(f'{rel}: group-{idx} missing or drifted flag row {row_prefix}')
                for sub in subs_by_cmd.get(cmd, []):
                    if not re.search(rf'`{re.escape(sub["path"])}(?:\s|`|\))', sec_body):
                        errors.append(f'{rel}: group-{idx} missing subcommand {sub["path"]}')
                    for lf in sub.get('local_flags') or []:
                        default_cell = _display_flag_default(lf)
                        row_prefix = f'| `{sub["path"]}` | `--{lf["name"]}` | {default_cell} |'
                        if row_prefix not in sec_body:
                            errors.append(f'{rel}: group-{idx} missing or drifted subcommand flag row {row_prefix}')

    # 4. Structural navigation links on docs/_index and get-started/_index
    required_docs_links = (
        '/docs/about',
        '/docs/get-started',
        '/docs/connection',
        '/docs/scenarios',
        '/docs/reference',
        '/docs/cli-reference',
        '/docs/command-matrix',
    )
    for rel in ('content/docs/_index.md', 'content/docs/_index.zh.md'):
        path = repo_root / rel
        if not path.is_file():
            errors.append(f'Missing docs index page: {rel}')
            continue
        t = path.read_text()
        if '/docs/features' in t:
            errors.append(f'{rel}: must not link to removed /docs/features section')
        for target_ref in required_docs_links:
            if f'relref "{target_ref}"' not in t and f"relref '{target_ref}'" not in t:
                errors.append(f'{rel}: missing structural link to {target_ref}')

    required_gs_links = (
        '/docs/get-started/reading-results',
        '/docs/connection',
        '/docs/reference',
    )
    for rel in ('content/docs/get-started/_index.md', 'content/docs/get-started/_index.zh.md'):
        path = repo_root / rel
        if not path.is_file():
            errors.append(f'Missing get-started page: {rel}')
            continue
        t = path.read_text()
        for target_ref in required_gs_links:
            if f'relref "{target_ref}"' not in t and f"relref '{target_ref}'" not in t:
                errors.append(f'{rel}: missing structural link to {target_ref}')

    return errors


def _display_flag_default(lf):
    if lf.get('name') == 'sql-len' and lf.get('default') == '-1':
        return '`auto`'
    return f'`{lf["default"]}`' if lf.get('default') else '—'


ENUM_VALUES = {
    (None, 'sslmode'): frozenset({'', 'disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full'}),
    ('kbdiag session', 'sort'): frozenset({'', 'xact', 'query'}),
    ('kbdiag session', 'state'): frozenset({'', 'active', 'idle', 'idle-in-txn', 'waiting'}),
    ('kbdiag sql', 'by'): frozenset({'time', 'mean', 'calls', 'io', 'temp'}),
    ('kbdiag sql top', 'by'): frozenset({'time', 'mean', 'calls', 'io', 'temp'}),
    ('kbdiag top', 'by'): frozenset({'time', 'mean', 'calls', 'io', 'temp'}),
    ('kbdiag object table', 'by'): frozenset({'size', 'rows', 'dead', 'seq_scan'}),
    ('kbdiag object partition', 'by'): frozenset({'leaves', 'size'}),
    ('kbdiag object partition', 'group-by'): frozenset({'', 'schema'}),
    ('kbdiag object index', 'by'): frozenset({'size', 'scans'}),
}

SIGNED_VALUE_FLAGS = frozenset({'id', 'sql-len', 'min-xact-age', 'limit', 'events-limit'})
GO_BOOL_TRUE = frozenset({'1', 't', 'T', 'TRUE', 'true', 'True'})
GO_BOOL_FALSE = frozenset({'0', 'f', 'F', 'FALSE', 'false', 'False'})
GO_DURATION_RE = re.compile(r'^[+-]?(?:0|(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+$')
GO_DURATION_PART_RE = re.compile(r'(\d+(?:\.\d*)?|\.\d+)(ns|us|µs|μs|ms|s|m|h)')
GO_DURATION_UNITS_NS = {
    'ns': 1,
    'us': 1_000,
    'µs': 1_000,
    'μs': 1_000,
    'ms': 1_000_000,
    's': 1_000_000_000,
    'm': 60 * 1_000_000_000,
    'h': 3600 * 1_000_000_000,
}
INT32_MAX = (1 << 31) - 1
INT64_MIN = -(1 << 63)
INT64_MAX = (1 << 63) - 1
UINT64_MAX = (1 << 64) - 1
LONG_FLAG_TOKEN_RE = re.compile(r'^--[a-z0-9][a-z0-9-]*$')
ANGLE_PLACEHOLDER_RE = re.compile(r'^<[A-Za-z][A-Za-z0-9_./| -]*>$')
BRACKET_PLACEHOLDER_RE = re.compile(r'^\[[A-Za-z][A-Za-z0-9_./| -]*\]$')
MATRIX_TOKEN_RE = re.compile(r'^\{\{(?:WAIT_PID|BLOCKER_PID|SLOT_XMIN|TOP_QUERYID)\}\}$')


def _is_placeholder_value(val):
    if not val:
        return False
    return bool(
        ANGLE_PLACEHOLDER_RE.fullmatch(val)
        or BRACKET_PLACEHOLDER_RE.fullmatch(val)
        or MATRIX_TOKEN_RE.fullmatch(val)
    )


def _is_decimal_int64(val):
    if not re.fullmatch(r'[+-]?\d+', val):
        return False
    n = int(val, 10)
    return INT64_MIN <= n <= INT64_MAX


def _parse_go_duration_ns(val):
    """Parse a Go time.ParseDuration string into nanoseconds, or return None if invalid."""
    if not GO_DURATION_RE.fullmatch(val):
        return None
    if val in ('0', '+0', '-0'):
        return 0
    sign = -1 if val.startswith('-') else 1
    body = val[1:] if val[0] in '+-' else val
    total = 0.0
    pos = 0
    for m in GO_DURATION_PART_RE.finditer(body):
        if m.start() != pos:
            return None
        total += float(m.group(1)) * GO_DURATION_UNITS_NS[m.group(2)]
        pos = m.end()
    if pos != len(body):
        return None
    return sign * total


def _resolve_flag_token(fl, short_flags):
    """Resolve a raw flag token strictly: --name (exact double dash) or declared single-dash shorthand."""
    if fl.startswith('--'):
        if not LONG_FLAG_TOKEN_RE.fullmatch(fl):
            return None
        return fl[2:]
    if fl.startswith('-'):
        return short_flags.get(fl)
    return None


_FENCE_OPEN_RE = re.compile(r'^ {0,3}(`{3,}|~{3,})(.*)$')
_FENCE_CLOSE_RE = re.compile(r'^ {0,3}(`{3,}|~{3,})[ \t]*$')
_ANGLE_PLACEHOLDER_PREFIX_RE = re.compile(r'^<[A-Za-z][A-Za-z0-9_./| -]*>')
_SHELL_REDIR_OP_RE = re.compile(r'^(?:(?:\d+)?(?:>>|>&|<&|<>|>\||<<-?|>|<)|&>>?)')
_ENV_ASSIGN_RE = re.compile(r'^[A-Za-z_][A-Za-z0-9_]*=')
_KBDIAG_BIN_RE = re.compile(r'^(?:~/|\./)?kbdiag$')
_SHELL_FENCE_LANGS = frozenset({'', 'bash', 'sh', 'shell', 'zsh', 'console'})


def _fence_lang(info_str):
    """Extract normalized primary language from a Markdown fence info string (e.g. 'bash {linenos=true}' -> 'bash')."""
    m = re.match(r'^([A-Za-z0-9_+-]+)', info_str.strip())
    return m.group(1).lower() if m else ''


def _parse_fence_open(line):
    """Return (fence_char, fence_len, fence_lang) if raw line opens a CommonMark fenced block (0-3 spaces indent), else None."""
    m = _FENCE_OPEN_RE.match(line)
    if not m:
        return None
    marker, info = m.group(1), m.group(2)
    fchar = marker[0]
    if fchar == '`' and '`' in info:
        return None
    return fchar, len(marker), _fence_lang(info)


def _is_fence_close(line, fence_char, fence_len):
    """Return True if raw line closes a fenced block opened with (fence_char, fence_len) (0-3 spaces indent)."""
    m = _FENCE_CLOSE_RE.match(line)
    if not m:
        return False
    marker = m.group(1)
    return marker[0] == fence_char and len(marker) >= fence_len


def _iter_shell_fence_commands(fence_lines, is_console=False):
    """Assemble logical shell commands from (lineno, line) pairs, honoring quotes, comments, and backslash continuations."""
    buf = []
    start_lineno = None
    quote = None
    for lineno, line in fence_lines:
        if is_console and not buf and not re.match(r'^\s*\$\s+', line):
            continue
        if start_lineno is None:
            start_lineno = lineno
        i = 0
        n = len(line)
        continued = False
        in_comment = False
        while i < n:
            ch = line[i]
            if quote == "'":
                if ch == "'":
                    quote = None
                i += 1
            elif quote == '"':
                if ch == '\\':
                    if i + 1 == n:
                        continued = True
                        break
                    i += 2
                    continue
                if ch == '"':
                    quote = None
                i += 1
            else:
                if ch == '#' and (i == 0 or line[i - 1].isspace() or line[i - 1] in ';|&'):
                    in_comment = True
                    break
                if ch == '\\':
                    if i + 1 == n:
                        continued = True
                        break
                    i += 2
                    continue
                if ch in ("'", '"'):
                    quote = ch
                i += 1
        if continued and not in_comment:
            buf.append(line[:-1])
            continue
        buf.append(line)
        if quote is not None:
            buf.append('\n')
            continue
        cmd = ''.join(buf).strip()
        if cmd:
            yield start_lineno, cmd
        buf = []
        start_lineno = None
    if buf:
        cmd = ''.join(buf).strip()
        if cmd:
            yield start_lineno, cmd


def _split_shell_segments(line):
    """Split a shell command line on &&, ||, ;, | outside quotes and unquoted backslash escapes."""
    segs = []
    cur = []
    quote = None
    i = 0
    n = len(line)
    while i < n:
        ch = line[i]
        if quote:
            cur.append(ch)
            if ch == '\\' and quote == '"' and i + 1 < n:
                cur.append(line[i + 1])
                i += 2
                continue
            if ch == quote:
                quote = None
            i += 1
        elif ch == '\\':
            cur.append(ch)
            if i + 1 < n:
                cur.append(line[i + 1])
                i += 2
            else:
                i += 1
        elif ch == '#' and (not cur or cur[-1].isspace() or cur[-1] in ';|&'):
            break
        elif ch in ("'", '"'):
            quote = ch
            cur.append(ch)
            i += 1
        elif line[i:i + 2] in ('&&', '||'):
            seg = ''.join(cur).strip()
            if seg:
                segs.append(seg)
            cur = []
            i += 2
        elif ch == '|' and cur and cur[-1] == '>':
            cur.append(ch)
            i += 1
        elif ch in (';', '|'):
            seg = ''.join(cur).strip()
            if seg:
                segs.append(seg)
            cur = []
            i += 1
        else:
            cur.append(ch)
            i += 1
    tail = ''.join(cur).strip()
    if tail:
        segs.append(tail)
    return segs


def _read_shell_word(seg, i):
    """Read one POSIX-style shell word starting at index i, stopping at whitespace or unquoted redirection."""
    n = len(seg)
    buf = []
    quote = None
    saw_quote = False
    while i < n:
        ch = seg[i]
        if quote:
            if ch == '\\' and quote == '"' and i + 1 < n and seg[i + 1] in ('"', '\\', '$', '`'):
                buf.append(seg[i + 1])
                i += 2
                continue
            if ch == quote:
                quote = None
                i += 1
                continue
            buf.append(ch)
            i += 1
        elif ch.isspace():
            break
        elif ch == '\\':
            if i + 1 < n:
                buf.append(seg[i + 1])
                i += 2
            else:
                buf.append(ch)
                i += 1
        elif ch in ("'", '"'):
            quote = ch
            saw_quote = True
            i += 1
        elif ch == '<':
            pm = _ANGLE_PLACEHOLDER_PREFIX_RE.match(seg[i:])
            if pm:
                buf.append(pm.group(0))
                i += pm.end()
                continue
            break
        elif ch == '>':
            break
        elif ch == '&' and i + 1 < n and seg[i + 1] == '>':
            break
        else:
            buf.append(ch)
            i += 1
    parse_err = f'unterminated quote {quote!r}' if quote is not None else None
    return ''.join(buf), i, saw_quote, parse_err


def _extract_command_argv(seg):
    """Tokenize a single shell command segment, stripping only unquoted redirections and leading env vars."""
    s = re.sub(r'^\s*\$\s+', '', seg).strip()
    argv = []
    parse_err = None
    i = 0
    n = len(s)
    skip_next_word = False
    while i < n:
        while i < n and s[i].isspace():
            i += 1
        if i >= n:
            break
        # Do not mistake angle-bracket documentation placeholders (<pid>, <file>) for input redirection.
        if not (s[i] == '<' and _ANGLE_PLACEHOLDER_PREFIX_RE.match(s[i:])):
            rm = _SHELL_REDIR_OP_RE.match(s[i:])
            if rm:
                if skip_next_word and parse_err is None:
                    parse_err = 'redirection missing target'
                i += rm.end()
                if i < n and not s[i].isspace():
                    target, i, saw_q, werr = _read_shell_word(s, i)
                    if werr and parse_err is None:
                        parse_err = werr
                    if not target and not saw_q and parse_err is None:
                        parse_err = f'redirection {rm.group(0)!r} missing target'
                else:
                    skip_next_word = True
                continue
        word, i, saw_quote, werr = _read_shell_word(s, i)
        if werr and parse_err is None:
            parse_err = werr
        if skip_next_word:
            skip_next_word = False
            continue
        if word or saw_quote:
            argv.append(word)
    if skip_next_word and parse_err is None:
        parse_err = 'redirection missing target'
    while argv and _ENV_ASSIGN_RE.match(argv[0]):
        argv.pop(0)
    return argv, parse_err


def _extract_kbdiag_segments(raw_line):
    """Extract all (segment_text, argv, parse_err) triples whose command word is kbdiag from a logical shell command."""
    found = []
    for seg in _split_shell_segments(raw_line):
        argv, parse_err = _extract_command_argv(seg)
        if argv and _KBDIAG_BIN_RE.fullmatch(argv[0]):
            found.append((seg, argv, parse_err))
    return found


def _validate_typed_flag_value(fl, fn, ftype, val, canon, source_label, raw_cmd):
    """Validate concrete flag value against pflag/Go type and runtime range semantics."""
    if val is None or _is_placeholder_value(val):
        return None
    if ftype == 'bool':
        if val not in GO_BOOL_TRUE and val not in GO_BOOL_FALSE:
            return f'{source_label}: invalid boolean value {val!r} for {fl} on {canon!r} in {raw_cmd!r}'
    elif ftype in ('int', 'int64', 'uint', 'uint64'):
        if not re.fullmatch(r'[+-]?\d+', val):
            return f'{source_label}: invalid integer value {val!r} for {fl} on {canon!r} in {raw_cmd!r}'
        ival = int(val, 10)
        if fn == 'port' and not (1 <= ival <= 65535):
            return f'{source_label}: --port must be in 1..65535, got {ival} in {raw_cmd!r}'
        if fn in ('sql-len', 'limit', 'events-limit') and ival < 0:
            return f'{source_label}: {fl} must be non-negative, got {ival} in {raw_cmd!r}'
        if fn == 'exact-budget' and ival <= 0:
            return f'{source_label}: {fl} must be positive, got {ival} in {raw_cmd!r}'
    elif ftype == 'float64':
        try:
            fval = float(val)
            if not math.isfinite(fval):
                return f'{source_label}: non-finite float value {val!r} for {fl} on {canon!r} in {raw_cmd!r}'
        except ValueError:
            return f'{source_label}: invalid float value {val!r} for {fl} on {canon!r} in {raw_cmd!r}'
        if fn in ('min-xact-age', 'idle-in-txn-warn', 'lock-wait-warn', 'xact-warn', 'prepared-warn') and fval < 0:
            return f'{source_label}: {fl} must be non-negative, got {val!r} in {raw_cmd!r}'
    elif ftype == 'duration':
        ns = _parse_go_duration_ns(val)
        if ns is None:
            return f'{source_label}: invalid duration value {val!r} for {fl} on {canon!r} in {raw_cmd!r}'
        if fn in ('timeout', 'total-timeout') and ns <= 0:
            return f'{source_label}: {fl} must be positive, got {val!r} in {raw_cmd!r}'
        if fn == 'duration' and not (1_000_000_000 <= ns <= 60_000_000_000):
            return f'{source_label}: --duration must be between 1s and 60s, got {val!r} in {raw_cmd!r}'

    if fn == 'xid':
        if not re.fullmatch(r'\d+', val) or not (1 <= int(val, 10) <= UINT64_MAX):
            return f'{source_label}: --xid must be a positive uint64, got {val!r} in {raw_cmd!r}'
    if fn == 'gid' and not val.strip():
        return f'{source_label}: --gid must not be empty in {raw_cmd!r}'
    return None


def _build_cli_spec(entries):
    """Build machine-readable command routes, segment aliases, flag types, shorthands, and arity from cli-manifest.json."""
    entries_by_path = {}
    children = {}
    flag_types = {'help': 'bool', 'version': 'bool'}
    short_flags = {'-v': 'version'}
    root_flags = {'help', 'version'}

    for entry in entries:
        cpath = entry['path']
        flags = set(entry.get('flags') or []) | {'help'}
        if cpath == 'kbdiag':
            root_flags |= flags
        use = entry.get('use') or ''
        max_args = 1 if ('[' in use or '<' in use) else 0
        info = {
            'canonical_path': cpath,
            'hidden': bool(entry.get('hidden')),
            'flags': flags,
            'max_args': max_args,
        }
        entries_by_path[cpath] = info
        parts = cpath.split()
        if len(parts) >= 2:
            parent = ' '.join(parts[:-1])
            children.setdefault(parent, {})[parts[-1]] = cpath
            for alias in (entry.get('aliases') or []):
                children.setdefault(parent, {})[alias] = cpath
        for lf in entry.get('local_flags') or []:
            fname = lf['name']
            ftype = lf.get('type')
            if ftype:
                flag_types[fname] = ftype
            elif fname not in flag_types:
                flag_types[fname] = 'bool' if lf.get('default') in ('false', 'true') else 'string'
            if lf.get('shorthand'):
                short_flags['-' + lf['shorthand']] = fname

    return {
        'entries': entries_by_path,
        'children': children,
        'flag_types': flag_types,
        'short_flags': short_flags,
        'root_flags': root_flags,
    }


def _validate_single_cli_invocation_argv(argv, raw_cmd, cli_spec, source_label, allow_hidden=False):
    """Strictly validate one parsed kbdiag argv against manifest routes, flag types, ranges, and constraints."""
    if not argv or not _KBDIAG_BIN_RE.fullmatch(argv[0]):
        return None
    toks = argv[1:]
    if not toks or toks[0] == '...' or toks[0].startswith('<'):
        return None

    entries = cli_spec['entries']
    children = cli_spec['children']
    flag_types = cli_spec['flag_types']
    short_flags = cli_spec['short_flags']
    root_flags = cli_spec['root_flags']

    used_flags = []  # list of (raw_flag, canonical_name, value_or_None)
    cur_canon = 'kbdiag'
    has_route = False
    pos_args = []
    i = 0
    while i < len(toks):
        t = toks[i]
        if t == '--':
            pos_args.extend(toks[i + 1:])
            break
        if t.startswith('-') and t != '-':
            if '=' in t:
                fl, val = t.split('=', 1)
                fname = _resolve_flag_token(fl, short_flags)
                if fname is None:
                    return f'{source_label}: invalid flag syntax {fl!r} in {raw_cmd!r}'
                used_flags.append((fl, fname, val))
                i += 1
                continue
            fl = t
            fname = _resolve_flag_token(fl, short_flags)
            if fname is None:
                return f'{source_label}: invalid flag syntax {fl!r} in {raw_cmd!r}'
            ftype = flag_types.get(fname)
            if ftype and ftype != 'bool':
                if i + 1 >= len(toks) or toks[i + 1] == '--':
                    return f'{source_label}: flag {fl!r} requires a value in {raw_cmd!r}'
                nxt = toks[i + 1]
                if nxt.startswith('-') and not (fname in SIGNED_VALUE_FLAGS and re.fullmatch(r'-\d+', nxt)):
                    return f'{source_label}: flag {fl!r} requires a value before {nxt!r} in {raw_cmd!r}'
                used_flags.append((fl, fname, nxt))
                i += 2
                continue
            used_flags.append((fl, fname, None))
            i += 1
            continue

        nxt_canon = None if pos_args else children.get(cur_canon, {}).get(t)
        if nxt_canon is not None:
            cur_canon = nxt_canon
            has_route = True
            i += 1
            continue

        if not has_route:
            return f'{source_label}: unknown command route {"kbdiag " + t!r} in {raw_cmd!r}'

        cur_info = entries.get(cur_canon)
        if cur_info and cur_info['max_args'] > 0:
            pos_args.append(t)
            i += 1
            continue
        return f'{source_label}: unknown subcommand or unexpected argument {t!r} for {cur_canon!r} in {raw_cmd!r}'

    if not has_route:
        root_vals = {}
        for fl, fn, val in used_flags:
            if fn not in root_flags:
                return f'{source_label}: unknown root flag {fl!r} in {raw_cmd!r}'
            terr = _validate_typed_flag_value(fl, fn, flag_types.get(fn), val, 'kbdiag', source_label, raw_cmd)
            if terr:
                return terr
            root_vals[fn] = val
        help_on = 'help' in root_vals and (root_vals['help'] is None or root_vals['help'] in GO_BOOL_TRUE)
        ver_on = 'version' in root_vals and (root_vals['version'] is None or root_vals['version'] in GO_BOOL_TRUE)
        if help_on or ver_on:
            return None
        return f'{source_label}: unrecognized root invocation {raw_cmd!r}'

    info = entries.get(cur_canon)
    if info is None:
        return f'{source_label}: unknown command route {cur_canon!r} in {raw_cmd!r}'
    if not allow_hidden and info['hidden']:
        return f'{source_label}: hidden compatibility command {cur_canon!r} disallowed in prose/examples ({raw_cmd!r})'

    canon = info['canonical_path']
    allowed = info['flags']
    used_fnames = set()
    flag_vals = {}
    for fl, fn, val in used_flags:
        if fn == 'version':
            return f'{source_label}: {fl} is root-only, invalid on {canon!r}'
        if fn not in allowed:
            return f'{source_label}: unknown flag {fl!r} for {canon!r} in {raw_cmd!r}'
        used_fnames.add(fn)
        flag_vals[fn] = val
        terr = _validate_typed_flag_value(fl, fn, flag_types.get(fn), val, canon, source_label, raw_cmd)
        if terr:
            return terr
        if val is not None and not _is_placeholder_value(val):
            enum_allowed = ENUM_VALUES.get((canon, fn)) or ENUM_VALUES.get((None, fn))
            if enum_allowed is not None and val not in enum_allowed:
                return f'{source_label}: invalid value {val!r} for {fl} on {canon!r} (allowed: {sorted(enum_allowed)})'

    help_enabled = 'help' in used_fnames and (
        flag_vals.get('help') is None or flag_vals['help'] in GO_BOOL_TRUE
    )
    if help_enabled:
        return None

    if len(pos_args) > info['max_args']:
        return f'{source_label}: too many positional arguments ({len(pos_args)} > {info["max_args"]}) for {canon!r} in {raw_cmd!r}'

    if canon in ('kbdiag session', 'kbdiag lock', 'kbdiag locks') and pos_args:
        pid_raw = pos_args[0]
        if not _is_placeholder_value(pid_raw):
            if not re.fullmatch(r'\d+', pid_raw) or not (1 <= int(pid_raw, 10) <= INT32_MAX):
                return f'{source_label}: pid must be a positive int32, got {pid_raw!r} on {canon!r} in {raw_cmd!r}'

    if canon == 'kbdiag sql show':
        if 'id' in used_fnames and pos_args:
            return f'{source_label}: --id and positional query ID are mutually exclusive on {canon!r} in {raw_cmd!r}'
        if 'id' not in used_fnames and not pos_args:
            return f'{source_label}: {canon!r} requires --id=<signed-int64> or one positional query ID in {raw_cmd!r}'
        raw_id = flag_vals['id'] if 'id' in used_fnames else pos_args[0]
        if raw_id is None or (not _is_placeholder_value(raw_id) and not _is_decimal_int64(raw_id)):
            return f'{source_label}: query ID must be a decimal signed int64, got {raw_id!r} in {raw_cmd!r}'

    if canon == 'kbdiag txn' and 'xid' in used_fnames and 'gid' in used_fnames:
        return f'{source_label}: --xid and --gid are mutually exclusive on {canon!r} in {raw_cmd!r}'

    if canon == 'kbdiag object table':
        if pos_args:
            bad = sorted(used_fnames & {'exact', 'exact-budget', 'limit', 'by', 'partitioned'})
            if bad:
                return f'{source_label}: list-only flags {bad} cannot be used with single-table target on {canon!r} in {raw_cmd!r}'
        elif 'catalog-only' in used_fnames:
            return f'{source_label}: --catalog-only requires a single-table target on {canon!r} in {raw_cmd!r}'

    if canon == 'kbdiag object index' and pos_args:
        bad = sorted(used_fnames & {'unused', 'invalid'})
        if bad:
            return f'{source_label}: list-only flags {bad} cannot be used with single-index target on {canon!r} in {raw_cmd!r}'

    all_schemas_enabled = 'all-schemas' in used_fnames and (
        flag_vals.get('all-schemas') is None or flag_vals['all-schemas'] in GO_BOOL_TRUE
    )
    if 'schema' in used_fnames and all_schemas_enabled:
        return f'{source_label}: --schema and --all-schemas are mutually exclusive on {canon!r} in {raw_cmd!r}'

    return None


def _validate_cli_invocation(raw_cmd, cli_spec, source_label, allow_hidden=False):
    """Validate every 'kbdiag ...' command segment in a single or compound shell command line."""
    for seg, argv, parse_err in _extract_kbdiag_segments(raw_cmd):
        if parse_err:
            return f'{source_label}: shell syntax error ({parse_err}) in {seg!r}'
        err = _validate_single_cli_invocation_argv(argv, seg, cli_spec, source_label, allow_hidden=allow_hidden)
        if err:
            return err
    return None


MATRIX_ROW_RE = re.compile(r'^\|\s*`([^`|]+)`\s*\|\s*`([^`\n]+)`\s*\|')
SCOPED_FLAG_ROW_RE = re.compile(r'^\|\s*`(kbdiag(?:\s+[a-z-]+)+)`\s*\|\s*`(-+[a-z0-9-]+)`\s*\|(.*)$')
_PROSE_LIST_SEP = r'(?:,\s*(?:and|or)|,|/|and|or|和|与|、)'
PROSE_ROUTE_FLAG_RE = re.compile(
    rf'(`[^`\n]+`(?:\s*{_PROSE_LIST_SEP}\s*`[^`\n]+`)*)'
    r'\s*(?:(?:both|all|also|均|都|皆)\s*)?(?:takes?|accepts?|supports?|支持)\s*'
    rf'(`--[a-z0-9][a-z0-9-]*`(?:\s*{_PROSE_LIST_SEP}\s*`--[a-z0-9][a-z0-9-]*`)*)'
)


_MERMAID_QUOTED_RE = re.compile(r'"([^"\n]*)"')
_MERMAID_OUTER_SPLIT_RE = re.compile(r'(?:-->|-.->|==>|(?<=\s)---(?=\s)|^---(?=\s)|(?<=\s)---$|[\[\]{}()])')
_MERMAID_LABEL_SPLIT_RE = re.compile(
    r'(?:,\s+|'
    r'[，。](?![A-Za-z0-9_.-])|'
    r'[&;|、；（）()\[\]{}]+|'
    r'(?:与|或|并|和)(?=\s*kbdiag(?=$|\s))|'
    r'\s+(?:与|或|并|和)\s+)'
)
_MERMAID_KBDIAG_RE = re.compile(r'(?<![A-Za-z0-9_-])kbdiag(?=$|\s).*')


def _iter_mermaid_kbdiag_commands(fence_lines):
    """Extract kbdiag command invocations embedded inside Mermaid diagram labels."""
    for lineno, line in fence_lines:
        stripped = line.strip()
        if not stripped or stripped.startswith('%%') or 'kbdiag' not in stripped:
            continue
        # Separate quoted labels from outer Mermaid syntax so CLI tokens like `---bogus`
        # are never split as Mermaid `---` graph connectors.
        label_texts = _MERMAID_QUOTED_RE.findall(stripped)
        outer = _MERMAID_QUOTED_RE.sub(' ', stripped)
        if 'kbdiag' in outer:
            label_texts.extend(_MERMAID_OUTER_SPLIT_RE.split(outer))
        for label in label_texts:
            if 'kbdiag' not in label:
                continue
            for chunk in _MERMAID_LABEL_SPLIT_RE.split(label):
                m = _MERMAID_KBDIAG_RE.search(chunk)
                if not m:
                    continue
                cmd = m.group(0).strip().rstrip(':：?!？！。')
                if cmd.endswith('.') and not cmd.endswith('..') and not cmd.endswith('/.'):
                    cmd = cmd[:-1]
                if cmd:
                    yield lineno, cmd


def _validate_mermaid_fence(fence_lines, cli_spec, rel):
    errors = []
    for cmd_lineno, cmd_text in _iter_mermaid_kbdiag_commands(fence_lines):
        err = _validate_cli_invocation(cmd_text, cli_spec, f'{rel}:{cmd_lineno}')
        if err:
            errors.append(err)
    return errors


def validate_examples_and_format(repo_root, manifest_path=MANIFEST_PATH, cases_path=CASES_PATH):
    """Validate CLI examples against manifest routes/flags/semantics and reject legacy verify: prefixes."""
    if not manifest_path.is_file():
        return []
    try:
        entries = json.loads(manifest_path.read_text())
    except (OSError, ValueError):
        return []

    cli_spec = _build_cli_spec(entries)
    cases_by_id = {}
    if cases_path is not None and cases_path.is_file():
        try:
            cases_by_id = {c['id']: c for c in json.loads(cases_path.read_text(encoding='utf-8'))}
        except (OSError, ValueError):
            cases_by_id = {}

    errors = []
    # 1. Home YAML code snippets & legacy prefix ban
    for rel in ('data/home/en.yaml', 'data/home/zh.yaml'):
        path = repo_root / rel
        if not path.is_file():
            continue
        raw = path.read_text()
        if 'verify: kbdiag' in raw:
            errors.append(f'{rel}: contains legacy "verify: kbdiag" prefix')
        try:
            data = json.loads(raw)
        except ValueError:
            continue
        snippets = (data.get('code-plate', {}).get('code') or '').splitlines()
        for item in data.get('capabilities', {}).get('items') or []:
            for ln in item.get('visual', {}).get('lines') or []:
                snippets.append(ln.get('text') or '')
        for snip in snippets:
            if re.match(r'^\s*(?:~/|\./)?kbdiag\b', snip):
                err = _validate_cli_invocation(snip.strip(), cli_spec, rel)
                if err:
                    errors.append(err)

    # 2. Markdown pages: content/_index*.md and all content/docs/**/*.md
    md_files = []
    content_dir = repo_root / 'content'
    if content_dir.is_dir():
        for idx_md in sorted(content_dir.glob('_index*.md')):
            md_files.append(idx_md)
        content_docs = content_dir / 'docs'
        if content_docs.is_dir():
            md_files.extend(sorted(content_docs.rglob('*.md')))

    for md in md_files:
        rel = md.relative_to(repo_root).as_posix()
        text = md.read_text()
        is_matrix = rel in ('content/docs/command-matrix.md', 'content/docs/command-matrix.zh.md')
        is_scoped_flag_table_doc = rel in ('content/docs/cli-reference.md', 'content/docs/cli-reference.zh.md') or '/reference/' in rel
        if '/reference/' in rel and re.search(r'(?m)^\s*verify:\s*kbdiag\b', text):
            errors.append(f'{rel}: contains legacy "verify: kbdiag" prefix')

        in_fence = False
        fence_char = ''
        fence_len = 0
        fence_lang = ''
        fence_lines = []
        for lineno, line in enumerate(text.splitlines(), 1):
            stripped = line.strip()
            if not in_fence:
                opened = _parse_fence_open(line)
                if opened is not None:
                    in_fence = True
                    fence_char, fence_len, fence_lang = opened
                    fence_lines = []
                    continue
            elif _is_fence_close(line, fence_char, fence_len):
                if fence_lang in _SHELL_FENCE_LANGS:
                    for cmd_lineno, cmd_text in _iter_shell_fence_commands(fence_lines, is_console=(fence_lang == 'console')):
                        if 'kbdiag' in cmd_text:
                            err = _validate_cli_invocation(cmd_text, cli_spec, f'{rel}:{cmd_lineno}')
                            if err:
                                errors.append(err)
                elif fence_lang == 'mermaid':
                    errors.extend(_validate_mermaid_fence(fence_lines, cli_spec, rel))
                in_fence = False
                fence_char = ''
                fence_len = 0
                fence_lang = ''
                fence_lines = []
                continue
            if in_fence:
                if fence_lang in ('', 'text'):
                    if re.match(r'^\[[A-Z][A-Z0-9 _.-]+(?:\s+\([^]]*\))?\]\s*$', line):
                        errors.append(f'{rel}:{lineno}: legacy bracket section header in example output: {stripped}')
                    elif re.match(r'^(?:inst\.summary|params|archive)\s+(?:OK|WARN|FAIL|UNKNOWN)\b', line):
                        errors.append(f'{rel}:{lineno}: legacy command name in example header: {stripped}')
                fence_lines.append((lineno, line))
            else:
                if is_matrix:
                    mrow = MATRIX_ROW_RE.match(stripped)
                    if mrow:
                        cid, raw_cmd = mrow.group(1), mrow.group(2).replace('\\|', '|').replace('\\`', '`')
                        case = cases_by_id.get(cid)
                        if case is None:
                            errors.append(f'{rel}:{lineno}: matrix case ID {cid!r} not found in cases.json')
                        elif 64 in (case.get('expected_exits') or []):
                            # Intentional exit-64 negative usage test case from cases.json.
                            continue
                        else:
                            err = _validate_cli_invocation(
                                raw_cmd, cli_spec, f'{rel}:{lineno}', allow_hidden=cid.startswith('C-compat-')
                            )
                            if err:
                                errors.append(err)
                        continue
                scan_line = line
                if is_scoped_flag_table_doc:
                    srow = SCOPED_FLAG_ROW_RE.match(stripped)
                    if srow:
                        rpath, rflag, rest_cells = srow.group(1), srow.group(2), srow.group(3)
                        rinfo = cli_spec['entries'].get(rpath)
                        if rinfo is None or rinfo['hidden']:
                            errors.append(f'{rel}:{lineno}: invalid scoped flag table route {rpath!r}')
                        elif not re.fullmatch(r'--[a-z0-9][a-z0-9-]*', rflag) or rflag[2:] not in rinfo['flags']:
                            errors.append(f'{rel}:{lineno}: unknown flag {rflag!r} for {rpath!r} in scoped flag table')
                        # Still validate any runnable examples inside description cells (column 3+).
                        scan_line = rest_cells
                for span in re.findall(r'`([^`\n]+)`', scan_line):
                    token = span.strip()
                    if re.match(r'^\[[A-Z][A-Z0-9 _.-]+\]$', token) and token[1:-1] not in {'OK', 'WARN', 'FAIL', 'UNKNOWN', 'INFO'}:
                        errors.append(f'{rel}:{lineno}: legacy bracket section reference in prose: `{token}`')
                    if 'kbdiag' in token:
                        err = _validate_cli_invocation(token, cli_spec, f'{rel}:{lineno}')
                        if err:
                            errors.append(err)
        if in_fence and fence_lang in _SHELL_FENCE_LANGS:
            for cmd_lineno, cmd_text in _iter_shell_fence_commands(fence_lines, is_console=(fence_lang == 'console')):
                if 'kbdiag' in cmd_text:
                    err = _validate_cli_invocation(cmd_text, cli_spec, f'{rel}:{cmd_lineno}')
                    if err:
                        errors.append(err)
        elif in_fence and fence_lang == 'mermaid':
            errors.extend(_validate_mermaid_fence(fence_lines, cli_spec, rel))

    return errors


PLANNED_L2_PLAYBOOKS = (
    'disk-and-wal',
    'ha-and-replication',
    'vacuum-and-freeze',
    'connections-and-sessions',
    'patrol-and-inventory',
)

ALL_L2_PLAYBOOKS = (
    'lock-waits',
    'slow-sql',
    *PLANNED_L2_PLAYBOOKS,
)

# Zero transitional exemptions: full-site L1/L2/L3/L4/JSON-op/matrix bidirectional coverage
# (36/36 canonical routes, 84/84 scoped local flags, 10/10 global flags, 34/34 visible JSON ops,
# 175/175 matrix cases, and 7/7 bilingual L2 playbooks + index links) is now locked at 100%.
# Bidirectional gate: any new gap OR any stale exemption fails CI immediately.
TRANSITION_GAPS = frozenset()


def _extract_card_coverage(card_text, top_cmd, cli_spec):
    """Extract exact covered canonical paths and route-bound (canonical_path, --flag) pairs without prose-substring or sole-owner fallback."""
    paths = set()
    pairs = set()
    entries = cli_spec['entries']
    children = cli_spec['children']
    flag_types = cli_spec['flag_types']
    short_flags = cli_spec['short_flags']
    family_root = f'kbdiag {top_cmd}'
    sub_children = children.get(family_root, {})
    def _credit_cands(cands_list):
        for raw_line in cands_list:
            for seg, argv, parse_err in _extract_kbdiag_segments(raw_line):
                # Invalid examples must never earn route or flag coverage credit.
                if parse_err or _validate_single_cli_invocation_argv(argv, seg, cli_spec, 'coverage', allow_hidden=False) is not None:
                    continue
                toks = argv[1:]
                cur = 'kbdiag'
                used = set()
                seen_pos = False
                i = 0
                while i < len(toks):
                    t = toks[i]
                    if t == '--':
                        break
                    if t.startswith('-') and t != '-':
                        fl, has_eq, _ = t.partition('=')
                        fn = _resolve_flag_token(fl, short_flags)
                        if fn is not None:
                            used.add('--' + fn)
                            if not has_eq and flag_types.get(fn) and flag_types[fn] != 'bool':
                                i += 2
                                continue
                        i += 1
                    else:
                        nxt = None if seen_pos else children.get(cur, {}).get(t)
                        if nxt:
                            cur = nxt
                        else:
                            seen_pos = True
                        i += 1
                if cur != 'kbdiag' and cur in entries and not entries[cur]['hidden']:
                    paths.add(cur)
                    for fl in used:
                        if fl[2:] in entries[cur]['flags']:
                            pairs.add((cur, fl))

    in_fence = False
    fence_char = ''
    fence_len = 0
    fence_lang = ''
    fence_lines = []
    for lineno, line in enumerate(card_text.splitlines(), 1):
        s = line.strip()
        if not in_fence:
            opened = _parse_fence_open(line)
            if opened is not None:
                in_fence = True
                fence_char, fence_len, fence_lang = opened
                fence_lines = []
                continue
        elif _is_fence_close(line, fence_char, fence_len):
            if fence_lang in _SHELL_FENCE_LANGS:
                _credit_cands([
                    cmd_text
                    for _, cmd_text in _iter_shell_fence_commands(fence_lines, is_console=(fence_lang == 'console'))
                    if 'kbdiag' in cmd_text
                ])
            in_fence = False
            fence_char = ''
            fence_len = 0
            fence_lang = ''
            fence_lines = []
            continue
        else:
            fence_lines.append((lineno, line))
            continue
        cands = []
        scoped_row = SCOPED_FLAG_ROW_RE.match(s)
        if scoped_row and LONG_FLAG_TOKEN_RE.fullmatch(scoped_row.group(2)):
            rpath, rfl = scoped_row.group(1), scoped_row.group(2)
            if rpath in entries and not entries[rpath]['hidden']:
                paths.add(rpath)
                if rfl[2:] in entries[rpath]['flags']:
                    pairs.add((rpath, rfl))
        else:
            # Only credit prose when a coordinated route list explicitly binds to a flag
            # (e.g. "Only `vacuum` and `freeze` take `--limit`"), supporting child, family, and full canonical spellings.
            for pm in PROSE_ROUTE_FLAG_RE.finditer(line):
                route_list_str, flag_list_str = pm.group(1), pm.group(2)
                flags_in_clause = [f.strip() for f in re.findall(r'`(--[a-z0-9][a-z0-9-]*)`', flag_list_str)]
                for sp in (x.strip() for x in re.findall(r'`([^`\n]+)`', route_list_str)):
                    rpath = None
                    if sp in sub_children:
                        rpath = sub_children[sp]
                    elif sp.startswith(f'{top_cmd} ') and f'kbdiag {sp}' in entries:
                        rpath = f'kbdiag {sp}'
                    elif sp.startswith(f'kbdiag {top_cmd}') and sp in entries:
                        rpath = sp
                    if rpath and not entries[rpath]['hidden']:
                        for fl in flags_in_clause:
                            if fl[2:] in entries[rpath]['flags']:
                                pairs.add((rpath, fl))
        for span in re.findall(r'`([^`\n]+)`', line):
            tok = span.strip()
            if 'kbdiag' in tok:
                cands.append(tok)
            elif tok.startswith(f'{top_cmd} ') and f'kbdiag {tok}' in entries and not entries[f'kbdiag {tok}']['hidden']:
                paths.add(f'kbdiag {tok}')
        _credit_cands(cands)
    if in_fence and fence_lang in _SHELL_FENCE_LANGS:
        _credit_cands([
            cmd_text
            for _, cmd_text in _iter_shell_fence_commands(fence_lines, is_console=(fence_lang == 'console'))
            if 'kbdiag' in cmd_text
        ])
    return paths, pairs


def _extract_scoped_route_flags(card_text, top_cmd, cli_spec):
    """Compatibility wrapper returning route-bound (canonical_path, --flag) pairs."""
    return _extract_card_coverage(card_text, top_cmd, cli_spec)[1]


_MD_RELREF_LINK_RE = re.compile(
    r'\[[^\]\n]+\]\(\s*\{\{[<%]\s*relref\s+["\']([^"\'#]+)(?:#[^"\']*)?["\']\s*[>%]\}\}\s*\)'
)


_LIST_ITEM_RE = re.compile(r'^ {0,3}(?:[-*+]|(?P<ord>\d+)[.)])(?: +|$)')
_ATX_HEADING_RE = re.compile(r'^ {0,3}#{1,6}(?:[ \t]|$)')
_GFM_TABLE_SEP_RE = re.compile(r'^ {0,3}\|?(?:\s*:?-+:?\s*\|)+\s*(?::?-+:?\s*)?\|?\s*$')


def _split_gfm_row(line):
    """Split a GFM table row into cells honoring optional outer pipes and escaped pipes."""
    s = line.strip()
    if s.startswith('|'):
        s = s[1:]
    if s.endswith('|'):
        bs = 0
        while len(s) - 2 - bs >= 0 and s[len(s) - 2 - bs] == '\\':
            bs += 1
        if bs % 2 == 0:
            s = s[:-1]
    return re.split(r'(?<!\\)\|', s)


def _strip_bq_prefixes(line, max_count=10):
    """Strip up to max_count CommonMark blockquote '>' prefixes."""
    rest = line
    count = 0
    while count < max_count:
        m = re.match(r'^ {0,3}> ?', rest)
        if not m:
            break
        rest = rest[m.end():]
        count += 1
    return count, rest


def _mask_inline_code_and_comments(text):
    """Mask inline code spans (honoring matching backtick runs and escapes) and strip HTML comments left-to-right."""
    out = []
    i = 0
    n = len(text)
    while i < n:
        ch = text[i]
        if ch == '\\' and i + 1 < n:
            out.append(text[i:i + 2])
            i += 2
            continue
        if ch == '`':
            j = i
            while j < n and text[j] == '`':
                j += 1
            ticks = text[i:j]
            k = j
            found = -1
            while True:
                pos = text.find(ticks, k)
                if pos == -1:
                    break
                before_ok = (pos == j) or (text[pos - 1] != '`')
                after_ok = (pos + len(ticks) == n) or (text[pos + len(ticks)] != '`')
                if before_ok and after_ok:
                    found = pos
                    break
                k = pos + 1
            if found != -1:
                out.append('CODE')
                i = found + len(ticks)
            else:
                out.append(ticks)
                i = j
            continue
        if text.startswith('<!--', i):
            end = text.find('-->', i + 4)
            if end == -1:
                return ''.join(out), True
            i = end + 3
            continue
        out.append(ch)
        i += 1
    return ''.join(out), False


def _scan_line_comments(line):
    """Strip complete single-line HTML comments outside inline code spans/escapes and report whether an unclosed '<!--' starts."""
    out = []
    i = 0
    n = len(line)
    while i < n:
        ch = line[i]
        if ch == '\\' and i + 1 < n:
            out.append(line[i:i + 2])
            i += 2
            continue
        if ch == '`':
            j = i
            while j < n and line[j] == '`':
                j += 1
            ticks = line[i:j]
            k = j
            found = -1
            while True:
                pos = line.find(ticks, k)
                if pos == -1:
                    break
                before_ok = (pos == j) or (line[pos - 1] != '`')
                after_ok = (pos + len(ticks) == n) or (line[pos + len(ticks)] != '`')
                if before_ok and after_ok:
                    found = pos
                    break
                k = pos + 1
            if found != -1:
                out.append(line[i:found + len(ticks)])
                i = found + len(ticks)
            else:
                out.append(ticks)
                i = j
            continue
        if line.startswith('<!--', i):
            end = line.find('-->', i + 4)
            if end == -1:
                return ''.join(out), True
            i = end + 3
            continue
        out.append(ch)
        i += 1
    return ''.join(out), False


def _extract_markdown_relref_targets(text):
    """Return normalized target paths of clickable Markdown relref links, respecting CommonMark fences, containers, comments, inline code spans, escapes, and images."""
    body = text
    if body.startswith('---\n'):
        parts = body.split('\n---\n', 1)
        if len(parts) == 2:
            body = parts[1]

    blocks = []
    cur_block = []

    def flush_block():
        if cur_block:
            blocks.append('\n'.join(cur_block))
            cur_block.clear()

    in_fence = False
    fence_char = ''
    fence_len = 0
    fence_bq_depth = 0
    fence_min_indent = 0
    in_comment = False
    list_indents = []
    prev_bq_depth = 0
    in_table = False

    lines = body.splitlines()
    for idx, raw_line in enumerate(lines):
        if in_fence:
            bq_n, rest = _strip_bq_prefixes(raw_line, fence_bq_depth)
            if fence_bq_depth > 0 and bq_n < fence_bq_depth:
                in_fence = False
                flush_block()
            elif fence_min_indent > 0:
                if rest.strip():
                    lead = len(rest) - len(rest.lstrip(' '))
                    if lead < fence_min_indent:
                        in_fence = False
                        flush_block()
                    else:
                        if _is_fence_close(rest[fence_min_indent:], fence_char, fence_len):
                            in_fence = False
                            flush_block()
                        continue
                else:
                    continue
            else:
                if _is_fence_close(rest, fence_char, fence_len):
                    in_fence = False
                    flush_block()
                continue

        line = raw_line
        if in_comment:
            end_idx = line.find('-->')
            if end_idx == -1:
                continue
            line = line[end_idx + 3:]
            in_comment = False
            flush_block()

        line, opens_comment = _scan_line_comments(line)
        if opens_comment:
            in_comment = True

        bq_depth, after_bq = _strip_bq_prefixes(line)
        if bq_depth != prev_bq_depth:
            flush_block()
            list_indents.clear()
            in_table = False
            prev_bq_depth = bq_depth

        if not after_bq.strip():
            flush_block()
            in_table = False
            continue

        # Resolve enclosing list container indents before matching nested list markers or fences.
        lead = len(after_bq) - len(after_bq.lstrip(' '))
        popped_ordered = False
        while list_indents and lead < list_indents[-1][0]:
            _, was_ord = list_indents.pop()
            popped_ordered = was_ord

        base_indent = list_indents[-1][0] if list_indents else 0
        content = after_bq[base_indent:]
        matched_list = False
        while True:
            lm = _LIST_ITEM_RE.match(content)
            if not lm:
                break
            is_ord = lm.group('ord') is not None
            # CommonMark: an ordered list can interrupt an open paragraph only when starting at 1,
            # unless continuing an already-open sibling ordered list at the popped level.
            if cur_block and is_ord and int(lm.group('ord')) != 1 and not (not matched_list and popped_ordered):
                break
            matched_list = True
            popped_ordered = False
            in_table = False
            flush_block()
            base_indent += len(lm.group(0))
            list_indents.append((base_indent, is_ord))
            content = content[len(lm.group(0)):]

        if matched_list or list_indents:
            in_table = False
            # Relative 4+ space indented line inside a list item (not interrupting a paragraph) is indented code.
            rel_lead = len(content) - len(content.lstrip(' '))
            if not matched_list and rel_lead >= 4 and not cur_block:
                flush_block()
                continue
            opened = _parse_fence_open(content)
            if opened is not None:
                flush_block()
                in_fence = True
                fence_char, fence_len, _ = opened
                fence_bq_depth = bq_depth
                fence_min_indent = base_indent
                continue
            if content.strip():
                cur_block.append(content)
            continue

        # 4+ space indented line outside a list/paragraph is an indented code block, not a fence opener or link.
        if lead >= 4 and not cur_block:
            flush_block()
            in_table = False
            continue

        opened = _parse_fence_open(after_bq)
        if opened is not None:
            flush_block()
            in_table = False
            in_fence = True
            fence_char, fence_len, _ = opened
            fence_bq_depth = bq_depth
            fence_min_indent = 0
            continue

        if _ATX_HEADING_RE.match(after_bq):
            flush_block()
            in_table = False
            blocks.append(after_bq)
            continue

        # Split GFM table rows into per-cell inline units only when part of a valid GFM table
        # (matching header and separator column counts, or continuing an already-open table).
        is_table_row = False
        if '|' in after_bq:
            if in_table:
                is_table_row = True
            elif idx + 1 < len(lines):
                _, next_after_bq = _strip_bq_prefixes(lines[idx + 1])
                if (
                    _GFM_TABLE_SEP_RE.match(next_after_bq)
                    and len(_split_gfm_row(after_bq)) == len(_split_gfm_row(next_after_bq))
                ):
                    is_table_row = True
                    in_table = True
        else:
            in_table = False

        if is_table_row:
            flush_block()
            blocks.extend(_split_gfm_row(after_bq))
            continue

        cur_block.append(after_bq)

    flush_block()

    targets = set()
    for blk in blocks:
        cleaned, _ = _mask_inline_code_and_comments(blk)
        for m in _MD_RELREF_LINK_RE.finditer(cleaned):
            pos = m.start()
            bs = 0
            while pos - 1 - bs >= 0 and cleaned[pos - 1 - bs] == '\\':
                bs += 1
            if bs % 2 == 1:
                continue
            if pos > 0 and cleaned[pos - 1] == '!':
                ebs = 0
                while pos - 2 - ebs >= 0 and cleaned[pos - 2 - ebs] == '\\':
                    ebs += 1
                if ebs % 2 == 0:
                    continue
            raw = m.group(1)
            norm = raw.strip().rstrip('/')
            norm = re.sub(r'(?:\.zh)?\.md$', '', norm)
            norm = norm.removesuffix('/_index')
            if norm:
                targets.add(norm)
    return targets


def compute_coverage_gaps(repo_root, manifest_path=MANIFEST_PATH, cases_path=CASES_PATH):
    """Independently compute actual L2/L3/L4/JSON-op/matrix coverage gaps from manifest and cases.json."""
    gaps = set()
    entries = json.loads(manifest_path.read_text(encoding='utf-8'))
    cli_spec = _build_cli_spec(entries)
    root_entry = next((e for e in entries if e.get('path') == 'kbdiag'), {})
    visible_non_root = [e for e in entries[1:] if not e.get('hidden')]
    global_flags = [gf['name'] for gf in (root_entry.get('local_flags') or [])]
    visible_ops = sorted({op for e in visible_non_root for op in (e.get('operations') or [])})
    cases = json.loads(cases_path.read_text(encoding='utf-8')) if cases_path.is_file() else []
    case_ids = [c['id'] for c in cases]

    for lang, suffix in (('en', '.md'), ('zh', '.zh.md')):
        # 1. L3 visible non-root paths (36) & route-scoped local (path, flag) pairs (84)
        coverage_cache = {}
        for e in visible_non_root:
            top = e['path'].split()[1]
            if top not in coverage_cache:
                card_path = repo_root / f'content/docs/reference/{top}{suffix}'
                text = card_path.read_text(encoding='utf-8') if card_path.is_file() else ''
                coverage_cache[top] = _extract_card_coverage(text, top, cli_spec)
            covered_paths, scoped_pairs = coverage_cache[top]
            if e['path'] not in covered_paths:
                gaps.add(f'l3_path:{lang}:{e["path"]}')
            for lf in e.get('local_flags') or []:
                fname = f'--{lf["name"]}'
                if (e['path'], fname) not in scoped_pairs:
                    gaps.add(f'l3_flag:{lang}:{e["path"]}:{fname}')

        # 2. L4 global flags (10) in cli-reference
        cli_ref_path = repo_root / f'content/docs/cli-reference{suffix}'
        cli_ref_text = cli_ref_path.read_text(encoding='utf-8') if cli_ref_path.is_file() else ''
        for gf_name in global_flags:
            if f'| `--{gf_name}` |' not in cli_ref_text:
                gaps.add(f'l4_global_flag:{lang}:--{gf_name}')

        # 3. Visible JSON operation IDs (34) in reading-results CLI-to-JSON table
        rr_path = repo_root / f'content/docs/get-started/reading-results{suffix}'
        rr_text = rr_path.read_text(encoding='utf-8') if rr_path.is_file() else ''
        found_ops = set(re.findall(r'(?m)^\|\s*[^|\n]+\|\s*`([a-z][a-z0-9._-]*)`\s*\|', rr_text))
        for op in visible_ops:
            if op not in found_ops:
                gaps.add(f'json_op:{lang}:{op}')

        # 4. Matrix case IDs (175) in command-matrix
        mx_path = repo_root / f'content/docs/command-matrix{suffix}'
        mx_text = mx_path.read_text(encoding='utf-8') if mx_path.is_file() else ''
        found_cases = set(re.findall(r'(?m)^\|\s*`([^`|]+)`\s*\|', mx_text))
        for cid in case_ids:
            if cid not in found_cases:
                gaps.add(f'matrix_case:{lang}:{cid}')

        # 5. All 7 L2 playbooks, scenarios/_index clickable relref links, and L1 docs/_index clickable relref links
        sc_idx_path = repo_root / f'content/docs/scenarios/_index{suffix}'
        sc_idx_links = _extract_markdown_relref_targets(sc_idx_path.read_text(encoding='utf-8')) if sc_idx_path.is_file() else set()
        docs_idx_path = repo_root / f'content/docs/_index{suffix}'
        docs_idx_links = _extract_markdown_relref_targets(docs_idx_path.read_text(encoding='utf-8')) if docs_idx_path.is_file() else set()
        for slug in ALL_L2_PLAYBOOKS:
            if not (repo_root / f'content/docs/scenarios/{slug}{suffix}').is_file():
                gaps.add(f'l2_playbook:{lang}:{slug}')
            if f'/docs/scenarios/{slug}' not in sc_idx_links:
                gaps.add(f'l2_index_link:{lang}:{slug}')
            if f'/docs/scenarios/{slug}' not in docs_idx_links:
                gaps.add(f'l1_playbook_link:{lang}:{slug}')

    return gaps


def validate_coverage_gaps(repo_root, manifest_path=MANIFEST_PATH, cases_path=CASES_PATH, transition_gaps=TRANSITION_GAPS):
    """Enforce bidirectional coverage parity against exact TRANSITION_GAPS exemptions."""
    if not manifest_path.is_file():
        return [f'Missing manifest for coverage check: {manifest_path.name}']
    if not cases_path.is_file():
        return [f'Missing matrix cases for coverage check: {cases_path.name}']
    actual_gaps = compute_coverage_gaps(repo_root, manifest_path, cases_path)
    errors = []
    new_gaps = sorted(actual_gaps - transition_gaps)
    stale_exemptions = sorted(transition_gaps - actual_gaps)
    for item in new_gaps:
        errors.append(f'Coverage regression (not in TRANSITION_GAPS): {item}')
    for item in stale_exemptions:
        errors.append(f'Stale TRANSITION_GAPS exemption (now covered, remove from TRANSITION_GAPS): {item}')
    return errors


def validate_sources(content, manifest_path=MANIFEST_PATH):
    """Require exact reference membership, manifest parity, translation parity, linkTitle, safe placeholders and valid relrefs."""
    errors = validate_manifest(manifest_path) if manifest_path is not None else []
    pages = {p.relative_to(content).as_posix(): p.read_text() for p in content.rglob('*.md')}
    english = {p for p in pages if not re.search(r'\.[a-z]{2}(?:-[a-z]+)?\.md$', p)}
    chinese = {p[:-6] + '.md' for p in pages if p.endswith('.zh.md')}
    for path in sorted(english - chinese):
        errors.append(f'Missing ZH translation: {path}')
    for path in sorted(chinese - english):
        errors.append(f'Missing EN translation: {path}')
    for suffix in ('.md', '.zh.md'):
        cards = {p.relative_to(content/'docs/reference').as_posix()[:-len(suffix)] for p in (content/'docs/reference').rglob('*.md')
                 if p.name.endswith(suffix) and (suffix != '.md' or not p.name.endswith('.zh.md'))}
        expected = COMMANDS | {'_index'}
        if cards != expected:
            errors.append(f'Canonical reference set {suffix}: missing={sorted(expected-cards)}, extra={sorted(cards-expected)}')
        for command in sorted(COMMANDS):
            path = f'docs/reference/{command}{suffix}'
            text = pages.get(path, '')
            frontmatter = text.split('---', 2)[1] if text.startswith('---\n') else ''
            if not re.search(rf'(?m)^linkTitle:\s*["\']?{re.escape(command)}["\']?\s*$', frontmatter):
                errors.append(f'{path}: missing or mismatched linkTitle {command}')
            for old in LEGACY.get(command, ()):
                if f'/docs/reference/{old}/' not in frontmatter:
                    errors.append(f'{path}: missing legacy alias {old}')

    for path, text in sorted(pages.items()):
        for placeholder in PLACEHOLDER_RE.findall(strip_markdown_code(text)):
            errors.append(f'{path}: unescaped placeholder {placeholder} outside backticks')
        is_zh = path.endswith('.zh.md')
        for ref in re.findall(r'\{\{[<%]\s*relref\s+["\']([^"\']+)["\']\s*[>%]\}\}', text):
            target = ref.split('#', 1)[0]
            if not target:
                continue
            if target.startswith('/'):
                route = target.lstrip('/')
            else:
                route = posixpath.normpath((Path(path).parent / target).as_posix())
            route = route.rstrip('/')
            # Hugo resolves extensionless page routes and section _index pages.
            route = re.sub(r'(?:\.zh)?\.md$', '', route)
            base_route = route.removesuffix('/_index')
            variants = {route + '.md', base_route + '/_index.md'}
            if is_zh:
                variants = {v[:-3]+'.zh.md' for v in variants}
            if not variants.intersection(pages):
                errors.append(f'{path}: broken relref {ref}')
    return errors, len(english), len(chinese)

class Page(HTMLParser):
    def __init__(self, text):
        super().__init__()
        self.ids, self.links, self.indexes, self.text, self.bad_tags = set(), [], [], [], set()
        self.feed(text)

    def handle_starttag(self, tag, attrs):
        if tag in HTML_PLACEHOLDER_TAGS:
            self.bad_tags.add(tag)
        attrs = dict(attrs)
        if 'id' in attrs:
            self.ids.add(attrs['id'])
        if tag in ('a', 'link') and 'href' in attrs:
            self.links.append(attrs['href'])
        if tag in ('script', 'img') and 'src' in attrs:
            self.links.append(attrs['src'])
        if attrs.get('data-td-index-src'):
            self.indexes.append(attrs['data-td-index-src'])
            self.links.append(attrs['data-td-index-src'])

    def handle_data(self, text):
        self.text.append(text)


CODEPLATE_RULE_RE = re.compile(r'([^{}]+)\{([^{}]*)\}')
CODEPLATE_TARGET_SELECTOR_RE = re.compile(
    r'^\.td-landing-codeplate\[data-bs-theme=["\']?dark["\']?\]\s+\.chroma$'
)
CSS_COLOR_DECL_RE = re.compile(r'(?:^|;)\s*color\s*:\s*#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})\b')


def _hex_contrast_on_terminal(hex_color):
    """Compute WCAG 2.1 contrast ratio of #RGB/#RRGGBB against dark terminal #0a0f16."""
    if len(hex_color) == 3:
        hex_color = ''.join(ch * 2 for ch in hex_color)
    rgb = tuple(int(hex_color[i:i + 2], 16) for i in (0, 2, 4))

    def rel_lum(c):
        vals = []
        for v in c:
            s = v / 255.0
            vals.append(s / 12.92 if s <= 0.04045 else ((s + 0.055) / 1.055) ** 2.4)
        return 0.2126 * vals[0] + 0.7152 * vals[1] + 0.0722 * vals[2]

    l1, l2 = rel_lum(rgb), rel_lum((10, 15, 22))
    return (max(l1, l2) + 0.05) / (min(l1, l2) + 0.05)


def validate_built_css_contrast(root, css_paths):
    """Verify compiled main CSS sets a high-contrast (>=7.0) foreground on dark code-plate .chroma."""
    main_css = [p for p in css_paths if p.name.startswith('main') and p.suffix == '.css' and p.is_file()]
    if not main_css:
        return ['Built HTML does not reference a compiled main*.css stylesheet']
    for css_path in main_css:
        text = css_path.read_text(encoding='utf-8')
        last_color = None
        for selectors, body in CODEPLATE_RULE_RE.findall(text):
            members = [' '.join(s.strip().split()) for s in selectors.split(',')]
            if any(CODEPLATE_TARGET_SELECTOR_RE.match(m) for m in members):
                for match in CSS_COLOR_DECL_RE.finditer(body):
                    last_color = match.group(1)
        if last_color is not None and _hex_contrast_on_terminal(last_color) >= 7.0:
            return []
    return [
        f'Compiled main CSS ({main_css[0].relative_to(root).as_posix()}) missing '
        f'high-contrast (>=7.0) color on .td-landing-codeplate[data-bs-theme=dark] .chroma'
    ]


def validate(root, base, required=None):
    root = root.resolve()
    base = base.rstrip('/') + '/'
    origin = urlsplit(base)
    pages = {p: Page(p.read_text()) for p in root.rglob('*.html')}
    errors, checks = [], 0
    if not pages:
        errors.append('No HTML files: run Hugo first')

    def local_target(source, link):
        target = urlsplit(urljoin(source, link))
        if target.scheme not in ('http', 'https') or target.netloc.lower() != origin.netloc.lower():
            return None, None
        if not target.path.startswith(origin.path):
            errors.append(f'{link}: outside baseURL {origin.path}')
            return None, None
        path = (root / unquote(target.path[len(origin.path):])).resolve()
        if not path.is_relative_to(root):
            errors.append(f'{link}: escapes output directory')
            return None, None
        if path.is_dir():
            path /= 'index.html'
        return path, unquote(target.fragment)

    indexes = set()
    css_paths = set()
    for path, page in pages.items():
        rel = path.relative_to(root).as_posix()
        for tag in sorted(page.bad_tags):
            errors.append(f'{rel}: unescaped placeholder tag <{tag}> rendered in HTML')
        source = base + (rel[:-10] if rel.endswith('index.html') else rel)
        for link in page.links:
            target, anchor = local_target(source, link)
            if target is None:
                continue
            checks += 1
            if not target.is_file():
                errors.append(f'{rel}: missing target {link}')
            else:
                if target.suffix == '.css' and rel == 'index.html':
                    css_paths.add(target)
                if anchor and target in pages and anchor not in pages[target].ids:
                    errors.append(f'{rel}: missing anchor {link}')
        for link in page.indexes:
            target, _ = local_target(source, link)
            if target:
                indexes.add(target)

    required = CORE if required is None else required
    for prefix in ('', 'zh/'):
        for route, tokens in required.items():
            path = root / prefix / route / 'index.html'
            if path not in pages:
                errors.append(f'Missing required page: {prefix}{route}')
                continue
            text = ''.join(pages[path].text)
            for token in tokens:
                if token not in text:
                    errors.append(f'{prefix}{route}: missing evidence marker {token!r}')
        # Aliases must render to real destinations in both languages.
        if required:
            features_redirect = root / prefix / 'docs/features/index.html'
            ref_dest = f'{prefix}docs/reference/'
            if features_redirect not in pages:
                errors.append(f'Missing legacy redirect: {prefix}docs/features/')
            else:
                redir_html = features_redirect.read_text()
                if ref_dest not in redir_html:
                    errors.append(f'Wrong legacy redirect: {prefix}docs/features/ -> {ref_dest}')
                if 'window.location.hash' not in redir_html:
                    errors.append(f'Legacy redirect loses URL fragment: {prefix}docs/features/')
            ref_page = root / prefix / 'docs/reference/index.html'
            if ref_page in pages:
                for gidx in range(6):
                    if f'group-{gidx}' not in pages[ref_page].ids:
                        errors.append(f'{prefix}docs/reference/: missing group anchor #group-{gidx}')
            gs_page = root / prefix / 'docs/get-started/index.html'
            if gs_page in pages:
                for anchor in ('connection', 'run-check'):
                    if anchor not in pages[gs_page].ids:
                        errors.append(f'{prefix}docs/get-started/: missing anchor #{anchor}')
            for command, aliases in LEGACY.items():
                destination = f'{prefix}docs/reference/{command}/'
                for alias in aliases:
                    alias_path = root / prefix / 'docs/reference' / alias / 'index.html'
                    if alias_path not in pages:
                        errors.append(f'Missing legacy redirect: {prefix}{alias}')
                    elif destination not in alias_path.read_text():
                        errors.append(f'Wrong legacy redirect: {prefix}{alias} -> {destination}')
            expected_routes = COMMANDS | {alias for aliases in LEGACY.values() for alias in aliases}
            reference = root / prefix / 'docs/reference'
            routes = {p.parent.relative_to(reference).as_posix()
                      for p in reference.glob('*/index.html')}
            for unexpected in sorted(routes - expected_routes):
                errors.append(f'Unexpected reference output: {prefix}{unexpected}')
    if required and not indexes:
        errors.append('No search indexes referenced by rendered HTML')
    if required:
        errors.extend(validate_built_css_contrast(root, sorted(css_paths)))
    for index in indexes:
        try:
            data = json.loads(index.read_text())
        except (OSError, ValueError) as exc:
            errors.append(f'Invalid search index {index.name}: {exc}')
            continue
        # OINK indexes are arrays of records with a ref URL.
        records = data if isinstance(data, list) else data.values() if isinstance(data, dict) else []
        for record in records:
            if not isinstance(record, dict):
                continue
            link = record.get('ref') or record.get('uri') or record.get('permalink')
            if link:
                path, _ = local_target(base, link)
                if path is not None and not path.is_file():
                    errors.append(f'Search index {index.name}: missing {link}')
    return errors, len(pages), checks


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=Path('public'))
    parser.add_argument('--content', type=Path, default=Path('content'))
    parser.add_argument('--base-url', default='https://kevin-wenyu.github.io/kbdiag/')
    parser.add_argument('--skip-build', action='store_true', help='Validate an already clean-built site (e.g. CI)')
    args = parser.parse_args()
    repo_root = args.content.resolve().parent
    errors, en_count, zh_count = validate_sources(args.content)
    errors.extend(validate_reconciliation(repo_root, MANIFEST_PATH))
    errors.extend(validate_examples_and_format(repo_root, MANIFEST_PATH, CASES_PATH))
    errors.extend(validate_coverage_gaps(repo_root, MANIFEST_PATH, CASES_PATH))
    if not args.skip_build:
        try:
            build = subprocess.run(['hugo', '--minify', '--cleanDestinationDir', '--panicOnWarning',
                                    '--destination', str(args.root), '--baseURL', args.base_url], check=False)
        except OSError as exc:
            print(f'Hugo build failed: {exc}')
            return 1
        if build.returncode:
            print(f'Hugo build failed: exit {build.returncode}')
            return 1
    output_errors, pages, checks = validate(args.root, args.base_url)
    errors.extend(output_errors)
    for error in errors:
        print(error)
    print(f'EN {en_count} / ZH {zh_count} source pages; {len(COMMANDS)} canonical cards per language')
    print(f'{pages} HTML pages; {checks} link checks; {len(errors)} failures')
    return bool(errors)

if __name__ == '__main__':
    raise SystemExit(main())
