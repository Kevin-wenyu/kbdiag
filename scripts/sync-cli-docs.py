#!/usr/bin/env python3
"""Sync and verify CLI commands, groups, and flags from cli-manifest.json."""

from __future__ import annotations

import argparse
import difflib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_MANIFEST = ROOT / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json"
DEFAULT_README = ROOT / "README.md"
DEFAULT_README_ZH = ROOT / "README.zh-CN.md"
DEFAULT_DOCS_REPO = ROOT / "site"
DOCS_BASE_URL = "https://kevin-wenyu.github.io/kbdiag"

GROUP_ZH = {
    "entry": "总入口",
    "runtime": "运行与并发",
    "workload": "工作负载",
    "storage": "存储、对象与维护",
    "durability": "持久化与刷盘",
    "server": "复制与实例",
}

GROUP_ICONS = {
    "entry": "fa-solid fa-gauge-high",
    "runtime": "fa-solid fa-wave-square",
    "workload": "fa-solid fa-bolt",
    "storage": "fa-solid fa-hard-drive",
    "durability": "fa-solid fa-database",
    "server": "fa-solid fa-server",
}

GROUP_NOTE_EN = {
    "entry": "Instance first look and 10-domain patrol",
    "runtime": "Sessions, lock blockers, and XID horizon",
    "workload": "Cumulative costly SQL and statement details",
    "storage": "Disk usage, objects/partitions, vacuum and freeze",
    "durability": "WAL retention, archiving, and checkpoints",
    "server": "Replication, slots, repmgr cluster, settings and license",
}

GROUP_NOTE_ZH = {
    "entry": "实例首屏与十域巡检",
    "runtime": "会话、锁阻塞与事务地平线",
    "workload": "累计高开销 SQL 与单条语句详情",
    "storage": "磁盘空间、对象与分区、清理与冻结",
    "durability": "WAL 积压、归档与检查点",
    "server": "主备复制、槽位、repmgr 集群、参数与授权",
}

MODE_LABELS = {
    "triage": ("Triage", "排障"),
    "inventory": ("Inventory", "盘点"),
    "both": ("Both", "两者兼有"),
}

PLACEHOLDER_RE = re.compile(r"<([a-zA-Z][a-zA-Z0-9_-]*)>")


def escape_md_placeholders(text: str) -> str:
    """Wrap <placeholder> tokens in backticks outside existing code spans."""
    parts = re.split(r"(`[^`\n]*`)", text)
    out = []
    for i, part in enumerate(parts):
        if i % 2 == 1:
            out.append(part)
        else:
            out.append(PLACEHOLDER_RE.sub(r"`<\1>`", part))
    return "".join(out).replace("|", "\\|")


def load_manifest(path: Path) -> dict:
    entries = json.loads(path.read_text(encoding="utf-8"))
    root = next((e for e in entries if e.get("path") == "kbdiag"), None)
    if root is None:
        raise ValueError(f"manifest missing root 'kbdiag' entry: {path}")
    groups = root.get("groups") or []
    if not groups:
        raise ValueError(f"manifest root missing 'groups': {path}")
    for g in groups:
        if g["id"] not in GROUP_ZH:
            raise ValueError(f"missing ZH title mapping for group id {g['id']!r}")

    global_flags = root.get("local_flags") or []
    visible = [e for e in entries[1:] if not e.get("hidden")]
    hidden = [e for e in entries[1:] if e.get("hidden")]

    top_cmds = {}
    top_order = []
    sub_cmds: dict[str, list[dict]] = {}
    for e in visible:
        parts = e["path"].split()
        if len(parts) == 2:
            name = parts[1]
            if e.get("mode") not in MODE_LABELS:
                raise ValueError(f"visible top-level command missing valid mode: {e['path']}")
            if name in top_cmds:
                raise ValueError(f"duplicate visible top-level command: {e['path']}")
            top_cmds[name] = e
            top_order.append(name)
            sub_cmds.setdefault(name, [])
        elif len(parts) >= 3:
            sub_cmds.setdefault(parts[1], []).append(e)

    grouped = []
    seen_in_groups = set()
    for idx, g in enumerate(groups):
        cmds = [top_cmds[name] for name in top_order if top_cmds[name].get("group") == g["id"]]
        for c in cmds:
            seen_in_groups.add(c["path"])
        grouped.append(
            {
                "index": idx,
                "id": g["id"],
                "title_en": g["title"],
                "title_zh": GROUP_ZH[g["id"]],
                "commands": cmds,
            }
        )

    unassigned = [top_cmds[n]["path"] for n in top_order if top_cmds[n]["path"] not in seen_in_groups]
    if unassigned:
        raise ValueError(f"visible top-level commands missing group assignment: {unassigned}")

    return {
        "raw": entries,
        "root": root,
        "global_flags": global_flags,
        "groups": grouped,
        "top_cmds": top_cmds,
        "top_order": top_order,
        "sub_cmds": sub_cmds,
        "visible": visible,
        "hidden": hidden,
    }


