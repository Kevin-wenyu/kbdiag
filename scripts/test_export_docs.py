import importlib.util
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("export_docs", ROOT / "e2e" / "matrix" / "export_docs.py")
export_docs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(export_docs)


class ExportDocsTests(unittest.TestCase):
    def setUp(self):
        self.cases = json.loads((ROOT / "e2e" / "matrix" / "cases.json").read_text(encoding="utf-8"))

    def test_en_and_zh_exports_cover_all_175_cases_including_ab_compat(self):
        self.assertEqual(len(self.cases), 175)
        ab_compat = [
            c["id"]
            for c in self.cases
            if c["id"].startswith("C-compat-") and c["domain"] in ("A", "B")
        ]
        self.assertEqual(len(ab_compat), 14)

        for zh in (False, True):
            with self.subTest(zh=zh):
                doc = export_docs.render_doc(self.cases, zh=zh)
                self.assertEqual(export_docs.verify_exported_case_ids(self.cases, doc), [])
                actual_ids = export_docs.TABLE_CASE_ID_RE.findall(doc)
                self.assertEqual(len(actual_ids), 175)
                for cid in ab_compat:
                    self.assertIn(cid, actual_ids)

    def test_verify_exported_case_ids_rejects_missing_duplicate_and_unexpected(self):
        doc = export_docs.render_doc(self.cases, zh=False)
        first_id = self.cases[0]["id"]

        # Missing case ID
        missing_doc = "\n".join(ln for ln in doc.splitlines() if f"| `{first_id}` |" not in ln)
        errs = export_docs.verify_exported_case_ids(self.cases, missing_doc)
        self.assertTrue(any("missing exported case IDs" in e and first_id in e for e in errs))

        # Duplicate case ID
        dup_row = next(ln for ln in doc.splitlines() if f"| `{first_id}` |" in ln)
        dup_doc = doc + "\n" + dup_row + "\n"
        errs = export_docs.verify_exported_case_ids(self.cases, dup_doc)
        self.assertTrue(any("duplicate exported case IDs" in e and first_id in e for e in errs))

        # Unexpected case ID
        extra_doc = doc + "\n| `FAKE-UNEXPECTED-ID` | `kbdiag status` | `primary` | `0` | fake | [status](x) |\n"
        errs = export_docs.verify_exported_case_ids(self.cases, extra_doc)
        self.assertTrue(any("unexpected exported case IDs" in e and "FAKE-UNEXPECTED-ID" in e for e in errs))


if __name__ == "__main__":
    unittest.main()
