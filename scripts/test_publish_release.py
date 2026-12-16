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


SHA40 = "a" * 40
SHA64 = "b" * 64

VALID_REPORT = f"""# kbdiag MECE Full Regression Report (80.0s)

- Generated at (UTC): `2026-12-06T22:00:00Z`
- Git revision: `{SHA40}`
- Remote binary (`linux/arm64` SHA-256): `{SHA64}`
- Cases fingerprint (`cases.json` SHA-256): `{'c'*64}`
- Total executions: **226** (host=22, v8=102, v9=102)
- Passed: **226**
- Failed: **0**
- Missing expected pairs: **0** | Duplicates: **0** | Unexpected: **0**

## Target Summary

| Target | Passed | Failed |
|---|---|---|
| `host` | 22 | 0 |
| `v8-primary` | 86 | 0 |
| `v8-standby` | 16 | 0 |
| `v9-primary` | 86 | 0 |
| `v9-standby` | 16 | 0 |

## NOT RUN

- `linux/amd64` runtime execution
"""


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
    tag = "v2.4.0"

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.report = root / "report.md"
        self.amd = f"kbdiag_{self.tag}_linux_amd64"
        self.arm = f"kbdiag_{self.tag}_linux_arm64"
        self.prov = f"provenance_{self.tag}.txt"
        self.assets = {self.amd: b"amd64", self.arm: b"arm64"}
        sums = "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in self.assets.items())
        self.assets["SHA256SUMS.txt"] = sums.encode()
        self.assets[self.prov] = f"tag={self.tag}\npeeled_sha={SHA40}\ngo_version=go version go1.26 linux/amd64\n{sums}".encode()
        self.cases = json.dumps([{"target_role": role} for role, n in
                                 [("host", 22), ("primary", 86), ("standby", 16)] for _ in range(n)]).encode()
        self.text = VALID_REPORT.replace(SHA64, hashlib.sha256(b"arm64").hexdigest()).replace(
            "c" * 64, hashlib.sha256(self.cases).hexdigest())
        self.report.write_text(self.text)
        self.remote = SHA40
        self.actions = []
        self.annotated = True
        self.draft = True

    def gh(self, args):
        if args[0] == "api":
            if args[1].endswith("/git/ref/tags/" + self.tag):
                if not self.annotated:
                    return json.dumps({"object": {"type": "commit", "sha": self.remote}})
                return json.dumps({"object": {"type": "tag", "sha": "e" * 40}})
            self.assertTrue(args[1].endswith("/git/tags/" + "e" * 40))
            return json.dumps({"object": {"type": "commit", "sha": self.remote}})
        if args[1] == "view":
            return json.dumps({"isDraft": self.draft, "tagName": self.tag, "assets": [{"name": n} for n in self.assets]})
        if args[1] == "download":
            self.assertFalse((Path(args[args.index("--dir") + 1]) / self.report.name).exists())
            for name, data in self.assets.items():
                (Path(args[args.index("--dir") + 1]) / name).write_bytes(data)
            return ""
        if args[1] == "upload":
            self.assertEqual(Path(args[3]).read_bytes(), self.report.read_bytes())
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
        self.assertEqual(self.actions, ["upload", "edit"])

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
        original = self.assets[self.prov]
        for token in (self.tag, SHA40, "go_version=", hashlib.sha256(b"arm64").hexdigest()):
            self.assets[self.prov] = original.replace(token.encode(), b"wrong")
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


if __name__ == "__main__":
    unittest.main()
