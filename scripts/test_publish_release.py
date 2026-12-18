import hashlib
import io
import json
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest.mock import patch

import publish_release
import release_check


SHA40 = "a" * 40
SHA64 = "b" * 64

def build_cases_and_report(cases_list: list[dict], *, sha: str = SHA40, arm64_sha: str = SHA64) -> tuple[bytes, str]:
    cases_bytes = json.dumps(cases_list).encode()
    cases_sha = hashlib.sha256(cases_bytes).hexdigest()
    host_cases = [c for c in cases_list if c["target_role"] == "host"]
    prim_cases = [c for c in cases_list if c["target_role"] == "primary"]
    stby_cases = [c for c in cases_list if c["target_role"] == "standby"]
    per_ver = len(prim_cases) + len(stby_cases)
    total = len(host_cases) + 2 * per_ver

    detail_rows = []
    for c in host_cases:
        exits = c.get("expected_exits", [0])
        detail_rows.append(f"| `host` | `{c['id']}` | `{c.get('command_path', 'kbdiag')} --help` | `{exits}` | `{exits[0]}` | PASS |")
    for label in ("v8", "v9"):
        for role_label, sub in ((f"{label}-primary", prim_cases), (f"{label}-standby", stby_cases)):
            for c in sub:
                exits = c.get("expected_exits", [0])
                detail_rows.append(
                    f"| `{role_label}` | `{c['id']}` | `{c.get('command_path', 'kbdiag check')}` | `{exits}` | `{exits[0]}` | PASS |"
                )

    report = "\n".join([
        "# kbdiag MECE Full Regression Report (80.0s)",
        "",
        "- Generated at (UTC): `2026-12-06T22:00:00Z`",
        f"- Git revision: `{sha}`",
        f"- Remote binary (`linux/arm64` SHA-256): `{arm64_sha}`",
        f"- Cases fingerprint (`cases.json` SHA-256): `{cases_sha}`",
        f"- Total executions: **{total}** (host={len(host_cases)}, v8={per_ver}, v9={per_ver})",
        f"- Passed: **{total}**",
        "- Failed: **0**",
        "- Missing expected pairs: **0** | Duplicates: **0** | Unexpected: **0**",
        "",
        "## Target Summary",
        "",
        "| Target | Passed | Failed |",
        "|---|---|---|",
        f"| `host` | {len(host_cases)} | 0 |",
        f"| `v8-primary` | {len(prim_cases)} | 0 |",
        f"| `v8-standby` | {len(stby_cases)} | 0 |",
        f"| `v9-primary` | {len(prim_cases)} | 0 |",
        f"| `v9-standby` | {len(stby_cases)} | 0 |",
        "",
        "## Case Execution Detail",
        "",
        "| Target | Case ID | Command | Expected Exits | Actual Exit | Status |",
        "|---|---|---|---|---|---|",
        *detail_rows,
        "",
        "## NOT RUN",
        "",
        "- `linux/amd64` runtime execution",
        "",
    ])
    return cases_bytes, report


SAMPLE_CASES_LIST = [
    {"id": f"{role}-{i}", "target_role": role, "command_path": "kbdiag check", "expected_exits": [0]}
    for role, n in [("host", 22), ("primary", 86), ("standby", 16)]
    for i in range(n)
]
SAMPLE_CASES_BYTES, VALID_REPORT = build_cases_and_report(SAMPLE_CASES_LIST)


class PublishReleaseTests(unittest.TestCase):
    def test_incomplete_or_conflicting_counters_rejected(self):
        for field in ("Failed", "Missing expected pairs", "Duplicates", "Unexpected"):
            token = field + ": **0**"
            for replacement in ("", field + ": **1**", field + ": **-1**"):
                with self.subTest(field=field, replacement=replacement):
                    report = VALID_REPORT.replace(token, replacement)
                    self.assertTrue(publish_release.validate_report_for_release(report, SHA40, SHA64))
        for line in ("- Failed: **1**", "- Missing expected pairs: **1** | Duplicates: **0** | Unexpected: **0**"):
            self.assertTrue(publish_release.validate_report_for_release(VALID_REPORT + line, SHA40, SHA64))

    def test_valid_report_passes(self):
        self.assertEqual(publish_release.validate_report_for_release(VALID_REPORT, SHA40, SHA64), [])

    def test_dirty_or_mismatched_sha_rejected(self):
        dirty = VALID_REPORT.replace(SHA40, SHA40 + " (dirty)")
        errs = publish_release.validate_report_for_release(dirty, SHA40, SHA64)
        self.assertTrue(any("dirty" in e for e in errs))

        bad_bin = VALID_REPORT.replace(SHA64, "f" * 64)
        errs = publish_release.validate_report_for_release(bad_bin, SHA40, SHA64)
        self.assertTrue(any("SHA-256" in e for e in errs))

    def test_missing_target_or_not_run_rejected(self):
        no_standby = VALID_REPORT.replace("| `v9-standby` | 16 | 0 |", "| `v9-standby` | 0 | 0 |")
        errs = publish_release.validate_report_for_release(no_standby, SHA40, SHA64)
        self.assertTrue(any("v9-standby" in e for e in errs))

        no_not_run = VALID_REPORT.replace("## NOT RUN", "## OTHER")
        errs = publish_release.validate_report_for_release(no_not_run, SHA40, SHA64)
        self.assertTrue(any("NOT RUN" in e for e in errs))