def command_name(entry: dict) -> str:
    return entry["path"].split()[1]


def command_routes_and_flags(entry: dict, subcommands: list[dict]) -> str:
    tokens: list[str] = []
    use = entry.get("use") or command_name(entry)
    use_parts = use.split()[1:]
    if use_parts:
        tokens.append(" ".join(use_parts))

    for sub in subcommands:
        sub_use = sub.get("use") or sub["path"].split()[-1]
        sub_rel = " ".join(sub["path"].split()[2:-1] + [sub_use])
        if sub.get("aliases"):
            sub_rel += f" (alias {', '.join(sub['aliases'])})"
        tokens.append(sub_rel)

    if entry.get("aliases"):
        tokens.append(f"alias {', '.join(entry['aliases'])}")

    flag_names: list[str] = []
    seen_flags = set()
    for src in [entry, *subcommands]:
        for lf in src.get("local_flags") or []:
            fname = lf["name"]
            if fname not in seen_flags:
                seen_flags.add(fname)
                flag_names.append(f"--{fname}")
    flag_names.sort()
    tokens.extend(flag_names)

    return "; ".join(tokens) if tokens else "—"


def command_subroutes_summary(entry: dict, subcommands: list[dict], zh: bool) -> str:
    tokens: list[str] = []
    use = entry.get("use") or command_name(entry)
    use_parts = use.split()[1:]
    if use_parts:
        tokens.append(f"`{' '.join(use_parts)}`")
    for sub in subcommands:
        sub_use = sub.get("use") or sub["path"].split()[-1]
        sub_rel = " ".join(sub["path"].split()[2:-1] + [sub_use])
        tokens.append(f"`{sub_rel}`")
    mode = MODE_LABELS[entry["mode"]][int(zh)]
    if tokens:
        return f"{', '.join(tokens)} · {mode}"
    return mode


GUIDE_LABELS = {
    "status": ("Instance health", "看实例状态"),
    "check": ("Health report", "做十域巡检"),
    "session": ("Active sessions", "查活动会话"),
    "lock": ("Blockers", "找阻塞源"),
    "txn": ("Long transactions", "查长事务"),
    "sql": ("Costly SQL", "找高开销 SQL"),
    "space": ("Disk usage", "看磁盘余量"),
    "object": ("Tables and indexes", "查表与索引"),
    "maint": ("Vacuum and freeze", "查清理与冻结"),
    "wal": ("WAL retention", "查 WAL 积压"),
    "ha": ("Replication", "看主备复制"),
    "server": ("Settings and license", "查参数与授权"),
}


def render_readme_table(manifest: dict, zh: bool) -> str:
    lang_prefix = "/zh" if zh else ""
    lines = [
        "| 命令 | 子命令与用途 | 手册 |" if zh else "| Command | Subcommands and mode | Guide |",
        "|---|---|---|",
    ]

    for g in manifest["groups"]:
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            summary = command_subroutes_summary(cmd, subs, zh)
            doc_url = f"{DOCS_BASE_URL}{lang_prefix}/docs/reference/{name}/"
            doc_label = GUIDE_LABELS[name][int(zh)]
            lines.append(f"| `{name}` | {summary} | [{doc_label}]({doc_url}) |")

    return "\n".join(lines)


GLOBAL_FLAG_ORDER = [
    "host",
    "port",
    "dbname",
    "user",
    "password",
    "sslmode",
    "timeout",
    "total-timeout",
    "json",
    "debug",
]


