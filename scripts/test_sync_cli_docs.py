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
    def test_visible_matrix_commands_are_not_hidden_aliases(self):
        root = Path(__file__).resolve().parents[1]
        for suffix in ("", ".zh"):
            doc = (root / f"site/content/docs/command-matrix{suffix}.md").read_text()
            self.assertNotIn("## Hidden Compatibility Aliases", doc)
            self.assertNotIn("## 隐藏兼容路由", doc)
        visible = {e["path"] for e in json.loads(sync_cli_docs.DEFAULT_MANIFEST.read_text()) if not e["hidden"]}
        for case in json.loads((root / "e2e/matrix/cases.json").read_text()):
            if case["command_path"] in visible:
                self.assertNotIn("hidden alias", case["purpose"])
                self.assertNotIn("隐藏兼容", case["purpose_zh"])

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
                self.assertEqual(len(rows), 12)
                self.assertIn(labels[0], rows["wal"])
                self.assertIn(labels[1], rows["server"])
                self.assertIn(labels[2], rows["maint"])
                for label, count in zip(labels, (4, 1, 7)):
                    self.assertEqual(sum(label in row.split("|")[2] for row in rows.values()), count)

    def test_write_preserves_text_outside_generated_blocks(self):
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        cases = [
            (sync_cli_docs.DEFAULT_README, "CLI-COMMANDS-EN", False, ("## Install", "## First check", "## Scope and safety")),
            (sync_cli_docs.DEFAULT_README_ZH, "CLI-COMMANDS-ZH", True, ("## 安装", "## 第一次检查", "## 范围与安全")),
        ]
        for path, marker, zh, headings in cases:
            with self.subTest(path=path.name):
                original = path.read_text(encoding="utf-8")
                updated = sync_cli_docs.replace_marker_block(
                    original, marker, sync_cli_docs.render_readme_table(manifest, zh), path
                )
                outside = re.sub(r"<!-- GENERATED:.*?:START -->.*?<!-- GENERATED:.*?:END -->", "", updated, flags=re.S)
                for h in headings:
                    self.assertIn(h, outside)
                self.assertEqual(updated, original)

    def test_home_yaml_preserves_six_distinct_group_icons(self):
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        for zh, rel in [(False, "site/data/home/en.yaml"), (True, "site/data/home/zh.yaml")]:
            with self.subTest(rel=rel):
                raw = (sync_cli_docs.ROOT / rel).read_text(encoding="utf-8")
                rendered = json.loads(sync_cli_docs.render_home_yaml(raw, manifest, zh))
                icons = [item["icon"] for item in rendered["cards"]["items"]]
                self.assertEqual(len(icons), 6)
                self.assertEqual(len(set(icons)), 6)
                self.assertNotIn("fa-solid fa-terminal", icons)
                for item in rendered["cards"]["items"]:
                    self.assertIn(" — ", item["desc"])
                    cmds, note = item["desc"].split(" — ", 1)
                    self.assertTrue(cmds.strip())
                    self.assertTrue(note.strip())

    def test_zh_generated_docs_have_no_english_mode_tags_or_passthrough(self):
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        groups_zh = sync_cli_docs.render_groups_overview(manifest, zh=True)
        cli_zh = sync_cli_docs.render_cli_reference(manifest, zh=True)
        cli_en = sync_cli_docs.render_cli_reference(manifest, zh=False)
        for text in (groups_zh, cli_zh):
            self.assertNotRegex(text, r"\[(?:both|triage|inventory)\]")
            self.assertIn("（排障）", text)
            self.assertIn("（盘点）", text)
            self.assertIn("（两者兼有）", text)
        for doc in (cli_en, cli_zh):
            self.assertIn("| `kbdiag session` | `--sql-len` | `auto` |", doc)
            self.assertIn("--sql-len=-1", doc)
            self.assertIn("--sql-len=0", doc)
            self.assertNotIn("| `kbdiag session` | `--sql-len` | `-1` |", doc)

    def test_missing_zh_translation_fails_fast_without_english_fallback(self):
        manifest = sync_cli_docs.load_manifest(sync_cli_docs.DEFAULT_MANIFEST)
        with self.assertRaisesRegex(ValueError, "missing ZH command summary"):
            sync_cli_docs.format_command_short({"path": "kbdiag bogus", "short": "English fallback"}, zh=True)
        with self.assertRaisesRegex(ValueError, "missing ZH global flag usage"):
            sync_cli_docs.format_global_flag_usage({"name": "bogus", "usage": "English fallback"}, zh=True)
        with self.assertRaisesRegex(ValueError, "missing ZH local flag usage"):
            sync_cli_docs.format_local_flag_usage("kbdiag status", {"name": "bogus", "usage": "English fallback"}, zh=True)
