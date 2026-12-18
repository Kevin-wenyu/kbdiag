#!/usr/bin/env python3
"""One release owner must route all edits through this checkout until publication.
Freeze tag changes and UI/API edits first. The local lock cannot serialize other GitHub clients.
"""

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
        with tempfile.TemporaryDirectory() as td, open(__file__, "rb") as owner:
            if not args.dry_run:
                import fcntl
                try:
                    fcntl.flock(owner, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError:
                    raise RuntimeError("Another publisher owns this checkout") from None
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


DETAIL_HEADER = "| Target | Case ID | Command | Expected Exits | Actual Exit | Status |"
DETAIL_SEP = "|---|---|---|---|---|---|"
DETAIL_ROW_RE = re.compile(
    r"^\| `(?P<target>[^`|]+)` \| `(?P<case_id>[^`|]+)` \| `[^`|]+` \| `(?P<expected_exits>\[[0-9,\s]+\])` \| `(?P<actual_exit>-?\d+)` \| (?P<status>[^|]+) \|$"
)


def expected_matrix_exits(cases_list: list[dict]) -> dict[tuple[str, str], list[int]]:
    expected: dict[tuple[str, str], list[int]] = {}
    for c in cases_list:
        role = c.get("target_role")
        cid = c.get("id")
        exits = c.get("expected_exits")
        if not isinstance(cid, str) or not cid:
            raise ValueError("Malformed case entry in cases.json: missing id")
        if not isinstance(exits, list) or not exits or not all(isinstance(x, int) and not isinstance(x, bool) for x in exits):
            raise ValueError(f"Malformed expected_exits in cases.json for {cid!r}")
        if role == "host":
            pairs = [("host", cid)]
        elif role == "primary":
            pairs = [("v8-primary", cid), ("v9-primary", cid)]
        elif role == "standby":
            pairs = [("v8-standby", cid), ("v9-standby", cid)]
        else:
            raise ValueError(f"Unknown target_role in cases.json: {role!r}")
        for pair in pairs:
            if pair in expected:
                raise ValueError(f"Duplicate expected matrix pair in cases.json: {pair}")
            expected[pair] = list(exits)
    if not expected:
        raise ValueError("Tagged cases.json produced zero expected matrix pairs")
    return expected


def expected_matrix_pairs(cases_list: list[dict]) -> set[tuple[str, str]]:
    return set(expected_matrix_exits(cases_list))


def check_case_execution_detail(
    text: str,
    expected_exits_map: dict[tuple[str, str], list[int]],
    summary_passed: dict[str, int],
) -> None:
    detail_sections = re.split(r"(?m)^## Case Execution Detail\s*$", text)
    if len(detail_sections) != 2:
        raise ValueError("Expected exactly one '## Case Execution Detail' section")
    section_body = re.split(r"(?m)^## ", detail_sections[1], maxsplit=1)[0]
    raw_lines = [line.strip() for line in section_body.splitlines()]
    while raw_lines and not raw_lines[0]:
        raw_lines.pop(0)
    while raw_lines and not raw_lines[-1]:
        raw_lines.pop()
    if any(not line for line in raw_lines):
        raise ValueError("Interior blank line inside Case Execution Detail table")
    if len(raw_lines) < 3 or raw_lines[0] != DETAIL_HEADER or raw_lines[1] != DETAIL_SEP:
        raise ValueError("Missing, empty, or malformed Case Execution Detail table")

    row_lines = raw_lines[2:]
    seen: set[tuple[str, str]] = set()
    passed_by_target: Counter[str] = Counter()
    for line in row_lines:
        m = DETAIL_ROW_RE.match(line)
        if not m:
            raise ValueError(f"Malformed Case Execution Detail row: {line!r}")
        target = m.group("target")
        case_id = m.group("case_id")
        reported_exits = json.loads(m.group("expected_exits"))
        actual_exit = int(m.group("actual_exit"))
        status = m.group("status").strip()
        if status != "PASS":
            raise ValueError(f"Non-PASS status in Case Execution Detail for ({target}, {case_id}): {status!r}")
        pair = (target, case_id)
        if pair in seen:
            raise ValueError(f"Duplicate Case Execution Detail row: {pair}")
        expected_exits = expected_exits_map.get(pair)
        if expected_exits is not None:
            if reported_exits != expected_exits:
                raise ValueError(
                    f"Expected exits mismatch for {pair}: report has {reported_exits}, cases.json has {expected_exits}"
                )
            if actual_exit not in expected_exits:
                raise ValueError(
                    f"Actual exit {actual_exit} not in expected exits {expected_exits} for {pair}"
                )
        seen.add(pair)
        passed_by_target[target] += 1

    expected_pairs = set(expected_exits_map)
    missing = sorted(expected_pairs - seen)
    unexpected = sorted(seen - expected_pairs)
    if missing:
        raise ValueError(f"Missing Case Execution Detail rows ({len(missing)}): {missing[:3]}")
    if unexpected:
        raise ValueError(f"Unexpected Case Execution Detail rows ({len(unexpected)}): {unexpected[:3]}")
    if len(row_lines) != len(expected_pairs):
        raise ValueError(f"Case Execution Detail row count mismatch: got {len(row_lines)}, expected {len(expected_pairs)}")
    if dict(passed_by_target) != summary_passed:
        raise ValueError(
            f"Case Execution Detail per-target pass counts {dict(passed_by_target)} differ from Target Summary {summary_passed}"
        )


def check_matrix(text: str, sha: str) -> int:
    cases = subprocess.check_output(["git", "show", f"{sha}:e2e/matrix/cases.json"])
    cases_list = json.loads(cases)
    expected_exits_map = expected_matrix_exits(cases_list)
    counts = Counter(c["target_role"] for c in cases_list)
    per_version = counts["primary"] + counts["standby"]
    total = counts["host"] + 2 * per_version
    if total != len(expected_exits_map):
        raise ValueError(f"Expected pair count mismatch: {len(expected_exits_map)} vs {total}")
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
    targets = ("host", "v8-primary", "v8-standby", "v9-primary", "v9-standby")
    summary_passed = {name: counts[name.split("-")[-1]] for name in targets}
    expected = [f"| `{name}` | {summary_passed[name]} | 0 |" for name in targets]
    if sorted(rows) != sorted(expected):
        raise ValueError("Target Summary differs from tagged cases.json")
    check_case_execution_detail(text, expected_exits_map, summary_passed)
    return total


def asset_identity(meta: dict) -> list:
    # Download counts can change during verification. Replacing an asset changes its ID.
    return sorted((a["name"], a["id"]) for a in meta["assets"])


def publish(args, directory: Path) -> None:
    tag, repo = args.tag, args.repo
    if not re.fullmatch(r"v2\.[A-Za-z0-9._-]{1,61}", tag):
        raise ValueError("Invalid release tag")
    text = args.report.read_text(encoding="utf-8")
    sha = remote_commit(repo, tag)
    view = ["release", "view", tag, "--repo", repo, "--json", "isDraft,tagName,assets,body"]
    meta = json.loads(run_gh(view))
    if meta["isDraft"] is not True or meta["tagName"] != tag:
        raise ValueError("Expected matching Draft Release")
    amd, arm = (f"kbdiag_{tag}_linux_{arch}" for arch in ("amd64", "arm64"))
    required = [amd, arm, "SHA256SUMS.txt"]
    assets_before = asset_identity(meta)
    if [name for name, _ in assets_before] != sorted(required):
        raise ValueError(f"Expected exactly these Draft assets: {required}")
    assets = directory / "assets"
    assets.mkdir()
    run_gh(["release", "download", tag, "--repo", repo, "--dir", str(assets)])
    sums_text = (assets / "SHA256SUMS.txt").read_text(encoding="utf-8")
    sums = parse_sha256sums(sums_text)
    actual = {name: hashlib.sha256((assets / name).read_bytes()).hexdigest() for name in (amd, arm)}
    if sums != actual:
        raise ValueError("Draft binary SHA-256 mismatch")
    body = meta["body"].replace("\r\n", "\n").rstrip()
    marker = "<details><summary>Build & Verification Details</summary>"
    if body.count("<details>") != 1 or body.count("</details>") != 1 or marker not in body:
        raise ValueError("Expected exactly one Build & Verification Details block")
    details = re.fullmatch(
        rf"\n\n```text\ntag={re.escape(tag)}\nSource commit: peeled_sha={sha}\n"
        r"Go version: go_version=go version go[0-9][^\n]+\nSHA256SUMS\n"
        r"([^\n]+\n[^\n]+)\n```\n\n([^\n]+)\n\n</details>",
        body.split(marker)[1],
    )
    if not details or details[1].splitlines() != sums_text.splitlines():
        raise ValueError("Draft build details mismatch")
    errors = validate_report_for_release(text, sha, actual[arm])
    if errors:
        raise ValueError("; ".join(errors))
    total = check_matrix(text, sha)
    if tag == "v2.4.0" and total != 320:
        raise ValueError("v2.4.0 requires the full 320-execution matrix")
    pending = "Verification: pending"
    verified = f"Verified: {total}/{total} matrix PASS on KES V8R6 + V9R2 (Oracle compatibility matrix, database_mode=oracle, builds V008R006C009B0014 and V009R002C016, linux/arm64 SHA-256 {actual[arm]})"
    if details[2] not in (pending, verified) or body.count(pending) + body.count("Verified:") != 1:
        raise ValueError("Missing or conflicting verification status")
    if args.dry_run:
        print(f"DRY-RUN OK: {tag} ({sha[:7]}) validated against {args.report}")
        return

    def confirm_draft(expected_body: str) -> None:
        if remote_commit(repo, tag) != sha:
            raise ValueError("Remote tag changed before publication")
        refreshed = json.loads(run_gh(view))
        if (refreshed["body"].replace("\r\n", "\n").rstrip() != expected_body
                or refreshed["isDraft"] is not True or refreshed["tagName"] != tag
                or asset_identity(refreshed) != assets_before):
            raise ValueError("Draft, assets or tag changed before publication")

    updated = body.replace(pending, verified)
    if updated != body:
        notes = directory / "notes.md"
        notes.write_text(updated, encoding="utf-8")
        confirm_draft(body)
        run_gh(["release", "edit", tag, "--repo", repo, "--notes-file", str(notes)])
    confirm_draft(updated)
    # The tag name in the Draft does not pin its target during the read.
    if remote_commit(repo, tag) != sha:
        raise ValueError("Remote tag changed during final Draft read")
    run_gh(["release", "edit", tag, "--repo", repo, "--draft=false"])
    print(f"Published release {tag} with verified report {args.report.name}")


if __name__ == "__main__":
    raise SystemExit(main())
