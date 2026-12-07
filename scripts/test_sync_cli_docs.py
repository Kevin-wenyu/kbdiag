import importlib.util
import json
import re
import tempfile
import unittest
from pathlib import Path


spec = importlib.util.spec_from_file_location("sync_cli_docs", Path(__file__).with_name("sync-cli-docs.py"))
sync_cli_docs = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sync_cli_docs)


class CommandModeTests(unittest.TestCase):
    def test_manifest_rejects_missing_unknown_and_duplicate_modes(self):
        entries = json.loads(sync_cli_docs.DEFAULT_MANIFEST.read_text(encoding="utf-8"))
        top = next(e for e in entries if e["path"] == "kbdiag status")
        with tempfile.TemporaryDirectory() as td:
            path = Path(td) / "manifest.json"
            for mode in (None, "unknown"):
                with self.subTest(mode=mode):
                    top["mode"] = mode
                    path.write_text(json.dumps(entries), encoding="utf-8")
                    with self.assertRaisesRegex(ValueError, "missing valid mode"):
                        sync_cli_docs.load_manifest(path)
            top["mode"] = "both"
            path.write_text(json.dumps(entries + [top]), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "duplicate visible top-level command"):
                sync_cli_docs.load_manifest(path)

    def test_readme_modes_come_from_manifest(self):
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        for zh, labels in [(False, ("Triage", "Inventory", "Both")), (True, ("排障", "盘点", "两者兼有"))]:
            with self.subTest(zh=zh):
                table = sync_cli_docs.render_readme_table(manifest, zh)
                rows = {line.split("`")[1]: line for line in table.splitlines() if line.startswith("| `")}
                self.assertEqual(len(rows), 18)
                self.assertTrue(rows["vacuum"].endswith(f"| {labels[0]} |"))
                self.assertTrue(rows["server"].endswith(f"| {labels[1]} |"))
                self.assertTrue(rows["freeze"].endswith(f"| {labels[2]} |"))
                for label, count in zip(labels, (10, 1, 7)):
                    self.assertEqual(sum(row.endswith(f"| {label} |") for row in rows.values()), count)

    def test_write_preserves_text_outside_generated_blocks(self):
        original = (sync_cli_docs.ROOT / "README.md").read_text(encoding="utf-8")
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        updated = original
        for lang, zh in [("EN", False), ("ZH", True)]:
            updated = sync_cli_docs.replace_marker_block(
                updated, f"CLI-COMMANDS-{lang}", sync_cli_docs.render_readme_table(manifest, zh), Path("README.md")
            )
        # Replacing a generated table must leave the guidance and safety sections intact.
        for marker in ("**Troubleshooting**", "**Inventory**", "**出问题了（排障）**", "**想摸底（盘点）**",
                       "## Security & Privacy", "## 安全与隐私", '<a id="english"></a>', '<a id="zh"></a>'):
            outside = re.sub(r"<!-- GENERATED:.*?:START -->.*?<!-- GENERATED:.*?:END -->", "", updated, flags=re.S)
            self.assertIn(marker, outside)
        for lang, guidance in (("EN", "**Inventory**"), ("ZH", "**想摸底（盘点）**")):
            self.assertLess(updated.index(guidance), updated.index(f"<!-- GENERATED:CLI-COMMANDS-{lang}:START -->"))
        self.assertEqual(updated, original)
