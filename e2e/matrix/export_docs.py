#!/usr/bin/env python3
"""Export MECE command-matrix cases (e2e/matrix/cases.json) to bilingual Hugo docs in site/."""

import argparse
import difflib
import json
import re
import shlex
import sys
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES_PATH = ROOT / "e2e" / "matrix" / "cases.json"
DEFAULT_DOCS_DIR = ROOT / "site" / "content" / "docs"

CANONICAL_DOC_STEM = {
    "profile": "status",
    "progress": "session",
    "sessions": "session",
    "waits": "session",
    "locks": "lock",
    "trx": "txn",
    "top": "sql",
    "obj": "object",
    "table": "object",
    "top-objects": "object",
    "seq": "object",
    "vacuum": "maint",
    "freeze": "maint",
    "archive": "wal",
    "checkpoint": "wal",
    "repl": "ha",
    "slots": "ha",
    "cluster": "ha",
    "inst": "server",
    "params": "server",
    "license": "server",
}

SECTIONS = [
    (
        "A",
        False,
        "Domain A: Global, Session, Lock, Txn, Check",
        "域 A：全局、会话、锁、事务与巡检",
    ),
    (
        "B",
        False,
        "Domain B: SQL, Space, Object",
        "域 B：SQL、空间与对象分析",
    ),
    (
        "C",
        False,
        "Domain C: Progress, Maint, WAL, Replication, Server",
        "域 C：进度、维护、WAL、复制与实例",
    ),
    (
        None,
        True,
        "Compatibility and Command Smoke Tests",
        "兼容性与命令冒烟测试",
    ),
]


TABLE_CASE_ID_RE = re.compile(r"(?m)^\|\s*`([^`|]+)`\s*\|")


def verify_exported_case_ids(cases, doc_text, label="matrix doc"):
    """Independently verify rendered Markdown table case IDs match cases.json 1-to-1."""
    errors = []
    expected_list = [c["id"] for c in cases]
    expected_counts = Counter(expected_list)
    source_dups = sorted(cid for cid, cnt in expected_counts.items() if cnt > 1)
    if source_dups:
        errors.append(f"{label}: duplicate case IDs in cases.json: {source_dups}")

    actual_list = TABLE_CASE_ID_RE.findall(doc_text)
    actual_counts = Counter(actual_list)
    doc_dups = sorted(cid for cid, cnt in actual_counts.items() if cnt > 1)
    if doc_dups:
        errors.append(f"{label}: duplicate exported case IDs ({len(doc_dups)}): {doc_dups[:10]}")

    expected_set = set(expected_list)
    actual_set = set(actual_list)
    missing = sorted(expected_set - actual_set)
    unexpected = sorted(actual_set - expected_set)
    if missing:
        errors.append(f"{label}: missing exported case IDs ({len(missing)}): {missing[:10]}")
    if unexpected:
        errors.append(f"{label}: unexpected exported case IDs ({len(unexpected)}): {unexpected[:10]}")
    if len(actual_list) != len(expected_list) and not (doc_dups or missing or unexpected):
        errors.append(f"{label}: row count {len(actual_list)} != {len(expected_list)}")
    return errors


def md_escape_cell(text):
    return str(text).replace("|", "\\|").replace("\n", " ").strip()


def format_command(case):
    parts = [case["command_path"]] + [shlex.quote(a) if (" " in a or a == "") else a for a in case.get("args", [])]
    cmd = " ".join(parts).replace("`", "\\`").replace("|", "\\|")
    return f"`{cmd}`"


def format_target(case, zh=False):
    role = case["target_role"]
    user = case["db_user"]
    db = case["db_name"]
    role_zh = {"host": "本机", "primary": "主库", "standby": "备库"}.get(role, role)
    label_role = role_zh if zh else role
    if user in ("none", ""):
        return f"`{label_role}`"
    return f"`{label_role}` / `{user}` (`{db}`)"


def format_doc_link(case, zh=False):
    ref = case.get("doc_ref", "")
    if ref.startswith("reference/") and ref.endswith(".md"):
        stem = ref[len("reference/") : -len(".md")]
        stem = CANONICAL_DOC_STEM.get(stem, stem)
        return f'[{stem}]({{{{< relref "/docs/reference/{stem}" >}}}})'
    label = "手册总览" if zh else "Reference"
    return f'[{label}]({{{{< relref "/docs/reference" >}}}})'


