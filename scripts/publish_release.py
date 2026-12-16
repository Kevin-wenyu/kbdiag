#!/usr/bin/env python3
"""Fail-closed publisher: verifies barn verification report against Draft Release before publishing."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import subprocess
import sys
import tempfile
from collections import Counter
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
        if len(parts) != 2 or not re.fullmatch(r"[0-9a-f]{64}", parts[0]) or parts[1] in out:
            raise ValueError("Malformed or duplicate SHA-256 entry")
        out[parts[1]] = parts[0]
    return out


def validate_report_for_release(
    report_text: str,
    expected_sha: str,
    expected_arm64_sha256: str,
) -> list[str]:
    errors: list[str] = []

    generated = [line for line in report_text.splitlines() if line.startswith("- Generated at")]
    if len(generated) != 1 or not re.fullmatch(r"- Generated at \(UTC\): `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z`", generated[0]):
        errors.append("Missing or malformed UTC report timestamp")
    if "(dirty)" in report_text:
        errors.append("Report git revision is dirty")
    for expected in (
        f"- Git revision: `{expected_sha}`",
        f"- Remote binary (`linux/arm64` SHA-256): `{expected_arm64_sha256}`",
        "- Failed: **0**",
        "- Missing expected pairs: **0** | Duplicates: **0** | Unexpected: **0**",
    ):
        prefix = expected.split(":", 1)[0] + ":"
        if [line for line in report_text.splitlines() if line.startswith(prefix)] != [expected]:
            errors.append(f"Expected exactly one report line {expected!r}")
    if "## Runner Error" in report_text or "## Failures" in report_text:
        errors.append("Report contains runner errors or failures")

    for target in ("`host`", "`v8-primary`", "`v8-standby`", "`v9-primary`", "`v9-standby`"):
        if not re.search(rf"(?m)^\| {re.escape(target)} \| [1-9]\d* \| 0 \|", report_text):
            errors.append(f"Report missing clean passing Target Summary row for {target}")

    if "## NOT RUN" not in report_text:
        errors.append("Report missing mandatory '## NOT RUN' section")

    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, epilog="The tagged commit must be available locally.")
    parser.add_argument("--tag", required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--repo", default="Kevin-wenyu/kbdiag")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    try:
        with tempfile.TemporaryDirectory() as td:
            publish(args, Path(td))
    except (OSError, ValueError, RuntimeError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        return 1
    return 0


def remote_commit(repo: str, tag: str) -> str:
    api = f"repos/{repo}/git"
    obj = json.loads(run_gh(["api", f"{api}/ref/tags/{tag}"]))["object"]
    while obj["type"] == "tag":
        obj = json.loads(run_gh(["api", f"{api}/tags/{obj['sha']}"]))["object"]
    if obj["type"] != "commit" or not re.fullmatch("[0-9a-f]{40}", obj["sha"]):
        raise ValueError("Remote tag does not resolve to a commit")
    return obj["sha"]


def check_matrix(text: str, sha: str) -> None:
    cases = subprocess.check_output(["git", "show", f"{sha}:e2e/matrix/cases.json"])
    counts = Counter(c["target_role"] for c in json.loads(cases))
    per_version = counts["primary"] + counts["standby"]
    total = counts["host"] + 2 * per_version
    lines = text.splitlines()
    for prefix, value in (
        ("- Cases fingerprint", f"- Cases fingerprint (`cases.json` SHA-256): `{hashlib.sha256(cases).hexdigest()}`"),
        ("- Passed:", f"- Passed: **{total}**"),
        ("- Total executions:", f"- Total executions: **{total}** (host={counts['host']}, v8={per_version}, v9={per_version})"),
    ):
        matches = [line for line in lines if line.startswith(prefix)]
        if matches != [value]:
            raise ValueError(f"Matrix mismatch: {prefix}")
    summary = text.split("## Target Summary\n")
    if len(summary) != 2:
        raise ValueError("Expected exactly one Target Summary")
    rows = [line for line in summary[1].split("\n## ", 1)[0].splitlines() if line.startswith("| `")]
    expected = [f"| `{name}` | {counts[name.split('-')[-1]]} | 0 |"
                for name in ("host", "v8-primary", "v8-standby", "v9-primary", "v9-standby")]
    if sorted(rows) != sorted(expected):
        raise ValueError("Target Summary differs from tagged cases.json")


def publish(args, directory: Path) -> None:
    tag, repo = args.tag, args.repo
    if not re.fullmatch(r"v2\.[A-Za-z0-9._-]{1,61}", tag):
        raise ValueError("Invalid release tag")
    # Verify and upload the same bytes even if the caller replaces the report.
    reports = directory / "reports"
    reports.mkdir()
    report = reports / args.report.name
    report.write_bytes(args.report.read_bytes())
    text = report.read_text(encoding="utf-8")
    sha = remote_commit(repo, tag)
    meta = json.loads(run_gh(["release", "view", tag, "--repo", repo, "--json", "isDraft,tagName,assets"]))
    if meta["isDraft"] is not True or meta["tagName"] != tag:
        raise ValueError("Expected matching Draft Release")
    amd, arm = (f"kbdiag_{tag}_linux_{arch}" for arch in ("amd64", "arm64"))
    provenance = f"provenance_{tag}.txt"
    required = [amd, arm, "SHA256SUMS.txt", provenance]
    if sorted(a["name"] for a in meta["assets"]) != sorted(required):
        raise ValueError(f"Expected exactly these Draft assets: {required}")
    if report.name in required:
        raise ValueError("Report name collides with a Draft asset")
    assets = directory / "assets"
    assets.mkdir()
    run_gh(["release", "download", tag, "--repo", repo, "--dir", str(assets)])
    sums = parse_sha256sums((assets / "SHA256SUMS.txt").read_text())
    actual = {name: hashlib.sha256((assets / name).read_bytes()).hexdigest() for name in (amd, arm)}
    if sums != actual:
        raise ValueError("Draft binary SHA-256 mismatch")
    lines = (assets / provenance).read_text().splitlines()
    if (len(lines) != 5 or lines[:2] != [f"tag={tag}", f"peeled_sha={sha}"]
            or not lines[2].startswith("go_version=go version go")
            or parse_sha256sums("\n".join(lines[3:])) != actual):
        raise ValueError("Draft provenance mismatch")
    errors = validate_report_for_release(text, sha, actual[arm])
    if errors:
        raise ValueError("; ".join(errors))
    check_matrix(text, sha)
    if args.dry_run:
        print(f"DRY-RUN OK: {tag} ({sha[:7]}) validated against {args.report}")
        return
    run_gh(["release", "upload", tag, str(report), "--repo", repo])
    run_gh(["release", "edit", tag, "--repo", repo, "--draft=false"])
    print(f"Published release {tag} with verified report {args.report.name}")


if __name__ == "__main__":
    raise SystemExit(main())