def render_readme_connection_table(manifest: dict, zh: bool) -> str:
    by_name = {gf["name"]: gf for gf in manifest["global_flags"]}
    if set(by_name) != set(GLOBAL_FLAG_ORDER):
        raise ValueError(
            f"global flags drift: manifest={sorted(by_name)} vs expected={sorted(GLOBAL_FLAG_ORDER)}"
        )

    notes_en = {
        "host": "socket dir `/tmp` (local `/tmp/.s.KINGBASE.54321`) or TCP host/IP (`KINGBASE_HOST` / `PGHOST`)",
        "port": "`{default}` (`KINGBASE_PORT` / `PGPORT`)",
        "dbname": "`{default}` (`KINGBASE_DATABASE` / `PGDATABASE`)",
        "user": "`{default}` (`KINGBASE_USER` / `PGUSER`)",
        "password": "prompt without echo on TTY (`KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`)",
        "sslmode": "`prefer` (`PGSSLMODE`, e.g. `disable`, `require`)",
        "timeout": "`{default}` per query",
        "total-timeout": "`{default}` overall deadline for the whole command",
        "json": "print the report as JSON",
        "debug": "log probe SQL templates, timings and row counts to stderr",
    }
    notes_zh = {
        "host": "socket 目录 `/tmp`（本地 `/tmp/.s.KINGBASE.54321`）；写主机名或 IP 走 TCP（`KINGBASE_HOST` / `PGHOST`）",
        "port": "`{default}`（`KINGBASE_PORT` / `PGPORT`）",
        "dbname": "`{default}`（`KINGBASE_DATABASE` / `PGDATABASE`）",
        "user": "`{default}`（`KINGBASE_USER` / `PGUSER`）",
        "password": "交互式终端无回显输密（或用 `KINGBASE_PASSWORD` / `PGPASSWORD` / `~/.pgpass`）",
        "sslmode": "`prefer`（`PGSSLMODE`，如 `disable`、`require`）",
        "timeout": "每条查询 `{default}`",
        "total-timeout": "整条命令总预算 `{default}`",
        "json": "输出 JSON",
        "debug": "向 stderr 输出探针 SQL 模板、耗时与行数（不打印密码、DSN 或结果行）",
    }

    if zh:
        lines = ["| 参数 | 默认值 / 说明 |", "|---|---|"]
        notes = notes_zh
    else:
        lines = ["| Flag | Default / behavior |", "|---|---|"]
        notes = notes_en

    for fname in GLOBAL_FLAG_ORDER:
        gf = by_name[fname]
        flag_col = f"`-{gf['shorthand']}, --{fname}`" if gf.get("shorthand") else f"`--{fname}`"
        desc = notes[fname].format(default=gf.get("default", ""))
        lines.append(f"| {flag_col} | {desc} |")

    if zh:
        lines.append("| `-v, --version` | 仅根命令可用：打印构建版本 |")
    else:
        lines.append("| `-v, --version` | root command only: print build version |")
    return "\n".join(lines)


def render_groups_overview(manifest: dict, zh: bool) -> str:
    sections: list[str] = []
    for g in manifest["groups"]:
        heading = g["title_zh"] if zh else g["title_en"]
        sections.append(f"## {heading} {{#group-{g['index']}}}")
        sections.append("")
        if zh:
            sections.append("| 命令 | 入口与说明 |")
        else:
            sections.append("| Command | Routes and summary |")
        sections.append("|---|---|")
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            short = escape_md_placeholders(cmd.get("short") or "")
            sub_bits = []
            for s in subs:
                s_use = s.get("use") or s["path"].split()[-1]
                s_prefix = " ".join(s["path"].split()[1:-1])
                sub_bits.append(f"`{s_prefix} {s_use}`")
            detail = f"{'; '.join(sub_bits)} — {short}" if sub_bits else short
            sections.append(f'| [`{name}`]({{{{< relref "/docs/reference/{name}" >}}}}) | {detail} |')
        sections.append("")
    return "\n".join(sections).rstrip()


