import subprocess
import tempfile
import unittest
from pathlib import Path

import release_check


class ReleaseCheckTests(unittest.TestCase):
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
            head_sha = release_check.sh(["git", "rev-parse", "HEAD"], cwd=repo)
            git("tag", "v2.2.0")

            notes = release_check.build_release_notes(repo, "v2.2.0", head_sha)
            self.assertIn("## Security & Read-Only Fixes", notes)
            self.assertIn("fix(conn): strip PGOPTIONS at startup", notes)
            self.assertIn("## Features", notes)
            self.assertIn("feat(cli): add profile command", notes)

    def test_manifest_exists_check(self):
        with tempfile.TemporaryDirectory() as td:
            kb = Path(td)
            self.assertEqual(len(release_check.check_manifest_exists(kb)), 1)
            (kb / "cmd" / "kbdiag" / "testdata").mkdir(parents=True)
            (kb / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json").write_text('[{"path":"kbdiag"}]\n', encoding="utf-8")
            self.assertEqual(release_check.check_manifest_exists(kb), [])


if __name__ == "__main__":
    unittest.main()
