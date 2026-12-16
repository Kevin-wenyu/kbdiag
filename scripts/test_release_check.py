import subprocess
import tempfile
import unittest
from pathlib import Path

import release_check


class ReleaseCheckTests(unittest.TestCase):
    def test_release_label_guard(self):
        workflow = (Path(__file__).resolve().parents[1] / ".github/workflows/release.yml").read_text()
        self.assertNotIn('TAG="${{', workflow)
        self.assertIn("TAG: ${{ github.event_name", workflow)
        guard = workflow.split("- name: Validate version label", 1)[1].split("run: |", 1)[1].split("\n      - ", 1)[0]
        for label in ("v2.4.0", "dry_run-1", "a" * 64, "", "a" * 65, "bad name", "a/b", "x$y", "a\nb", "版本"):
            with self.subTest(label=label):
                result = subprocess.run(["bash", "-ec", guard], env={"TAG": label}, capture_output=True)
                self.assertEqual(result.returncode, 0 if label in ("v2.4.0", "dry_run-1", "a" * 64) else 1)

    def test_chronicle_check_accepts_parent_or_peeled_sha(self):
        with tempfile.TemporaryDirectory() as td:
            cdir = Path(td)
            (cdir / "2026-12-06.md").write_text("# 2026-12-06\n\n- Release v2.2.1 ready from code commit abcdef1234567.\n")
            self.assertEqual(
                release_check.check_chronicle_entry(cdir, "v2.2.1", ["9999999888888", "abcdef1234567"]),
                [],
            )

    def test_chronicle_check_rejects_missing_tag_or_sha(self):
        with tempfile.TemporaryDirectory() as td:
            cdir = Path(td)
            (cdir / "2026-12-06.md").write_text("# 2026-12-06\n\n- Unrelated work abcdef1.\n")
            errs = release_check.check_chronicle_entry(cdir, "v2.2.1", ["1234567890"])
            self.assertEqual(len(errs), 1)
            self.assertIn("v2.2.1", errs[0])

    def test_release_notes_highlight_security_and_sensitive_fixes(self):
        with tempfile.TemporaryDirectory() as td:
            repo = Path(td)
            def git(*args):
                subprocess.run(["git", *args], cwd=repo, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)

            git("init")
            git("config", "user.name", "Test")
            git("config", "user.email", "test@example.com")
            (repo / "README.md").write_text("init\n")
            git("add", "README.md")
            git("commit", "-m", "chore: initial commit")
            git("tag", "v2.1.1")

            (repo / "internal/conn").mkdir(parents=True, exist_ok=True)
            (repo / "internal/conn/conn.go").write_text("package conn\n// strip PGOPTIONS\n")
            git("add", "internal/conn/conn.go")
            git("commit", "-m", "fix(conn): strip PGOPTIONS at startup")

            (repo / "cmd.go").write_text("package main\n")
            git("add", "cmd.go")
            git("commit", "-m", "feat(cli): add profile command")
            git("commit", "--allow-empty", "-m", "docs: internal notes")
            git("commit", "--allow-empty", "-m", "fix(release): internal publisher")
            head_sha = release_check.sh(["git", "rev-parse", "HEAD"], cwd=repo)
            git("tag", "v2.2.0")

            sums = "a" * 64 + "  kbdiag_v2.2.0_linux_amd64\n" + "b" * 64 + "  kbdiag_v2.2.0_linux_arm64\n"
            notes = release_check.build_release_notes(repo, "v2.2.0", head_sha, "go version go1.26 linux/amd64", sums)
            self.assertIn("## Highlights", notes)
            self.assertNotIn("internal notes", notes)
            self.assertNotIn("internal publisher", notes)
            self.assertIn("Full Changelog: https://github.com/Kevin-wenyu/kbdiag/compare/v2.1.1...v2.2.0", notes)
            self.assertIn(f"peeled_sha={head_sha}", notes)
            self.assertIn(sums, notes)
            self.assertIn("Verification: pending", notes)
            self.assertTrue(notes.rstrip().endswith("</details>"))
            self.assertNotIn("signed `barn`", notes)
            self.assertIn("## Security & Read-Only Fixes", notes)
            self.assertIn("strip PGOPTIONS at startup", notes)
            self.assertIn("## Features", notes)
            self.assertIn("add profile command", notes)

    def test_release_assets_and_notes_inputs(self):
        workflow = (Path(__file__).resolve().parents[1] / ".github/workflows/release.yml").read_text()
        self.assertNotIn("provenance_", workflow)
        self.assertIn("--go-version", workflow)
        self.assertIn("--sums", workflow)
        create = workflow.split("gh release create", 1)[1]
        self.assertEqual(create.count('${DIST_DIR}/kbdiag_'), 2)
        self.assertEqual(create.count("SHA256SUMS.txt"), 1)

    def test_manifest_exists_check(self):
        with tempfile.TemporaryDirectory() as td:
            kb = Path(td)
            self.assertEqual(len(release_check.check_manifest_exists(kb)), 1)
            (kb / "cmd" / "kbdiag" / "testdata").mkdir(parents=True)
            (kb / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json").write_text('[{"path":"kbdiag"}]\n', encoding="utf-8")
            self.assertEqual(release_check.check_manifest_exists(kb), [])


if __name__ == "__main__":
    unittest.main()
