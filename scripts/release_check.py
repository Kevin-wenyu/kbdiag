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
    """Verify chronicle/*.md contains an entry mentioning tag and one of the accepted commit SHAs."""
    if not chronicle_dir.is_dir():
        return [f"Missing chronicle directory: {chronicle_dir}"]
    short_shas = [s[:7] for s in accepted_shas if s]
    files = sorted(chronicle_dir.glob("*.md"))
    for md in reversed(files):
        text = md.read_text(encoding="utf-8")
        if tag in text and any(sh_short in text for sh_short in short_shas):
            return []
    return [
        f"chronicle/*.md missing release handoff referencing tag {tag!r} and any commit SHA {short_shas}"
    ]


def check_docs_manifest_parity(kbdiag_dir: Path, docs_dir: Path) -> list[str]:
    """Verify docs repo cli-manifest.json is byte-identical to kbdiag cli-manifest.json."""
    kb_manifest = kbdiag_dir / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json"
    docs_manifest = docs_dir / "cli-manifest.json"
    if not kb_manifest.is_file():
        return [f"Missing main cli-manifest.json: {kb_manifest}"]
    if not docs_manifest.is_file():
        return [f"Missing docs cli-manifest.json: {docs_manifest}"]
    if kb_manifest.read_bytes() != docs_manifest.read_bytes():
        return [
            f"Docs manifest mismatch: {docs_manifest} differs from {kb_manifest}; run scripts/sync-cli-docs.py --write --docs-repo"
        ]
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
    docs_sha: str,
    prev_tag: str | None = None,
) -> str:
    if prev_tag is None:
        tags_raw = sh(["git", "tag", "--merged", peeled_sha, "--sort=-v:refname", "v2.*"], cwd=repo_dir)
        tags = [t.strip() for t in tags_raw.splitlines() if t.strip() and t.strip() != tag]
        prev_tag = tags[0] if tags else ""

    rev_range = f"{prev_tag}..{peeled_sha}" if prev_tag else peeled_sha
    log_raw = sh(["git", "log", "--no-merges", "--format=%H\x1f%s", rev_range], cwd=repo_dir)

    sec_items: list[str] = []
    feat_items: list[str] = []
    fix_items: list[str] = []
    other_items: list[str] = []

    for line in log_raw.splitlines():
        if "\x1f" not in line:
            continue
        sha, subj = line.split("\x1f", 1)
        changed = sh(["git", "diff-tree", "--no-commit-id", "--name-only", "-r", sha], cwd=repo_dir).splitlines()
        touches_sec = any(p.startswith(SENSITIVE_PREFIXES) for p in changed)
        entry = f"- {subj} (`{sha[:7]}`)"
        low = subj.lower()
        if low.startswith("security") or (low.startswith("fix") and touches_sec):
            sec_items.append(entry)
        elif low.startswith("feat"):
            feat_items.append(entry)
        elif low.startswith("fix"):
            fix_items.append(entry)
        else:
            other_items.append(entry)

    out = [f"# kbdiag {tag}", ""]
    out.append(f"- Source commit: `{peeled_sha}`")
    out.append(f"- Verified docs (`kbdiag-docs` `main`): `{docs_sha}`")
    if prev_tag:
        out.append(f"- Changes since `{prev_tag}`")
    out.append("")

    out.append("## Security & Read-Only Fixes")
    out.extend(sec_items if sec_items else ["- None in this release."])
    out.append("")
    if feat_items:
        out.append("## Features")
        out.extend(feat_items)
        out.append("")
    if fix_items:
        out.append("## Bug Fixes")
        out.extend(fix_items)
        out.append("")
    if other_items:
        out.append("## Docs, Tests & Maintenance")
        out.extend(other_items)
        out.append("")

    out.append("## Verification Notice")
    out.append(
        "This release is initially created as a Draft until the signed `barn` V8R6/V9 arm64 verification report "
        "matching `SHA256SUMS.txt` is uploaded via `scripts/publish_release.py`."
    )
    return "\n".join(out) + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="cmd", required=True)

    vg = sub.add_parser("verify-gates")
    vg.add_argument("--tag", required=True)
    vg.add_argument("--repo", required=True)
    vg.add_argument("--docs-repo", default="Kevin-wenyu/kbdiag-docs")
    vg.add_argument("--kbdiag-dir", type=Path, default=Path("."))
    vg.add_argument("--docs-dir", type=Path, default=Path("../kbdiag-docs"))

    rn = sub.add_parser("release-notes")
    rn.add_argument("--tag", required=True)
    rn.add_argument("--peeled-sha", required=True)
    rn.add_argument("--docs-sha", required=True)
    rn.add_argument("--kbdiag-dir", type=Path, default=Path("."))
    rn.add_argument("--out", type=Path, required=True)

    args = parser.parse_args()

    if args.cmd == "release-notes":
        notes = build_release_notes(args.kbdiag_dir, args.tag, args.peeled_sha, args.docs_sha)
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

    docs_sha = sh(["git", "rev-parse", "HEAD"], cwd=args.docs_dir)

    errors = check_chronicle_entry(args.kbdiag_dir / "chronicle", args.tag, [peeled_sha, parent_sha])
    errors.extend(check_docs_manifest_parity(args.kbdiag_dir, args.docs_dir))
    if errors:
        for e in errors:
            print(e, file=sys.stderr)
        return 1

    verify_ci_success(args.repo, peeled_sha, "CI", "Vet, test, doc hygiene", token, event="push", branch="main")
    verify_ci_success(args.docs_repo, docs_sha, "Deploy to GitHub Pages", "Build Pages artifact", token, event="push", branch="main")

    # Write GitHub Actions outputs if running in Actions
    gh_out = os.environ.get("GITHUB_OUTPUT")
    if gh_out:
        with open(gh_out, "a", encoding="utf-8") as f:
            f.write(f"peeled_sha={peeled_sha}\n")
            f.write(f"docs_sha={docs_sha}\n")
    print(f"Release gates PASSED: tag={args.tag} sha={peeled_sha} docs_sha={docs_sha}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