class DraftBindingTests(unittest.TestCase):
    tag = "v2.3.0"

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.report = root / "report.md"
        self.prepare_draft()

    def prepare_draft(self):
        self.amd = f"kbdiag_{self.tag}_linux_amd64"
        self.arm = f"kbdiag_{self.tag}_linux_arm64"
        self.assets = {self.amd: b"amd64", self.arm: b"arm64"}
        sums = "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in self.assets.items())
        self.assets["SHA256SUMS.txt"] = sums.encode()
        self.body = (
            "## Highlights\n\nDBA notes\n\n<details><summary>Build & Verification Details</summary>\n\n"
            f"```text\ntag={self.tag}\nSource commit: peeled_sha={SHA40}\n"
            f"Go version: go_version=go version go1.26 linux/amd64\nSHA256SUMS\n{sums}```\n\n"
            "Verification: pending\n\n</details>\n"
        )
        self.cases = SAMPLE_CASES_BYTES
        self.text = VALID_REPORT.replace(SHA64, hashlib.sha256(b"arm64").hexdigest())
        self.report.write_text(self.text)
        self.remote = SHA40
        self.actions = []
        self.annotated = True
        self.draft = True
        self.change = ""
        self.downloaded = False

    def gh(self, args):
        if args[0] == "api":
            if args[1].endswith("/git/ref/tags/" + self.tag):
                if not self.annotated:
                    return json.dumps({"object": {"type": "commit", "sha": self.remote}})
                return json.dumps({"object": {"type": "tag", "sha": "e" * 40}})
            self.assertTrue(args[1].endswith("/git/tags/" + "e" * 40))
            return json.dumps({"object": {"type": "commit", "sha": self.remote}})
        if args[1] == "view":
            changed = bool(self.actions)
            if changed and self.change == "tag":
                self.remote = "f" * 40
            body = self.body if not changed or self.change != "notes" else "stale"
            if self.downloaded and self.change == "concurrent":
                body += "New release information"
            assets = [{"name": n, "id": n + ("new" if changed and self.change == "asset" else ""),
                       "downloadCount": int(changed)} for n in self.assets]
            return json.dumps({"body": body, "isDraft": self.draft, "tagName": self.tag, "assets": assets})
        if args[1] == "download":
            self.downloaded = True
            self.assertFalse((Path(args[args.index("--dir") + 1]) / self.report.name).exists())
            for name, data in self.assets.items():
                (Path(args[args.index("--dir") + 1]) / name).write_bytes(data)
            return ""
        if "--notes-file" in args:
            self.body = Path(args[args.index("--notes-file") + 1]).read_text()
            self.assertNotIn("--draft=false", args)
            self.actions.append("notes")
            return ""
        self.assertIn("--draft=false", args)
        self.actions.append(args[1])
        return ""

    def publish(self, dry_run=False):
        argv = ["publish_release.py", "--tag", self.tag, "--report", str(self.report)]
        if dry_run:
            argv.append("--dry-run")
        with patch.object(sys, "argv", argv), patch.object(publish_release, "run_gh", self.gh), \
                patch.object(subprocess, "check_output", return_value=self.cases), \
                redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            return publish_release.main()

    def test_single_release_owner(self):
        import fcntl
        with open(publish_release.__file__, "rb") as owner:
            fcntl.flock(owner, fcntl.LOCK_EX | fcntl.LOCK_NB)
            self.assertNotEqual(self.publish(), 0)
            self.assertFalse(self.downloaded)
            self.assertEqual(self.actions, [])
        self.assertEqual(self.publish(), 0)

    def test_contradictory_metadata(self):
        for text in (self.text + "## Target Summary\n", self.text + f"- Git revision: `{'f'*40}`\n",
                     self.text + f"- Remote binary (`linux/arm64` SHA-256): `{SHA64}`\n",
                     self.text.replace("host=22", "host=99"), self.text + "## Failures\n"):
            with self.subTest(text=text[-80:]):
                self.report.write_text(text)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_draft_and_dry_run(self):
        self.assertEqual(self.publish(True), 0)
        self.assertEqual(self.actions, [])
        self.annotated = False
        self.assertEqual(self.publish(), 0)
        self.assertEqual(self.actions, ["notes", "edit"])
        self.assertIn("DBA notes", self.body)
        self.assertNotIn("Verification: pending", self.body)
        self.assertIn(f"Verified: 226/226 matrix PASS on KES V8R6 + V9R2 (Oracle compatibility matrix, database_mode=oracle, builds V008R006C009B0014 and V009R002C016, linux/arm64 SHA-256 {hashlib.sha256(b'arm64').hexdigest()})", self.body)

    def test_tag_moves_during_final_draft_read(self):
        self.change = "tag"
        self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, ["notes"])

    def test_concurrent_notes_change_before_edit(self):
        self.change = "concurrent"
        self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_recheck_before_publication(self):
        original = self.body
        for change in ("asset", "notes"):
            self.actions.clear()
            self.change = change
            self.body = original
            self.assertNotEqual(self.publish(), 0)
            self.assertEqual(self.actions, ["notes"])

    def test_published_or_extra_assets_rejected(self):
        self.draft = False
        self.assertNotEqual(self.publish(), 0)
        self.draft = True
        self.assets["unknown"] = b"extra"
        self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_missing_or_tampered_assets(self):
        for name in list(self.assets):
            original = self.assets.pop(name)
            with self.subTest(missing=name):
                self.assertNotEqual(self.publish(), 0)
            self.assets[name] = original + b"x"
            with self.subTest(tampered=name):
                self.assertNotEqual(self.publish(), 0)
            self.assets[name] = original
        self.assets["SHA256SUMS.txt"] *= 2
        self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_wrong_remote_tag_or_provenance(self):
        self.remote = "f" * 40
        self.assertNotEqual(self.publish(), 0)
        self.remote = SHA40
        original = self.body
        for token in (self.tag, SHA40, "go_version=", "Verification: pending", "</details>", hashlib.sha256(b"arm64").hexdigest()):
            self.body = original.replace(token, "wrong")
            self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_duplicate_or_missing_details(self):
        for body in (self.body * 2, "", "Verification: pending\n" + self.body):
            self.body = body
            self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_missing_integrity_fields(self):
        for key in ("Git revision", "Remote binary", "Cases fingerprint", "Total executions",
                    "Passed", "Failed", "Missing expected pairs", "Generated at (UTC)"):
            with self.subTest(key=key):
                self.report.write_text("\n".join(line for line in self.text.splitlines()
                                                 if not line.startswith("- " + key)))
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_inconsistent_report(self):
        for value in (SHA40, hashlib.sha256(b"arm64").hexdigest(), hashlib.sha256(self.cases).hexdigest(),
                      "Passed: **226**", "Total executions: **226**", "Unexpected: **0**", "22 | 0"):
            with self.subTest(value=value):
                self.report.write_text(self.text.replace(value, "0" * len(value)))
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_detail_row_tampered_to_fail_rejected(self):
        for bad_status in ("FAIL", "SKIP", "WARN", ""):
            with self.subTest(bad_status=bad_status):
                tampered = self.text.replace("| PASS |", f"| {bad_status} |", 1)
                self.report.write_text(tampered)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_empty_or_missing_detail_table_rejected(self):
        before, rest = self.text.split("## Case Execution Detail\n", 1)
        _, after = rest.split("## NOT RUN\n", 1)
        empty_table = (
            before
            + "## Case Execution Detail\n\n"
            + "| Target | Case ID | Command | Expected Exits | Actual Exit | Status |\n"
            + "|---|---|---|---|---|---|\n\n"
            + "## NOT RUN\n"
            + after
        )
        missing_section = before + "## NOT RUN\n" + after
        for variant in (empty_table, missing_section, self.text + "\n## Case Execution Detail\n"):
            with self.subTest(variant=len(variant)):
                self.report.write_text(variant)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_duplicate_missing_or_unknown_detail_rows_rejected(self):
        lines = self.text.splitlines()
        first_row_idx = next(i for i, ln in enumerate(lines) if ln.startswith("| `host` | `host-0` |"))
        first_row = lines[first_row_idx]

        # 1. Missing 1 row
        missing_row = "\n".join(lines[:first_row_idx] + lines[first_row_idx + 1:]) + "\n"
        # 2. Duplicate 1 row (extra line)
        dup_extra = "\n".join(lines[:first_row_idx + 1] + [first_row] + lines[first_row_idx + 1:]) + "\n"
        # 3. Duplicate replacing another row (same total count)
        dup_same_count = "\n".join(lines[:first_row_idx + 1] + [first_row] + lines[first_row_idx + 2:]) + "\n"
        # 4. Unknown case_id replacing a valid row
        unknown_case = self.text.replace("`host-0`", "`unknown-case-999`", 1)
        # 5. Unknown target replacing a valid row
        unknown_target = self.text.replace("| `host` | `host-0` |", "| `v7-primary` | `host-0` |", 1)

        for name, variant in (
            ("missing_row", missing_row),
            ("dup_extra", dup_extra),
            ("dup_same_count", dup_same_count),
            ("unknown_case", unknown_case),
            ("unknown_target", unknown_target),
        ):
            with self.subTest(case=name):
                self.report.write_text(variant)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_exit_code_mismatch_with_pass_status_rejected(self):
        # Status remains PASS and summary is untouched, but actual_exit or expected_exits contradicts cases.json
        bad_actual = self.text.replace("| `[0]` | `0` | PASS |", "| `[0]` | `2` | PASS |", 1)
        bad_expected = self.text.replace("| `[0]` | `0` | PASS |", "| `[64]` | `64` | PASS |", 1)
        for name, variant in (("bad_actual_exit", bad_actual), ("bad_expected_exits", bad_expected)):
            with self.subTest(case=name):
                self.report.write_text(variant)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_interior_blank_line_or_extra_pipe_column_rejected(self):
        lines = self.text.splitlines()
        sep_idx = lines.index("|---|---|---|---|---|---|")
        interior_blank = "\n".join(lines[:sep_idx + 1] + [""] + lines[sep_idx + 1:]) + "\n"
        extra_pipe = self.text.replace("| `kbdiag check --help` |", "| `kbdiag check` | `extra` |", 1)
        for name, variant in (("interior_blank", interior_blank), ("extra_pipe", extra_pipe)):
            with self.subTest(case=name):
                self.report.write_text(variant)
                self.assertNotEqual(self.publish(), 0)
        self.assertEqual(self.actions, [])

    def test_full_320_real_cases_report_passes(self):
        real_cases_path = Path(__file__).resolve().parents[1] / "e2e" / "matrix" / "cases.json"
        real_cases_bytes = real_cases_path.read_bytes()
        real_cases_list = json.loads(real_cases_bytes)
        arm_sha = hashlib.sha256(b"arm64").hexdigest()
        _, full_report = build_cases_and_report(real_cases_list, sha=SHA40, arm64_sha=arm_sha)
        # Ensure real cases.json SHA-256 matches the raw file bytes
        full_report = full_report.replace(
            hashlib.sha256(json.dumps(real_cases_list).encode()).hexdigest(),
            hashlib.sha256(real_cases_bytes).hexdigest(),
        )
        self.assertEqual(len(publish_release.expected_matrix_pairs(real_cases_list)), 320)
        self.assertEqual(publish_release.validate_report_for_release(full_report, SHA40, arm_sha), [])
        with patch.object(subprocess, "check_output", return_value=real_cases_bytes):
            publish_release.check_matrix(full_report, SHA40)
        self.tag = "v2.4.0"
        self.prepare_draft()
        self.assertNotEqual(self.publish(True), 0)  # An internally consistent 226-row matrix is too small.
        self.body = release_check.build_release_notes(Path("."), self.tag, SHA40,
                                                       "go version go1.27.1 linux/amd64",
                                                       self.assets["SHA256SUMS.txt"].decode(), prev_tag="v2.3.0")
        self.assertIn("object partition", self.body)
        self.assertIn("## Bug Fixes", self.body)
        self.assertNotIn("fix(release)", self.body)
        self.cases = real_cases_bytes
        self.report.write_text(full_report)
        self.assertEqual(self.publish(), 0)
        self.assertIn("Verified: 320/320 matrix PASS", self.body)


if __name__ == "__main__":
    unittest.main()
