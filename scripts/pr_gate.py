#!/usr/bin/env python3
"""PR task-card, commit-type, golden rationale, sensitive-path, and granularity gate."""

from __future__ import annotations

import json
import os
import re
import sys
import urllib.request
from pathlib import Path

REQUIRED_SECTIONS = [
    "验收标准",
    "用户批准",
    "影响清单",
    "验证证据",
    "NOT RUN 项",
    "风险与回滚",
]

PLACEHOLDER_ONLY_RE = re.compile(r"^(?:todo|tbd|待补充|待填写|\.\.\.|-|\*)+$", re.IGNORECASE)
CONVENTIONAL_TITLE_RE = re.compile(
    r"^(?:feat|fix|security|docs|test|refactor|chore|ci)(?:\([a-zA-Z0-9._/-]+\))?(?:!)?:\s+\S+"
)
MERGE_TITLE_RE = re.compile(r"^Merge (?:branch|pull request)\b")
GOLDEN_PATH_RE = re.compile(
    r"^internal/scenario/testdata/(?:.*\.txt\.golden|contract-baseline\.json)$"
)
SENSITIVE_PREFIXES = (
    "internal/conn/",
    "internal/facts/credentials",
    "internal/report/check_html",
    "cmd/kbdiag/guardrails_test.go",
)
GRANULARITY_EXCLUDE_PREFIXES = (
    "internal/scenario/testdata/",
    "cmd/kbdiag/testdata/cli-manifest.json",
)
MAX_FILES_WARN = 20
MAX_LINES_WARN = 800


def strip_html_comments(text: str) -> str:
    return re.sub(r"<!--[\s\S]*?-->", "", text)


def parse_sections(body: str) -> dict[str, str]:
    """Parse ## and ### headings from PR body into {heading: content}."""
    cleaned = strip_html_comments(body or "")
    matches = list(re.finditer(r"(?m)^#{2,3}\s+(.+?)\s*$", cleaned))
    sections: dict[str, str] = {}
    for i, m in enumerate(matches):
        heading = m.group(1).strip()
        start = m.end()
        # End at the next heading of the same or higher level (or any heading for leaf checks).
        end = matches[i + 1].start() if i + 1 < len(matches) else len(cleaned)
        sections[heading] = cleaned[start:end].strip()
    return sections


def is_meaningful_content(content: str) -> bool:
    lines = [ln.strip() for ln in content.splitlines() if ln.strip()]
    if not lines:
        return False
    return any(not PLACEHOLDER_ONLY_RE.match(ln) for ln in lines)


def is_test_or_fixture(path: str) -> bool:
    return path.endswith("_test.go") or "/testdata/" in path


def pr_title_type(title: str) -> str | None:
    if MERGE_TITLE_RE.match(title or ""):
        return "merge"
    m = re.match(r"^([a-z]+)(?:\([^)]+\))?(?:!)?:\s+\S+", title or "")
    return m.group(1) if m else None


def evaluate_pr(
    title: str,
    body: str,
    files: list[dict],
    commit_messages: list[str] | None = None,
    *,
    is_draft: bool = False,
    head_sha: str = "",
) -> tuple[list[str], list[str], list[str]]:
    errors: list[str] = []
    warnings: list[str] = []
    notes: list[str] = []

    sections = parse_sections(body)

    # 1. Mandatory 6 task-card sections
    for req in REQUIRED_SECTIONS:
        val = sections.get(req, "")
        if req not in sections:
            errors.append(f"PR body missing mandatory section '## {req}'")
        elif not is_meaningful_content(val):
            errors.append(f"PR body section '## {req}' is empty or placeholder-only")

    approval_section = sections.get("用户批准", "")
    if not is_draft and len(head_sha.strip()) >= 7 and is_meaningful_content(approval_section):
        approval_shas = re.findall(r"\b[0-9a-f]{7,40}\b", approval_section.lower())
        if not any(head_sha.strip().lower().startswith(tok) for tok in approval_shas):
            warnings.append(
                f"Approval SHA mismatch warning (non-blocking): '## 用户批准' does not reference current HEAD {head_sha[:7]}."
            )

    impact = sections.get("影响清单", "")
    if impact and not re.search(r"\[[xX]\]", impact):
        errors.append("PR section '## 影响清单' must check at least one [x] item")

    if re.search(r"(?im)^-\s*\[[xX]\]\s*双仓", impact):
        if "kbdiag-docs" not in (body or "") or not re.search(
            r"(?:kbdiag-docs[`']?(?:/pull/|/commit/|#|\s+[`']?v\d|\s+[0-9a-f]{7,40})|https://github\.com/[^/\s]+/kbdiag-docs/)",
            body or "",
        ):
            errors.append(
                "Dual-repo ('双仓') is checked in '## 影响清单', but no kbdiag-docs PR/commit reference was found in PR body"
            )

    # 2. Conventional Commit PR title
    ctype = pr_title_type(title)
    if not MERGE_TITLE_RE.match(title or "") and not CONVENTIONAL_TITLE_RE.match(title or ""):
        errors.append(
            f"PR title {title!r} must follow Conventional Commits: feat|fix|security|docs|test|refactor|chore|ci[(scope)]: summary"
        )

    # Collect changed paths (including previous_filename for renames)
    changed_paths: list[str] = []
    for f in files:
        for key in ("filename", "previous_filename"):
            p = f.get(key)
            if p and p not in changed_paths:
                changed_paths.append(p)

    # 3. Golden / baseline rationale check
    golden_hits = [p for p in changed_paths if GOLDEN_PATH_RE.match(p)]
    if golden_hits:
        rationale = sections.get("Golden 变更原因摘要", "")
        has_commit_rationale = any(
            "golden" in msg.lower() and len(msg.strip().splitlines()[0]) >= 20
            for msg in (commit_messages or [])
        )
        if not is_meaningful_content(rationale) and not has_commit_rationale:
            errors.append(
                f"Golden/baseline files changed ({', '.join(golden_hits[:3])}) without non-empty '### Golden 变更原因摘要'"
            )

    # 4. Sensitive security / read-only path check
    sensitive_hits = [p for p in changed_paths if p.startswith(SENSITIVE_PREFIXES)]
    if sensitive_hits:
        notes.append(
            f"[SECURITY NOTICE] Touches security/read-only paths ({', '.join(sensitive_hits)}); highlight in Release Notes if fix/security."
        )
        all_tests = all(is_test_or_fixture(p) for p in changed_paths)
        allowed_types = {"fix", "security", "feat"}
        if all_tests:
            allowed_types.add("test")
        if ctype is not None and ctype != "merge" and ctype not in allowed_types:
            errors.append(
                f"PR touches security/read-only paths ({', '.join(sensitive_hits)}); title type {ctype!r} is disallowed (use one of {sorted(allowed_types)})"
            )

    # 5. Granularity soft warning
    substantive_files = [
        f
        for f in files
        if not f.get("filename", "").startswith(GRANULARITY_EXCLUDE_PREFIXES)
    ]
    sub_count = len(substantive_files)
    sub_lines = sum(int(f.get("additions", 0)) + int(f.get("deletions", 0)) for f in substantive_files)
    if sub_count > MAX_FILES_WARN or sub_lines > MAX_LINES_WARN:
        warnings.append(
            f"Large PR granularity warning: {sub_count} substantive files (limit {MAX_FILES_WARN}), {sub_lines} changed lines (limit {MAX_LINES_WARN}). Consider splitting."
        )

    return errors, warnings, notes