def render_cli_reference(manifest: dict, zh: bool) -> str:
    total = len(manifest["top_order"])
    group_count = len(manifest["groups"])
    if zh:
        lines = [
            "---",
            'title: "命令与参数速查"',
            'linkTitle: "命令参数速查"',
            f'description: "由 Cobra 命令注册表自动生成的 kbdiag 全量 {total} 个命令、子命令与参数参考。"',
            "weight: 45",
            "---",
            "",
            f"> 本页由 `cli-manifest.json` 自动生成，覆盖全部 **{total}** 个规范顶层命令（{group_count} 组）、全部可见子命令及参数；请勿手工修改。",
            "",
            "## 全局参数",
            "",
            "所有命令均继承以下全局连接与控制参数（优先级：命令行参数 > `KINGBASE_*` > `PG*` > 默认值；所有命令均提供 `--help`，`--version` 仅限根命令 `kbdiag --version`）：",
            "",
            "| 参数 | 短参数 | 默认值 | 说明 |",
            "|---|---|---|---|",
        ]
    else:
        lines = [
            "---",
            'title: "CLI reference"',
            'linkTitle: "CLI reference"',
            f'description: "Auto-generated command, subcommand, and flag reference for all {total} canonical kbdiag commands."',
            "weight: 45",
            "---",
            "",
            f"> Auto-generated from `cli-manifest.json` covering all **{total}** canonical top-level commands ({group_count} groups), visible subcommands, and flags. Do not edit manually.",
            "",
            "## Global flags",
            "",
            "All commands inherit these connection and budget flags (precedence: explicit CLI flag > `KINGBASE_*` > `PG*` > default; `--help` is available on all commands, while `--version` is root-only via `kbdiag --version`):",
            "",
            "| Flag | Short | Default | Description |",
            "|---|---|---|---|",
        ]

    for gf in manifest["global_flags"]:
        flag_str = f"`--{gf['name']}`"
        short_str = f"`-{gf['shorthand']}`" if gf.get("shorthand") else "—"
        default_str = f"`{gf['default']}`" if gf.get("default") else "—"
        usage = escape_md_placeholders(gf.get("usage") or "")
        lines.append(f"| {flag_str} | {short_str} | {default_str} | {usage} |")
    lines.append("")

    for g in manifest["groups"]:
        gtitle = g["title_zh"] if zh else g["title_en"]
        lines.append(f"## {gtitle} {{#group-{g['index']}}}")
        lines.append("")
        for cmd in g["commands"]:
            name = command_name(cmd)
            subs = manifest["sub_cmds"].get(name, [])
            use = cmd.get("use") or name
            short = escape_md_placeholders(cmd.get("short") or "")
            aliases = cmd.get("aliases") or []
            alias_note = ""
            if aliases:
                alias_note = (
                    f"（别名：`{', '.join(aliases)}`）"
                    if zh
                    else f" (aliases: `{', '.join(aliases)}`)"
                )
            lines.append(f"### `{name}`{alias_note}")
            lines.append("")
            card_link = f'[`{name}`]({{{{< relref "/docs/reference/{name}" >}}}})'
            if zh:
                lines.append(f"- 用法：`kbdiag {use}` · 实战卡：{card_link}")
                lines.append(f"- 说明：{short}")
            else:
                lines.append(f"- Usage: `kbdiag {use}` · Field guide: {card_link}")
                lines.append(f"- Summary: {short}")

            if subs:
                lines.append("")
                if zh:
                    lines.append("| 路径 | 别名 | 说明 |")
                else:
                    lines.append("| Route | Aliases | Summary |")
                lines.append("|---|---|---|")
                for sub in subs:
                    sub_use = sub.get("use") or sub["path"].split()[-1]
                    sub_prefix = " ".join(sub["path"].split()[:-1])
                    sub_aliases = f"`{', '.join(sub['aliases'])}`" if sub.get("aliases") else "—"
                    sub_short = escape_md_placeholders(sub.get("short") or "")
                    lines.append(f"| `{sub_prefix} {sub_use}` | {sub_aliases} | {sub_short} |")

            flag_rows: list[tuple[str, dict]] = []
            for lf in cmd.get("local_flags") or []:
                flag_rows.append((cmd["path"], lf))
            for sub in subs:
                for lf in sub.get("local_flags") or []:
                    flag_rows.append((sub["path"], lf))

            if flag_rows:
                lines.append("")
                if zh:
                    lines.append("| 作用域路径 | 本地参数 | 默认值 | 说明 |")
                else:
                    lines.append("| Command path | Local flag | Default | Description |")
                lines.append("|---|---|---|---|")
                for fpath, lf in flag_rows:
                    fdefault = f"`{lf['default']}`" if lf.get("default") else "—"
                    fusage = escape_md_placeholders(lf.get("usage") or "")
                    lines.append(f"| `{fpath}` | `--{lf['name']}` | {fdefault} | {fusage} |")
            lines.append("")

    return "\n".join(lines).rstrip() + "\n"


