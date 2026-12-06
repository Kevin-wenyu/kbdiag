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
        repo_root = Path(__file__).resolve().parents[1]
        head_sha = release_check.sh(["git", "rev-parse", "HEAD"], cwd=repo_root)
        notes = release_check.build_release_notes(repo_root, "v2.2.0", head_sha, "docs1234567890", prev_tag="v2.1.1")
        self.assertIn("## Security & Read-Only Fixes", notes)
        self.assertIn("PGOPTIONS", notes)


if __name__ == "__main__":
    unittest.main()