def github_get_paginated(url: str, token: str) -> list[dict]:
    items: list[dict] = []
    next_url: str | None = url
    while next_url:
        req = urllib.request.Request(
            next_url,
            headers={
                "Accept": "application/vnd.github+json",
                "Authorization": f"Bearer {token}",
                "X-GitHub-Api-Version": "2022-11-28",
                "User-Agent": "kbdiag-pr-gate",
            },
        )
        with urllib.request.urlopen(req, timeout=20) as resp:
            page = json.loads(resp.read().decode("utf-8"))
            if isinstance(page, list):
                items.extend(page)
            link = resp.headers.get("Link", "")
            m = re.search(r'<([^>]+)>;\s*rel="next"', link)
            next_url = m.group(1) if m else None
    return items


def main() -> int:
    event_path = os.environ.get("GITHUB_EVENT_PATH")
    if not event_path or not Path(event_path).is_file():
        print("GITHUB_EVENT_PATH missing; cannot inspect PR", file=sys.stderr)
        return 1

    event = json.loads(Path(event_path).read_text(encoding="utf-8"))
    pr = event.get("pull_request")
    if not pr:
        print("No pull_request payload found; skipping.")
        return 0

    title = pr.get("title") or ""
    body = pr.get("body") or ""
    is_draft = bool(pr.get("draft", False))
    head_sha = (pr.get("head") or {}).get("sha") or ""
    pr_num = pr.get("number")
    repo = os.environ.get("GITHUB_REPOSITORY")
    token = os.environ.get("GITHUB_TOKEN", "")

    files: list[dict] = []
    commits: list[str] = []
    if repo and pr_num and token:
        # Fetch live PR metadata so workflow reruns after PR body/title edits
        # evaluate the current PR text instead of the stale event snapshot.
        req = urllib.request.Request(
            f"https://api.github.com/repos/{repo}/pulls/{pr_num}",
            headers={
                "Accept": "application/vnd.github+json",
                "Authorization": f"Bearer {token}",
                "X-GitHub-Api-Version": "2022-11-28",
                "User-Agent": "kbdiag-pr-gate",
            },
        )
        with urllib.request.urlopen(req, timeout=20) as resp:
            live_pr = json.loads(resp.read().decode("utf-8"))
            title = live_pr.get("title") or title
            body = live_pr.get("body") or body
            is_draft = bool(live_pr.get("draft", is_draft))
            head_sha = (live_pr.get("head") or {}).get("sha") or head_sha
        files = github_get_paginated(
            f"https://api.github.com/repos/{repo}/pulls/{pr_num}/files?per_page=100",
            token,
        )
        raw_commits = github_get_paginated(
            f"https://api.github.com/repos/{repo}/pulls/{pr_num}/commits?per_page=100",
            token,
        )
        commits = [c.get("commit", {}).get("message", "") for c in raw_commits]

    errors, warnings, notes = evaluate_pr(
        title, body, files, commits, is_draft=is_draft, head_sha=head_sha
    )

    summary_lines = ["### PR Task Card & Hygiene Report", ""]
    for n in notes:
        summary_lines.append(f"- **Note**: {n}")
    for w in warnings:
        summary_lines.append(f"- **Warning**: {w}")
        print(f"::warning::{w}")
    for e in errors:
        summary_lines.append(f"- **FAIL**: {e}")
        print(f"::error::{e}", file=sys.stderr)
    if not errors and not warnings:
        summary_lines.append("- **PASS**: All task card, commit-type, golden, and granularity checks passed.")

    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary_path:
        with open(summary_path, "a", encoding="utf-8") as sf:
            sf.write("\n".join(summary_lines) + "\n")

    return 1 if errors else 0


if __name__ == "__main__":
    raise SystemExit(main())
