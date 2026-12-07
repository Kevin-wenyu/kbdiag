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

            notes = release_check.build_release_notes(repo, "v2.2.0", head_sha, "docs1234567890")
            self.assertIn("## Security & Read-Only Fixes", notes)
            self.assertIn("fix(conn): strip PGOPTIONS at startup", notes)
            self.assertIn("## Features", notes)
            self.assertIn("feat(cli): add profile command", notes)

    def test_docs_manifest_parity_match_mismatch_and_missing(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            kb = root / "kbdiag"
            docs = root / "kbdiag-docs"
            (kb / "cmd" / "kbdiag" / "testdata").mkdir(parents=True)
            docs.mkdir(parents=True)
            kb_manifest = kb / "cmd" / "kbdiag" / "testdata" / "cli-manifest.json"
            docs_manifest = docs / "cli-manifest.json"

            kb_manifest.write_text('[{"path":"kbdiag"}]\n', encoding="utf-8")
            self.assertEqual(len(release_check.check_docs_manifest_parity(kb, docs)), 1)

            docs_manifest.write_text('[{"path":"kbdiag"}]\n', encoding="utf-8")
            self.assertEqual(release_check.check_docs_manifest_parity(kb, docs), [])

            docs_manifest.write_text('[{"path":"kbdiag-old"}]\n', encoding="utf-8")
            errs = release_check.check_docs_manifest_parity(kb, docs)
            self.assertEqual(len(errs), 1)
            self.assertIn("mismatch", errs[0])


if __name__ == "__main__":
    unittest.main()