def render_doc(cases, zh=False):
    total = len(cases)
    manifest = json.loads((ROOT / "cmd/kbdiag/testdata/cli-manifest.json").read_text())
    visible = {m["path"] for m in manifest if not m["hidden"]}
    aliases = {
        m["path"].rsplit(" ", 1)[0] + " " + alias
        for m in manifest if not m["hidden"] for alias in m["aliases"] or []
    }
    paths = {c["command_path"] for c in cases if not c["id"].startswith("C-compat-")}
    unknown = paths - visible - aliases
    if unknown:
        raise ValueError(f"Unrecognized matrix paths: {sorted(unknown)}")
    canonical = len((paths & visible) - {"kbdiag"})
    roots = int("kbdiag" in paths)
    alias_count = len(paths & aliases)
    compat_cnt = sum(1 for c in cases if c["id"].startswith("C-compat-"))

    if zh:
        lines = [
            "---",
            'title: "命令组合测试矩阵"',
            'linkTitle: "命令矩阵"',
            'description: "基于 MECE 原则的 kbdiag 全量命令与参数组合基线，同步回归验证脚本。"',
            "weight: 50",
            "---",
            "",
            f"本页由 `e2e/matrix/cases.json` 自动生成，覆盖 **{canonical} 条非根规范路径、{roots} 条根路径、{alias_count} 条别名路径**（`TestMECECommandMatrixCoverage` 核对公开路径、声明的参数覆盖与用例去重）以及 **{compat_cnt} 条兼容性与命令冒烟用例**，共 **{total} 条用例**。",
            "",
            "- 查看核心排查入口：[命令手册]({{< relref \"/docs/reference\" >}})",
            "- 查看输出约定与判定等级：[读懂证据]({{< relref \"/docs/get-started/reading-results\" >}})",
            "",
        ]
    else:
        lines = [
            "---",
            'title: "Command Combination Matrix"',
            'linkTitle: "Command Matrix"',
            'description: "MECE-enumerated CLI command and flag matrix for kbdiag, synced with regression tests."',
            "weight: 50",
            "---",
            "",
            f"Generated directly from `e2e/matrix/cases.json`, covering **{canonical} canonical non-root paths, {roots} root path and {alias_count} alias paths** (`TestMECECommandMatrixCoverage` checks public routes, declared flag coverage and duplicate cases) plus **{compat_cnt} compatibility and command smoke tests** (**{total} cases total**).",
            "",
            "- Command cards: [Command reference]({{< relref \"/docs/reference\" >}})",
            "- Output conventions & verdicts: [Read results]({{< relref \"/docs/get-started/reading-results\" >}})",
            "",
        ]

    for domain, is_compat, title_en, title_zh in SECTIONS:
        subset = [
            c
            for c in cases
            if (domain is None or c["domain"] == domain) and (c["id"].startswith("C-compat-") == is_compat)
        ]
        if not subset:
            continue
        lines.append(f"## {title_zh if zh else title_en}")
        lines.append("")
        if zh:
            lines.append("| 用例 ID | 命令与参数组合 | 目标角色 / 用户 | 预期退出码 | 覆盖目的 | 参考卡片 |")
        else:
            lines.append("| Case ID | Command & Arguments | Target / User | Expected Exit | Purpose | Reference |")
        lines.append("|---|---|---|---|---|---|")
        for c in subset:
            exits = ", ".join(str(x) for x in c["expected_exits"])
            purpose = md_escape_cell(c.get("purpose_zh") or c["purpose"] if zh else c["purpose"])
            lines.append(
                f"| `{c['id']}` | {format_command(c)} | {format_target(c, zh=zh)} | `{exits}` | {purpose} | {format_doc_link(c, zh=zh)} |"
            )
        lines.append("")

    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description="Export or verify bilingual command-matrix Hugo docs.")
    parser.add_argument("--docs-dir", type=Path, default=DEFAULT_DOCS_DIR, help="Destination content/docs directory")
    parser.add_argument("--check", action="store_true", help="Read-only drift check; exit 1 if files differ or are missing")
    args = parser.parse_args()

    cases = json.loads(CASES_PATH.read_text())
    outputs = [
        (args.docs_dir / "command-matrix.md", render_doc(cases, zh=False)),
        (args.docs_dir / "command-matrix.zh.md", render_doc(cases, zh=True)),
    ]

    for path, expected in outputs:
        gen_errors = verify_exported_case_ids(cases, expected, label=f"generated {path.name}")
        if gen_errors:
            for err in gen_errors:
                print(err, file=sys.stderr)
            return 1

    if args.check:
        drift = False
        for path, expected in outputs:
            if not path.is_file():
                print(f"MISSING: {path}", file=sys.stderr)
                drift = True
                continue
            actual = path.read_text()
            id_errors = verify_exported_case_ids(cases, actual, label=str(path))
            if id_errors:
                drift = True
                for err in id_errors:
                    print(err, file=sys.stderr)
            if actual != expected:
                drift = True
                print(f"DRIFT: {path}", file=sys.stderr)
                for line in list(difflib.unified_diff(actual.splitlines(), expected.splitlines(), fromfile=str(path), tofile="generated", lineterm=""))[:40]:
                    print(line, file=sys.stderr)
        if drift:
            return 1
        print(f"OK: {len(outputs)} matrix docs match e2e/matrix/cases.json ({len(cases)} cases)")
        return 0

    for path, content in outputs:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)
        print(f"Wrote {path} ({len(cases)} cases)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