def render_home_yaml(existing_text: str, manifest: dict, zh: bool) -> str:
    data = json.loads(existing_text)
    total = len(manifest["top_order"])
    group_count = len(manifest["groups"])
    if zh:
        data["hero"]["lead"] = f"{total} 个规范命令按排障顺序分为 {group_count} 组：给结论、给证据、给下一步。"
        data["cards"]["title"] = f"{total} 个命令，{group_count} 组入口"
    else:
        data["hero"]["lead"] = (
            f"{total} canonical commands in {group_count} troubleshooting groups: verdict, evidence, and next step."
        )
        data["cards"]["title"] = f"{total} commands, {group_count} groups"

    notes = GROUP_NOTE_ZH if zh else GROUP_NOTE_EN
    items = []
    for g in manifest["groups"]:
        cmds = ", ".join(command_name(c) for c in g["commands"])
        note = notes.get(g["id"], "")
        desc = f"{cmds} — {note}" if note else cmds
        items.append(
            {
                "title": g["title_zh"] if zh else g["title_en"],
                "desc": desc,
                "url": f"docs/reference/#group-{g['index']}",
                "icon": GROUP_ICONS.get(g["id"], "fa-solid fa-terminal"),
            }
        )
    data["cards"]["items"] = items
    return json.dumps(data, indent=2, ensure_ascii=False) + "\n"


def replace_marker_block(text: str, marker: str, replacement: str, path: Path) -> str:
    start_tag = f"<!-- GENERATED:{marker}:START -->"
    end_tag = f"<!-- GENERATED:{marker}:END -->"
    pattern = re.compile(
        re.escape(start_tag) + r"\n.*?\n" + re.escape(end_tag),
        re.DOTALL,
    )
    if not pattern.search(text):
        raise ValueError(f"{path}: missing marker block {start_tag} ... {end_tag}")
    new_block = f"{start_tag}\n{replacement}\n{end_tag}"
    return pattern.sub(lambda _: new_block, text, count=1)


def apply_or_check(targets: list[tuple[Path, str]], write: bool) -> int:
    diffs: list[str] = []
    for path, expected in targets:
        current = path.read_text(encoding="utf-8") if path.exists() else ""
        if current == expected:
            continue
        if write:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(expected, encoding="utf-8")
            print(f"updated {path}")
        else:
            diff = "".join(
                difflib.unified_diff(
                    current.splitlines(keepends=True),
                    expected.splitlines(keepends=True),
                    fromfile=f"{path} (actual)",
                    tofile=f"{path} (expected)",
                )
            )
            diffs.append(diff or f"{path}: content mismatch")
    if diffs:
        for d in diffs:
            sys.stderr.write(d)
            if not d.endswith("\n"):
                sys.stderr.write("\n")
        return 1
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--readme", type=Path, default=DEFAULT_README)
    parser.add_argument("--readme-zh", type=Path, default=DEFAULT_README_ZH)
    parser.add_argument("--docs-repo", type=Path, default=DEFAULT_DOCS_REPO)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true", help="Write generated blocks/files")
    mode.add_argument("--check", action="store_true", help="Verify parity without editing")
    mode.add_argument("--check-main", action="store_true", help="Verify main-repo README parity only")
    args = parser.parse_args()

    manifest = load_manifest(args.manifest)

    readme_text = args.readme.read_text(encoding="utf-8")
    readme_text = replace_marker_block(readme_text, "CLI-COMMANDS-EN", render_readme_table(manifest, zh=False), args.readme)

    readme_zh_text = args.readme_zh.read_text(encoding="utf-8")
    readme_zh_text = replace_marker_block(readme_zh_text, "CLI-COMMANDS-ZH", render_readme_table(manifest, zh=True), args.readme_zh)

    targets: list[tuple[Path, str]] = [
        (args.readme, readme_text),
        (args.readme_zh, readme_zh_text),
    ]

    if args.docs_repo is not None and not args.check_main:
        docs_root = args.docs_repo
        targets.append((docs_root / "content" / "docs" / "cli-reference.md", render_cli_reference(manifest, zh=False)))
        targets.append((docs_root / "content" / "docs" / "cli-reference.zh.md", render_cli_reference(manifest, zh=True)))

        for rel, marker, zh in [
            ("content/docs/reference/_index.md", "CLI-GROUPS-EN", False),
            ("content/docs/reference/_index.zh.md", "CLI-GROUPS-ZH", True),
            ("content/docs/features/_index.md", "CLI-GROUPS-EN", False),
            ("content/docs/features/_index.zh.md", "CLI-GROUPS-ZH", True),
        ]:
            fpath = docs_root / rel
            updated = replace_marker_block(
                fpath.read_text(encoding="utf-8"),
                marker,
                render_groups_overview(manifest, zh=zh),
                fpath,
            )
            targets.append((fpath, updated))

        for rel, zh in [("data/home/en.yaml", False), ("data/home/zh.yaml", True)]:
            fpath = docs_root / rel
            targets.append((fpath, render_home_yaml(fpath.read_text(encoding="utf-8"), manifest, zh=zh)))

    return apply_or_check(targets, write=args.write)


if __name__ == "__main__":
    raise SystemExit(main())
