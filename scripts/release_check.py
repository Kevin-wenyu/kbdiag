#!/usr/bin/env python3
"""Release gate verifier (CI check-run parity, chronicle SHA, docs parity) and notes builder."""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

SENSITIVE_PREFIXES = (
    "internal/conn/",
    "internal/facts/credentials",
    "internal/report/check_html",
    "cmd/kbdiag/guardrails_test.go",
)


def sh(cmd: list[str], cwd: Path | None = None) -> str:
    p = subprocess.run(cmd, cwd=str(cwd) if cwd else None, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if p.returncode != 0:
        raise RuntimeError(f"command {' '.join(cmd)} failed ({p.returncode}): {p.stderr.strip()}")
    return p.stdout.strip()


def gh_get(url: str, token: str) -> tuple[dict, str]:
    req = urllib.request.Request(
        url,
        headers={
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {token}",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "kbdiag-release-check",
        },
    )
    with urllib.request.urlopen(req, timeout=20) as resp:
        return json.loads(resp.read().decode("utf-8")), resp.headers.get("Link", "")


def gh_get_paginated_key(url: str, key: str, token: str) -> list[dict]:
    items: list[dict] = []
    next_url: str | None = url
    while next_url:
        data, link = gh_get(next_url, token)
        items.extend(data.get(key) or [])
        m = re.search(r'<([^>]+)>;\s*rel="next"', link)
        next_url = m.group(1) if m else None
    return items


def check_chronicle_entry(chronicle_dir: Path, tag: str, accepted_shas: list[str]) -> list[str]:
    """Verify docs/chronicle/*.md contains an entry mentioning tag and one of the accepted commit SHAs."""
    if not chronicle_dir.is_dir():
        return [f"Missing chronicle directory: {chronicle_dir}"]
    short_shas = [s[:7] for s in accepted_shas if s]
    files = sorted(chronicle_dir.glob("*.md"))
    for md in reversed(files):
        text = md.read_text(encoding="utf-8")
        if tag in text and any(sh_short in text for sh_short in short_shas):
            return []
    return [
        f"docs/chronicle/*.md missing release handoff referencing tag {tag!r} and any commit SHA {short_shas}"
    ]


def check_manifest_exists(kbdiag_dir: Path) -> list[str]:
    """Verify the single-source cli-manifest.json exists."""
    kb_manifest = kbdiag_dir / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json"
    if not kb_manifest.is_file():
        return [f"Missing main cli-manifest.json: {kb_manifest}"]
    return []


def verify_ci_success(
    repo: str,
    sha: str,
    workflow_name: str,
    job_name: str,
    token: str,
    event: str = "push",
    branch: str = "main",
    timeout_s: int = 300,
    poll_interval_s: int = 10,
) -> None:
    deadline = time.monotonic() + timeout_s
    while True:
        runs_url = (
            f"https://api.github.com/repos/{repo}/actions/runs"
            f"?event={event}&branch={branch}&head_sha={sha}&per_page=100"
        )
        runs = gh_get_paginated_key(runs_url, "workflow_runs", token)
        matching = [r for r in runs if r.get("name") == workflow_name]
        if matching:
            latest = sorted(matching, key=lambda r: r.get("run_number", 0), reverse=True)[0]
            if latest.get("status") == "completed":
                jobs = gh_get_paginated_key(
                    f"https://api.github.com/repos/{repo}/actions/runs/{latest['id']}/jobs?per_page=100",
                    "jobs",
                    token,
                )
                target = next((j for j in jobs if j.get("name") == job_name), None)
                if target and target.get("status") == "completed" and target.get("conclusion") == "success":
                    return
                raise RuntimeError(
                    f"{repo}@{sha[:7]} workflow {workflow_name!r} job {job_name!r} did not succeed: "
                    f"run={latest.get('conclusion')} job={target.get('conclusion') if target else 'missing'}"
                )
        if time.monotonic() >= deadline:
            raise RuntimeError(
                f"Timed out waiting for {repo}@{sha[:7]} workflow {workflow_name!r} job {job_name!r} on {branch}"
            )
        time.sleep(poll_interval_s)


def build_release_notes(
    repo_dir: Path,
    tag: str,
    peeled_sha: str,
    go_version: str,
    sums: str,
    prev_tag: str | None = None,
) -> str:
    if prev_tag is None:
        tags_raw = sh(["git", "tag", "--merged", peeled_sha, "--sort=-v:refname", "v2.*"], cwd=repo_dir)
        tags = [t.strip() for t in tags_raw.splitlines() if t.strip() and t.strip() != tag]
        prev_tag = tags[0] if tags else ""

    if tag == "v2.4.0":
        notes = """## Highlights

- Start with `kbdiag status`, then follow the suggested commands. The CLI now groups 12 top-level commands into six sections. Existing command paths still work.
- Inspect partition trees with `kbdiag object partition --tree --bounds`. Capacity estimates count each leaf once, even across schemas.

## Security & Read-Only Fixes

- Use `kbdiag object table <name> --catalog-only` during DDL to skip size and index-definition calls that lock the target.
- Explicit zero or negative `--exact-budget` values now return exit code 64 before connecting.

## Features

- Use `status sample` to compare activity over time and distinguish client sessions from background workers.
- Rank databases and tablespaces with `space db` and `space tablespace`. Check replication slots and archive backlog with `wal retention`.
- Review maintenance and replication with `maint` and `ha`. Follow the [command guides](https://kevin-wenyu.github.io/kbdiag/docs/reference/) in English or Chinese.

## Bug Fixes

- Incomplete table and cluster checks now return `UNKNOWN` unless a confirmed warning or failure takes precedence.
- Ordinary inheritance no longer counts as partitioning. Parent table pages no longer inflate local heap estimates.
- Follow-up commands preserve the selected database and catalog-only mode when inspecting child tables."""
    else:
        notes = categorized_changes(repo_dir, prev_tag, peeled_sha)

    if prev_tag:
        notes += f"\n\nFull Changelog: https://github.com/Kevin-wenyu/kbdiag/compare/{prev_tag}...{tag}"
    return notes + f"""

<details><summary>Build & Verification Details</summary>

```text
tag={tag}
Source commit: peeled_sha={peeled_sha}
Go version: go_version={go_version}
SHA256SUMS
{sums.rstrip()}
```

Verification: pending

</details>
"""


def categorized_changes(repo_dir: Path, prev_tag: str, peeled_sha: str) -> str:
    rev_range = f"{prev_tag}..{peeled_sha}" if prev_tag else peeled_sha
    log = sh(["git", "log", "--no-merges", "--format=%H%x1f%s", rev_range], cwd=repo_dir)
    sections = {"security": [], "feat": [], "fix": []}
    for line in log.splitlines():
        sha, _, subject = line.partition("\x1f")
        match = re.fullmatch(r"(security|feat|fix)(?:\(([^)]+)\))?!?: (.+)", subject)
        if not match or match[2] in {"ci", "docs", "test", "release", "chore"}:
            continue
        kind, _, description = match.groups()
        if kind == "fix":
            paths = sh(["git", "diff-tree", "--no-commit-id", "--name-only", "-r", sha], cwd=repo_dir)
            if any(path.startswith(SENSITIVE_PREFIXES) for path in paths.splitlines()):
                kind = "security"
        sections[kind].append("- " + description)
    highlights = (sections["security"] + sections["feat"] + sections["fix"])[:2]
    blocks = []
    for title, items in (("Highlights", highlights), ("Security & Read-Only Fixes", sections["security"]),
                         ("Features", sections["feat"]), ("Bug Fixes", sections["fix"])):
        blocks.append(f"## {title}\n\n" + ("\n".join(items) or "No changes in this category."))
    return "\n\n".join(blocks)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="cmd", required=True)

    vg = sub.add_parser("verify-gates")
    vg.add_argument("--tag", required=True)
    vg.add_argument("--repo", required=True)
    vg.add_argument("--kbdiag-dir", type=Path, default=Path("."))

    rn = sub.add_parser("release-notes")
    rn.add_argument("--tag", required=True)
    rn.add_argument("--peeled-sha", required=True)
    rn.add_argument("--kbdiag-dir", type=Path, default=Path("."))
    rn.add_argument("--go-version", required=True)
    rn.add_argument("--sums", type=Path, required=True)
    rn.add_argument("--out", type=Path, required=True)

    args = parser.parse_args()

    if args.cmd == "release-notes":
        notes = build_release_notes(args.kbdiag_dir, args.tag, args.peeled_sha, args.go_version,
                                    args.sums.read_text(encoding="utf-8"))
        args.out.write_text(notes, encoding="utf-8")
        return 0

    token = os.environ.get("GITHUB_TOKEN", "")
    if not token:
        print("GITHUB_TOKEN is required", file=sys.stderr)
        return 1

    peeled_sha = sh(["git", "rev-parse", f"{args.tag}^{{commit}}"], cwd=args.kbdiag_dir)
    sh(["git", "merge-base", "--is-ancestor", peeled_sha, "origin/main"], cwd=args.kbdiag_dir)
    parent_sha = ""
    try:
        parent_sha = sh(["git", "rev-parse", f"{peeled_sha}^"], cwd=args.kbdiag_dir)
    except RuntimeError:
        pass

    errors = check_chronicle_entry(args.kbdiag_dir / "docs" / "chronicle", args.tag, [peeled_sha, parent_sha])
    errors.extend(check_manifest_exists(args.kbdiag_dir))
    if errors:
        for e in errors:
            print(e, file=sys.stderr)
        return 1

    verify_ci_success(args.repo, peeled_sha, "CI", "Vet, test, doc hygiene", token, event="push", branch="main")
    verify_ci_success(args.repo, peeled_sha, "Deploy to GitHub Pages", "Build Pages artifact", token, event="push", branch="main")

    # Write GitHub Actions outputs if running in Actions
    gh_out = os.environ.get("GITHUB_OUTPUT")
    if gh_out:
        with open(gh_out, "a", encoding="utf-8") as f:
            f.write(f"peeled_sha={peeled_sha}\n")
    print(f"Release gates PASSED: tag={args.tag} sha={peeled_sha}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
