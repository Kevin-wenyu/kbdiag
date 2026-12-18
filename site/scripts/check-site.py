#!/usr/bin/env python3
"""Build and validate bilingual sources, canonical cards and local output links."""
import argparse
import json
import posixpath
import re
import shlex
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
    '', 'docs/', 'docs/about/', 'docs/features/', 'docs/get-started/',
    'docs/get-started/reading-results/', 'docs/scenarios/',
    'docs/scenarios/slow-sql/', 'docs/scenarios/lock-waits/', 'docs/reference/',
    'docs/cli-reference/', 'docs/command-matrix/',
    *(f'docs/reference/{command}/' for command in sorted(DEFAULT_COMMANDS)),
)}
MANIFEST_PATH = Path(__file__).resolve().parents[2] / 'cmd' / 'kbdiag' / 'testdata' / 'cli-manifest.json'
GOLDEN_CHECK_PATH = Path(__file__).resolve().parents[2] / 'internal' / 'scenario' / 'testdata' / 'check_warn_fail.txt.golden'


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

    # 2. Scoped per-section check for group overview pages (reference/_index & features/_index)
    for rel, lang in (
        ('content/docs/reference/_index.md', 'en'),
        ('content/docs/reference/_index.zh.md', 'zh'),
        ('content/docs/features/_index.md', 'en'),
        ('content/docs/features/_index.zh.md', 'zh'),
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
                    default_cell = f'`{lf["default"]}`' if lf.get('default') else '—'
                    row_prefix = f'| `{entry["path"]}` | `--{lf["name"]}` | {default_cell} |'
                    if row_prefix not in sec_body:
                        errors.append(f'{rel}: group-{idx} missing or drifted flag row {row_prefix}')
                for sub in subs_by_cmd.get(cmd, []):
                    if not re.search(rf'`{re.escape(sub["path"])}(?:\s|`|\))', sec_body):
                        errors.append(f'{rel}: group-{idx} missing subcommand {sub["path"]}')
                    for lf in sub.get('local_flags') or []:
                        default_cell = f'`{lf["default"]}`' if lf.get('default') else '—'
                        row_prefix = f'| `{sub["path"]}` | `--{lf["name"]}` | {default_cell} |'
                        if row_prefix not in sec_body:
                            errors.append(f'{rel}: group-{idx} missing or drifted subcommand flag row {row_prefix}')

    # 4. Docs root / get-started prose claims
    docs_en = repo_root / 'content/docs/_index.md'
    if docs_en.is_file():
        t = docs_en.read_text()
        if f'{expected_count} canonical top-level commands in six groups' not in t:
            errors.append(f'content/docs/_index.md: missing "{expected_count} canonical top-level commands in six groups"')
    docs_zh = repo_root / 'content/docs/_index.zh.md'
    if docs_zh.is_file():
        t = docs_zh.read_text()
        if '六组' not in t or f'{expected_count} 个规范顶层命令' not in t:
            errors.append(f'content/docs/_index.zh.md: missing "六组" / "{expected_count} 个规范顶层命令"')
    gs_en = repo_root / 'content/docs/get-started/_index.md'
    if gs_en.is_file() and f'All {expected_count} command cards' not in gs_en.read_text():
        errors.append(f'content/docs/get-started/_index.md: missing "All {expected_count} command cards"')
    gs_zh = repo_root / 'content/docs/get-started/_index.zh.md'
    if gs_zh.is_file() and f'全部 {expected_count} 张实战卡' not in gs_zh.read_text():
        errors.append(f'content/docs/get-started/_index.zh.md: missing "全部 {expected_count} 张实战卡"')

    return errors


def _validate_cli_invocation(raw_cmd, cmd_flags, source_label):
    """Validate one 'kbdiag ...' invocation against manifest routes and flags."""
    line = raw_cmd.split('\n', 1)[0]
    line = re.sub(r'\s+#.*$', '', line).strip()
    for sep in (' | ', ' > ', ' >> ', ' 2>&1', ' && ', '; '):
        if sep in line:
            line = line.split(sep, 1)[0].strip()
    m = re.match(r'^(?:~/|\./)?kbdiag(?:\s+(.*))?$', line)
    if not m:
        return None
    rest = (m.group(1) or '').strip()
    if not rest or rest == '...' or rest.startswith('<'):
        return None
    try:
        toks = shlex.split(rest)
    except ValueError:
        toks = rest.split()
    if not toks:
        return None

    short_flags = {'-h': 'host', '-p': 'port', '-d': 'dbname', '-U': 'user', '-W': 'password', '-v': 'version'}
    value_flags = {'-h', '--host', '-p', '--port', '-d', '--dbname', '-U', '--user', '--sslmode', '--timeout', '--total-timeout'}
    bool_flags = {'-W', '--password', '--json', '--debug', '--help', '--version', '-v', '--tree', '--bounds', '--catalog-only', '--all', '--wide', '--exact', '--all-schemas', '--partitioned', '--unused', '--invalid', '--html-raw-sql'}

    used_flags = []
    cmd_toks = []
    i = 0
    while i < len(toks):
        t = toks[i]
        if t == '--':
            break
        if t.startswith('-'):
            fl = t.split('=', 1)[0]
            used_flags.append(fl)
            if '=' not in t and fl in value_flags:
                i += 2
                continue
            if '=' not in t and fl not in bool_flags and i + 1 < len(toks) and not toks[i + 1].startswith('-'):
                i += 2
                continue
            i += 1
            continue
        candidate = 'kbdiag ' + ' '.join(cmd_toks + [t])
        if not cmd_toks or candidate in cmd_flags:
            cmd_toks.append(t)
        i += 1

    if not cmd_toks:
        if any(f in {'--help', '--version', '-v'} for f in used_flags):
            return None
        return f'{source_label}: unrecognized root invocation {raw_cmd!r}'

    cpath = 'kbdiag ' + ' '.join(cmd_toks)
    if cpath not in cmd_flags:
        if ('kbdiag ' + cmd_toks[0]) in cmd_flags:
            cpath = 'kbdiag ' + cmd_toks[0]
        else:
            return f'{source_label}: unknown command route {cpath!r} in {raw_cmd!r}'

    allowed = cmd_flags[cpath]
    for fl in used_flags:
        if fl in ('--version', '-v'):
            return f'{source_label}: {fl} is root-only, invalid on {cpath!r}'
        fname = short_flags.get(fl, fl.lstrip('-'))
        if fname not in allowed:
            return f'{source_label}: unknown flag {fl!r} for {cpath!r} in {raw_cmd!r}'
    return None


def validate_examples_and_format(repo_root, manifest_path=MANIFEST_PATH):
    """Validate CLI examples against manifest routes/flags and reject legacy verify: prefixes."""
    if not manifest_path.is_file():
        return []
    try:
        entries = json.loads(manifest_path.read_text())
    except (OSError, ValueError):
        return []

    cmd_flags = {}
    for entry in entries:
        flags = set(entry.get('flags') or [])
        cmd_flags[entry['path']] = flags
        parts = entry['path'].split()
        for alias in (entry.get('aliases') or []):
            cmd_flags[' '.join(parts[:-1] + [alias])] = flags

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
                err = _validate_cli_invocation(snip.strip(), cmd_flags, rel)
                if err:
                    errors.append(err)

    # 2. Markdown docs examples & legacy verify: prefix ban on reference cards
    content_docs = repo_root / 'content' / 'docs'
    if content_docs.is_dir():
        for md in sorted(content_docs.rglob('*.md')):
            rel = md.relative_to(repo_root).as_posix()
            text = md.read_text()
            if '/reference/' in rel and re.search(r'(?m)^\s*verify:\s*kbdiag\b', text):
                errors.append(f'{rel}: contains legacy "verify: kbdiag" prefix')

            # Fenced code blocks
            in_fence = False
            fence_lang = ''
            for lineno, line in enumerate(text.splitlines(), 1):
                stripped = line.strip()
                if stripped.startswith('```'):
                    if not in_fence:
                        in_fence = True
                        fence_lang = stripped[3:].strip().lower()
                    else:
                        in_fence = False
                        fence_lang = ''
                    continue
                if in_fence:
                    if fence_lang in ('', 'text'):
                        if re.match(r'^\[[A-Z][A-Z0-9 _.-]+(?:\s+\([^]]*\))?\]\s*$', line):
                            errors.append(f'{rel}:{lineno}: legacy bracket section header in example output: {stripped}')
                        elif re.match(r'^(?:inst\.summary|params|archive)\s+(?:OK|WARN|FAIL|UNKNOWN)\b', line):
                            errors.append(f'{rel}:{lineno}: legacy command name in example header: {stripped}')
                    cand = re.sub(r'^\s*(?:\$\s*)?', '', line)
                    if re.match(r'^(?:~/|\./)?kbdiag\s+\S', cand):
                        err = _validate_cli_invocation(cand, cmd_flags, f'{rel}:{lineno}')
                        if err:
                            errors.append(err)
                else:
                    for span in re.findall(r'`([^`\n]+)`', line):
                        token = span.strip()
                        if re.match(r'^\[[A-Z][A-Z0-9 _.-]+\]$', token) and token[1:-1] not in {'OK', 'WARN', 'FAIL', 'UNKNOWN', 'INFO'}:
                            errors.append(f'{rel}:{lineno}: legacy bracket section reference in prose: `{token}`')
                        if re.match(r'^(?:~/|\./)?kbdiag\s+\S', token):
                            err = _validate_cli_invocation(token, cmd_flags, f'{rel}:{lineno}')
                            if err:
                                errors.append(err)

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
    errors.extend(validate_examples_and_format(repo_root, MANIFEST_PATH))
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
