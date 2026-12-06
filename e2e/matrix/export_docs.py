#!/usr/bin/env python3
"""Export MECE command-matrix cases (e2e/matrix/cases.json) to bilingual Hugo docs in kbdiag-docs."""

import json
import shlex
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES_PATH = ROOT / "e2e" / "matrix" / "cases.json"
DEFAULT_DOCS_DIR = ROOT.parent / "kbdiag-docs" / "content" / "docs"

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
        "C",
        True,
        "Hidden Compatibility Aliases (Smoke)",
        "隐藏兼容路由（向后兼容冒烟）",
    ),
]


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
        return f'[{stem}]({{{{< relref "/docs/reference/{stem}" >}}}})'
    label = "手册总览" if zh else "Reference"
    return f'[{label}]({{{{< relref "/docs/reference" >}}}})'


def render_doc(cases, zh=False):
    total = len(cases)
    visible_cmds = len({c["command_path"] for c in cases if not c["id"].startswith("C-compat-")})
    compat_cnt = sum(1 for c in cases if c["id"].startswith("C-compat-"))

    if zh:
        lines = [
            "---",
            'title: "命令组合测试矩阵"',
            'linkTitle: "命令矩阵"',
            'description: "基于 MECE 原则的 kbdiag v2.1.0 全量命令与参数组合基线，同步回归验证脚本。"',
            "weight: 50",
            "---",
            "",
            f"本页由 `e2e/matrix/cases.json` 自动生成，覆盖 **{visible_cmds} 个可见命令路径**（100% 参数标志位与 0 重复，通过 `TestMECECommandMatrixCoverage` 机械校验）以及 **{compat_cnt} 个隐藏兼容路由**，共 **{total} 条用例**。",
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
            'description: "MECE-enumerated CLI command and flag matrix for kbdiag v2.1.0, synced with regression tests."',
            "weight: 50",
            "---",
            "",
            f"Generated directly from `e2e/matrix/cases.json`, covering **{visible_cmds} visible command paths** (100% flag coverage, zero duplicates, enforced by `TestMECECommandMatrixCoverage`) plus **{compat_cnt} hidden compatibility aliases** (**{total} cases total**).",
            "",
            "- Command cards: [Command reference]({{< relref \"/docs/reference\" >}})",
            "- Output conventions & verdicts: [Read results]({{< relref \"/docs/get-started/reading-results\" >}})",
            "",
        ]

    for domain, is_compat, title_en, title_zh in SECTIONS:
        subset = [
            c
            for c in cases
            if c["domain"] == domain and (c["id"].startswith("C-compat-") == is_compat)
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
    cases = json.loads(CASES_PATH.read_text())
    docs_dir = DEFAULT_DOCS_DIR
    en_path = docs_dir / "command-matrix.md"
    zh_path = docs_dir / "command-matrix.zh.md"
    en_path.write_text(render_doc(cases, zh=False))
    zh_path.write_text(render_doc(cases, zh=True))
    print(f"Wrote {en_path} ({len(cases)} cases)")
    print(f"Wrote {zh_path} ({len(cases)} cases)")


if __name__ == "__main__":
    main()
