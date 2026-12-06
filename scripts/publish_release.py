#!/usr/bin/env python3
"""Fail-closed publisher: verifies barn verification report against Draft Release before publishing."""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path


def run_gh(args: list[str]) -> str:
    p = subprocess.run(["gh", *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if p.returncode != 0:
        raise RuntimeError(f"gh {' '.join(args)} failed ({p.returncode}): {p.stderr.strip()}")
    return p.stdout


def parse_sha256sums(sums_text: str) -> dict[str, str]:
    out: dict[str, str] = {}
    for line in sums_text.splitlines():
        parts = line.strip().split()
        if len(parts) == 2 and re.fullmatch(r"[0-9a-f]{64}", parts[0]):
            out[parts[1]] = parts[0]
    return out


def validate_report_for_release(
    report_text: str,
    expected_sha: str,
    expected_arm64_sha256: str,
) -> list[str]:
    errors: list[str] = []

    m_git = re.search(r"(?m)^- Git revision:\s*`([^`]+)`\s*$", report_text)
    if not m_git:
        errors.append("Report missing '- Git revision: `...`'")
    else:
        rev = m_git.group(1).strip()
        if "(dirty)" in rev:
            errors.append(f"Report git revision is dirty: {rev}")
        if rev != expected_sha:
            errors.append(f"Report git SHA {rev!r} != release peeled SHA {expected_sha!r}")

    m_bin = re.search(r"(?m)^- Remote binary \(`linux/arm64` SHA-256\):\s*`([0-9a-f]{64})`\s*$", report_text)
    if not m_bin:
        errors.append("Report missing full 64-char linux/arm64 SHA-256")
    elif m_bin.group(1) != expected_arm64_sha256:
        errors.append(
            f"Report arm64 SHA-256 {m_bin.group(1)!r} != Draft Release SHA256SUMS {expected_arm64_sha256!r}"
        )

    if "- Failed: **0**" not in report_text:
        errors.append("Report does not show '- Failed: **0**'")
    if "Missing expected pairs: **0**" not in report_text or "Duplicates: **0**" not in report_text:
        errors.append("Report completeness counters must be 0 missing and 0 duplicates")
    if "## Runner Error" in report_text:
        errors.append("Report contains Runner Error section")

    for target in ("`host`", "`v8-primary`", "`v8-standby`", "`v9-primary`", "`v9-standby`"):
        if not re.search(rf"(?m)^\| {re.escape(target)} \| [1-9]\d* \| 0 \|", report_text):
            errors.append(f"Report missing clean passing Target Summary row for {target}")

    if "## NOT RUN" not in report_text:
        errors.append("Report missing mandatory '## NOT RUN' section")

    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--repo", default="Kevin-wenyu/kbdiag")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    if not args.report.is_file():
        print(f"Report not found: {args.report}", file=sys.stderr)
        return 1

    meta = json.loads(
        run_gh(["release", "view", args.tag, "--repo", args.repo, "--json", "isDraft,tagName,targetCommitish,assets"])
    )
    if not meta.get("isDraft"):
        print(f"Release {args.tag} is not a Draft Release; refusing to mutate published release.", file=sys.stderr)
        return 1

    peeled_sha = subprocess.check_output(
        ["git", "rev-parse", f"{args.tag}^{{commit}}"], text=True
    ).strip()

    with tempfile.TemporaryDirectory() as td:
        run_gh(["release", "download", args.tag, "--repo", args.repo, "--pattern", "SHA256SUMS.txt", "--dir", td])
        sums = parse_sha256sums((Path(td) / "SHA256SUMS.txt").read_text(encoding="utf-8"))

    arm64_name = f"kbdiag_{args.tag}_linux_arm64"
    if arm64_name not in sums:
        print(f"SHA256SUMS.txt missing {arm64_name}", file=sys.stderr)
        return 1

    asset_names = {a["name"] for a in meta.get("assets") or []}
    if args.report.name in asset_names:
        print(f"Report asset {args.report.name} already exists on {args.tag}; refusing --clobber", file=sys.stderr)
        return 1

    errors = validate_report_for_release(args.report.read_text(encoding="utf-8"), peeled_sha, sums[arm64_name])
    if errors:
        for e in errors:
            print(f"FAIL: {e}", file=sys.stderr)
        return 1

    if args.dry_run:
        print(f"DRY-RUN OK: {args.tag} ({peeled_sha[:7]}) validated against {args.report}")
        return 0

    run_gh(["release", "upload", args.tag, str(args.report), "--repo", args.repo])
    run_gh(["release", "edit", args.tag, "--repo", args.repo, "--draft=false"])
    print(f"Published release {args.tag} with verified report {args.report.name}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
