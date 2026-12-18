import importlib.util
import contextlib
import io
import json
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch
spec = importlib.util.spec_from_file_location('check_site', Path(__file__).with_name('check-site.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)

class ValidationTests(unittest.TestCase):
    def check(self, html, files=None, required=None):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root/'index.html').write_text(html)
            for name, text in (files or {}).items():
                path=root/name; path.parent.mkdir(parents=True,exist_ok=True); path.write_text(text)
            return module.validate(root,'https://example.com/site/',{} if required is None else required)[0]

    def test_valid_anchor(self):
        self.assertEqual(self.check('<a href="#ok">link</a><h1 id="ok">Hi</h1>'), [])

    def test_missing_file(self):
        self.assertTrue(any('missing target' in e for e in self.check('<a href="absent/">link</a>')))

    def test_missing_anchor(self):
        self.assertTrue(any('missing anchor' in e for e in self.check('<a href="#absent">link</a>')))

    def test_outside_base(self):
        self.assertTrue(any('outside baseURL' in e for e in self.check('<a href="/docs/">link</a>')))

    def test_missing_translation(self):
        errors=self.check('hello',{'docs/index.html':'hello'}, {'docs/':()})
        self.assertIn('Missing required page: zh/docs/',errors)

    def test_evidence_marker(self):
        errors=self.check('hello',{'docs/index.html':'hello','zh/docs/index.html':'hello'}, {'docs/':('LSN',)})
        self.assertTrue(any('missing evidence marker' in e for e in errors))

    def test_missing_search_target(self):
        errors=self.check('<div data-td-index-src="search.json"></div>',{'search.json':'[{"ref":"https://example.com/site/absent/"}]'})
        self.assertTrue(any('Search index' in e for e in errors))

    def test_external_links_are_not_local_failures(self):
        self.assertEqual(self.check('<a href="https://elsewhere.example/absent/">external</a>'), [])

    def test_encoded_fragment(self):
        self.assertEqual(self.check('<a href="#%E4%B8%AD%E6%96%87">jump</a><h2 id="中文">title</h2>'), [])

    def test_root_without_html_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            errors, _, _ = module.validate(Path(directory), 'https://example.com/site/', {})
            self.assertIn('No HTML files: run Hugo first', errors)

    def test_placeholder_tag_in_html_rejected_while_table_allowed(self):
        self.assertEqual(self.check('<table><tr><td>ok</td></tr></table>'), [])
        errors = self.check('<p>run kbdiag session <pid></p>')
        self.assertTrue(any('<pid>' in e for e in errors))

    def test_built_css_contrast_guard_accepts_override_and_rejects_missing(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            css = root / 'scss' / 'main.min.deadbeef.css'
            css.parent.mkdir(parents=True, exist_ok=True)
            css.write_text(
                '.td-landing-codeplate{color:#e6edf3}'
                '.td-landing-codeplate[data-bs-theme=dark] .chroma,.td-landing-codeplate pre.chroma{color:#e6edf3}',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_built_css_contrast(root, [css]), [])

            bad_cases = [
                ('missing override', '[data-bs-theme=dark] .chroma{color:inherit}'),
                ('dark foreground', '.td-landing-codeplate[data-bs-theme=dark] .chroma{color:#16222e}'),
                ('token-only descendant', '.td-landing-codeplate[data-bs-theme=dark] .chroma .c{color:#a6b5c8}'),
                ('background-color only', '.td-landing-codeplate[data-bs-theme=dark] .chroma{background-color:#e6edf3}'),
            ]
            for label, content in bad_cases:
                with self.subTest(case=label):
                    css.write_text(content, encoding='utf-8')
                    errors = module.validate_built_css_contrast(root, [css])
                    self.assertTrue(any('td-landing-codeplate' in e for e in errors), f'{label} should fail: {errors}')

            missing_errors = module.validate_built_css_contrast(root, [])
            self.assertTrue(any('main*.css' in e for e in missing_errors))

    def test_project_scss_defines_codeplate_contrast_override(self):
        scss_path = Path(__file__).resolve().parent.parent / 'assets' / 'scss' / '_styles_project.scss'
        self.assertTrue(scss_path.is_file(), 'Missing OINK override site/assets/scss/_styles_project.scss')
        text = scss_path.read_text(encoding='utf-8')
        self.assertIn('.td-landing-codeplate', text)
        self.assertIn("[data-bs-theme='dark'] .chroma", text)
        self.assertIn('#e6edf3', text)


class SourceTests(unittest.TestCase):
    def fixture(self, root):
        for zh in (False, True):
            suffix = '.zh.md' if zh else '.md'
            for command in sorted(module.COMMANDS):
                path = root/'docs/reference'/(command+suffix)
                path.parent.mkdir(parents=True, exist_ok=True)
                aliases = [f'/docs/reference/{old}/' for old in module.LEGACY.get(command, ())]
                text = '---\ntitle: '+command+'\nlinkTitle: '+json.dumps(command)+'\naliases: '+json.dumps(aliases)+'\n---\n\nUsage example.\n'
                path.write_text(text)
            (root/'docs/reference'/('_index'+suffix)).write_text('---\ntitle: Reference\n---\n')

    def inspect(self, mutate=None):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.fixture(root)
            if mutate:
                mutate(root)
            return module.validate_sources(root)

    def test_explicit_locked_tree_is_twelve(self):
        self.assertEqual(len(module.COMMANDS), 12)
        self.assertIn('maint', module.COMMANDS)
        self.assertIn('ha', module.COMMANDS)
        self.assertIn('server', module.COMMANDS)
        self.assertEqual(self.inspect(), ([], 13, 13))

    def test_missing_translation_anywhere(self):
        def mutate(root):
            (root/'extra.md').write_text('Untranslated page')
        self.assertIn('Missing ZH translation: extra.md', self.inspect(mutate)[0])

    def test_chinese_only_page(self):
        self.assertIn('Missing EN translation: orphan.md', self.inspect(lambda root: (root/'orphan.zh.md').write_text('孤页'))[0])

    def test_extra_legacy_card_rejected_even_if_bilingual(self):
        def mutate(root):
            for suffix in ('.md', '.zh.md'):
                (root/'docs/reference'/('locks'+suffix)).write_text('Legacy duplicate')
        self.assertTrue(any('extra=' in e and 'locks' in e for e in self.inspect(mutate)[0]))

    def test_missing_canonical_pair(self):
        def mutate(root):
            for suffix in ('.md', '.zh.md'):
                (root/'docs/reference'/('server'+suffix)).unlink()
        self.assertTrue(any('missing=' in e and 'server' in e for e in self.inspect(mutate)[0]))

    def test_duplicate_card_in_subdirectory(self):
        def mutate(root):
            nested = root/'docs/reference/nested'
            nested.mkdir()
            (nested/'lock.md').write_text('Duplicate canonical basename')
            (nested/'lock.zh.md').write_text('重复页')
        self.assertTrue(any('nested/lock' in e for e in self.inspect(mutate)[0]))

    def test_missing_alias(self):
        def mutate(root):
            path = root/'docs/reference/object.zh.md'
            path.write_text(path.read_text().replace('/docs/reference/table/', '/wrong/'))
        self.assertTrue(any('missing legacy alias table' in e for e in self.inspect(mutate)[0]))

    def test_relref_to_removed_page_rejected_even_with_alias(self):
        def mutate(root):
            with (root/'docs/reference/lock.md').open('a') as f:
                f.write('\n[old]({{< relref "/docs/reference/locks" >}})')
        self.assertTrue(any('broken relref' in e for e in self.inspect(mutate)[0]))

    def test_relref_page_section_and_fragment(self):
        def mutate(root):
            with (root/'docs/reference/lock.md').open('a') as f:
                f.write('\n[x]({{< relref "/docs/reference/txn#scope" >}})')
                f.write('\n[x]({{< relref "/docs/reference" >}})')
                f.write('\n[x]({{< relref "session" >}})')
                f.write('\n[x]({{< relref "../reference/session" >}})')
        self.assertEqual(self.inspect(mutate)[0], [])

    def test_content_requires_no_historical_commit_marker(self):
        # The fixture has no evidence commit hash or fixed PID; source validation is structural.
        self.assertEqual(self.inspect()[0], [])

    def test_missing_or_wrong_link_title_rejected(self):
        def mutate(root):
            path = root/'docs/reference/status.zh.md'
            path.write_text(path.read_text().replace('linkTitle: "status"', 'linkTitle: "status：错误"'))
        self.assertTrue(any('linkTitle status' in e for e in self.inspect(mutate)[0]))

    def test_unescaped_placeholder_rejected_outside_backticks(self):
        def ok_mutate(root):
            with (root/'docs/reference/session.md').open('a') as f:
                f.write('\nUse `session <pid>` or `` `lock --table <table>` ``.\n```bash\nkbdiag session <pid>\n```\n')
        self.assertEqual(self.inspect(ok_mutate)[0], [])

        def bad_mutate(root):
            with (root/'docs/reference/session.md').open('a') as f:
                f.write('\nRun session <pid> or --table <table> directly.\n')
        errors = self.inspect(bad_mutate)[0]
        self.assertTrue(any('<pid>' in e for e in errors))
        self.assertTrue(any('<table>' in e for e in errors))

    def test_manifest_drift_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            mpath = Path(directory) / 'cli-manifest.json'
            mpath.write_text(json.dumps([{'path': 'kbdiag status', 'hidden': False}]))
            errors = module.validate_manifest(mpath)
            self.assertTrue(any('Manifest command drift' in e for e in errors))


class BuildTests(unittest.TestCase):
    def test_default_validation_requires_successful_clean_hugo_build(self):
        with patch.object(module, 'validate_sources', return_value=([], 30, 30)), \
             patch.object(module, 'validate_reconciliation', return_value=[]), \
             patch.object(module, 'validate_examples_and_format', return_value=[]), \
             patch.object(module, 'validate_coverage_gaps', return_value=[]), \
             patch.object(module.subprocess, 'run') as run, \
             patch.object(module, 'validate', return_value=([], 101, 5403)), \
             patch('sys.argv', ['check-site.py']), contextlib.redirect_stdout(io.StringIO()):
            run.return_value.returncode = 0
            self.assertFalse(module.main())
            command = run.call_args.args[0]
            self.assertIn('--minify', command)
            self.assertIn('--cleanDestinationDir', command)
            self.assertIn('--panicOnWarning', command)

    def test_build_failure_rejects_stale_public_output(self):
        with patch.object(module, 'validate_sources', return_value=([], 30, 30)), \
             patch.object(module, 'validate_reconciliation', return_value=[]), \
             patch.object(module, 'validate_examples_and_format', return_value=[]), \
             patch.object(module, 'validate_coverage_gaps', return_value=[]), \
             patch.object(module.subprocess, 'run') as run, \
             patch.object(module, 'validate') as validate, \
             patch('sys.argv', ['check-site.py']), contextlib.redirect_stdout(io.StringIO()):
            run.return_value.returncode = 1
            self.assertTrue(module.main())
            validate.assert_not_called()


class ReconciliationTests(unittest.TestCase):
    REPO_ROOT = Path(__file__).resolve().parent.parent
    MANIFEST_PATH = module.MANIFEST_PATH

    def copy_reconciled_files(self, dst):
        rels = [
            'data/home/en.yaml',
            'data/home/zh.yaml',
            'content/docs/_index.md',
            'content/docs/_index.zh.md',
            'content/docs/get-started/_index.md',
            'content/docs/get-started/_index.zh.md',
            'content/docs/cli-reference.md',
            'content/docs/cli-reference.zh.md',
            'content/docs/reference/_index.md',
            'content/docs/reference/_index.zh.md',
        ]
        for rel in rels:
            src = self.REPO_ROOT / rel
            target = dst / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(src.read_text())
        (dst / 'cli-manifest.json').write_text(self.MANIFEST_PATH.read_text())

    def test_repo_reconciles_cleanly(self):
        self.assertEqual(module.validate_reconciliation(self.REPO_ROOT, self.MANIFEST_PATH), [])

    def test_home_18_commands_drift_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            home = root / 'data/home/en.yaml'
            data = json.loads(home.read_text())
            data['hero']['lead'] = '18 canonical commands'
            data['cards']['items'] = data['cards']['items'][:5]
            home.write_text(json.dumps(data))
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('hero.lead' in e for e in errors))
            self.assertTrue(any('cards.items count' in e for e in errors))

    def test_home_card_desc_command_drift_rejected_with_summary_note(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            home = root / 'data/home/en.yaml'
            data = json.loads(home.read_text())
            data['cards']['items'][0]['desc'] = 'status — Instance first look'
            home.write_text(json.dumps(data))
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('card[0] commands' in e for e in errors))

    def test_home_code_plate_matches_golden_bytes(self):
        golden_bytes = module.GOLDEN_CHECK_PATH.read_bytes()
        self.assertTrue(golden_bytes.endswith(b'\n'))
        for rel in ('data/home/en.yaml', 'data/home/zh.yaml'):
            data = json.loads((self.REPO_ROOT / rel).read_text(encoding='utf-8'))
            code_bytes = data['code-plate']['code'].encode('utf-8')
            self.assertEqual(code_bytes, golden_bytes, f'{rel} code-plate.code drifted from golden bytes')

    def test_home_code_plate_missing_trailing_newline_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            for rel in ('data/home/en.yaml', 'data/home/zh.yaml'):
                home = root / rel
                data = json.loads(home.read_text(encoding='utf-8'))
                data['code-plate']['code'] = data['code-plate']['code'].rstrip('\n')
                home.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('data/home/en.yaml: code-plate.code byte mismatch' in e for e in errors))
            self.assertTrue(any('data/home/zh.yaml: code-plate.code byte mismatch' in e for e in errors))

    def test_home_card_desc_missing_or_empty_summary_rejected(self):
        cases = [
            ('status, check', 'missing " — " summary separator'),
            ('status, check — ', 'empty summary after " — "'),
            ('status, check —   ', 'empty summary after " — "'),
        ]
        for bad_desc, want_msg in cases:
            with self.subTest(desc=bad_desc):
                with tempfile.TemporaryDirectory() as directory:
                    root = Path(directory)
                    self.copy_reconciled_files(root)
                    home = root / 'data/home/en.yaml'
                    data = json.loads(home.read_text(encoding='utf-8'))
                    data['cards']['items'][0]['desc'] = bad_desc
                    home.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
                    errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
                    self.assertTrue(any(want_msg in e for e in errors), f'expected {want_msg!r} in {errors}')

    def test_home_card_desc_empty_command_entry_rejected(self):
        cases = [
            'status,, check — Instance first look',
            ', status, check — Instance first look',
            'status, check, — Instance first look',
        ]
        for bad_desc in cases:
            with self.subTest(desc=bad_desc):
                with tempfile.TemporaryDirectory() as directory:
                    root = Path(directory)
                    self.copy_reconciled_files(root)
                    home = root / 'data/home/en.yaml'
                    data = json.loads(home.read_text(encoding='utf-8'))
                    data['cards']['items'][0]['desc'] = bad_desc
                    home.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
                    errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
                    self.assertTrue(any('has empty command entry' in e for e in errors), f'expected empty command entry error in {errors}')

    def test_reference_five_groups_drift_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            ref = root / 'content/docs/reference/_index.md'
            ref.write_text(ref.read_text().replace('## Replication & Server {#group-5}', '## Other'))
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('group sections' in e for e in errors))

    def test_command_placed_in_wrong_group_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            ref = root / 'content/docs/reference/_index.md'
            lines = ref.read_text().splitlines()
            server_line = next(ln for ln in lines if ln.startswith('| [`server`]({{< relref "/docs/reference/server" >}})'))
            lines = [ln for ln in lines if ln != server_line]
            idx = next(i for i, ln in enumerate(lines) if ln.startswith('| [`status`]({{< relref "/docs/reference/status" >}})'))
            lines.insert(idx + 1, server_line)
            ref.write_text('\n'.join(lines) + '\n')
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('group-0 commands' in e for e in errors))
            self.assertTrue(any('group-5 commands' in e for e in errors))

    def test_cli_reference_missing_scoped_flag_row_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            cli_ref = root / 'content/docs/cli-reference.md'
            lines = [ln for ln in cli_ref.read_text().splitlines() if not ln.startswith('| `kbdiag object` | `--all-schemas` |')]
            cli_ref.write_text('\n'.join(lines) + '\n')
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('`kbdiag object` | `--all-schemas`' in e for e in errors))

    def test_cli_reference_mutated_flag_default_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            cli_ref = root / 'content/docs/cli-reference.md'
            cli_ref.write_text(cli_ref.read_text().replace('| `kbdiag check` | `--html` | — |', '| `kbdiag check` | `--html` | `leaked.html` |'))
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('`kbdiag check` | `--html` | —' in e for e in errors))

    def test_docs_index_regression_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            docs_idx = root / 'content/docs/_index.md'
            docs_idx.write_text(docs_idx.read_text().replace('relref "/docs/connection"', 'relref "/docs/features"'))
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('content/docs/_index.md' in e and '/docs/features' in e for e in errors))
            self.assertTrue(any('content/docs/_index.md' in e and '/docs/connection' in e for e in errors))

    def test_repo_examples_and_format_pass(self):
        self.assertEqual(module.validate_examples_and_format(self.REPO_ROOT, self.MANIFEST_PATH), [])

    def test_invalid_example_flag_and_legacy_verify_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'cli-manifest.json').write_text(self.MANIFEST_PATH.read_text())
            ref = root / 'content/docs/reference/ha.md'
            ref.parent.mkdir(parents=True, exist_ok=True)
            ref.write_text('```text\n[NEXT]\n  verify: kbdiag ha slots --bogus-flag\n```\nRun `kbdiag status --bogus`.\n')
            errors = module.validate_examples_and_format(root, root / 'cli-manifest.json')
            self.assertTrue(any('verify: kbdiag' in e for e in errors))
            self.assertTrue(any('--bogus' in e for e in errors))

    def test_legacy_bracket_sections_and_old_headers_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'cli-manifest.json').write_text(self.MANIFEST_PATH.read_text())
            ref = root / 'content/docs/reference/server.md'
            ref.parent.mkdir(parents=True, exist_ok=True)
            ref.write_text(
                'Check `[COVERAGE]` and `[NEXT]` while `[WARN]` is allowed.\n'
                '```text\ninst.summary  OK  (primary)\n[LICENSE]\n  [WARN] ok\n```\n'
            )
            errors = module.validate_examples_and_format(root, root / 'cli-manifest.json')
            self.assertTrue(any('legacy command name' in e for e in errors))
            self.assertTrue(any('legacy bracket section header' in e and '[LICENSE]' in e for e in errors))
            self.assertTrue(any('legacy bracket section reference' in e and '[COVERAGE]' in e for e in errors))
            self.assertFalse(any('[WARN]' in e for e in errors))

    def test_modern_underline_sections_and_indented_findings_allowed(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'cli-manifest.json').write_text(self.MANIFEST_PATH.read_text())
            ref = root / 'content/docs/reference/wal.md'
            ref.parent.mkdir(parents=True, exist_ok=True)
            ref.write_text(
                'Inspect `NEXT` and `[WARN]` badges.\n'
                '```text\nwal archive  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T12:00:00Z)\n\n'
                'FINDINGS\n--------\n  [WARN] archive.sample\n```\n'
            )
            self.assertEqual(module.validate_examples_and_format(root, root / 'cli-manifest.json'), [])

    def test_cli_reference_sql_len_sentinel_raw_default_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.copy_reconciled_files(root)
            cli_ref = root / 'content/docs/cli-reference.md'
            cli_ref.write_text(
                cli_ref.read_text().replace(
                    '| `kbdiag session` | `--sql-len` | `auto` |',
                    '| `kbdiag session` | `--sql-len` | `-1` |',
                )
            )
            errors = module.validate_reconciliation(root, root / 'cli-manifest.json')
            self.assertTrue(any('`kbdiag session` | `--sql-len` | `auto`' in e for e in errors))

    def test_strict_cli_examples_reject_nine_invalid_and_allow_four_valid(self):
        cli_spec = module._build_cli_spec(json.loads(self.MANIFEST_PATH.read_text(encoding='utf-8')))
        must_reject = [
            'kbdiag ha nonsense',
            'kbdiag status sample --duration',
            'kbdiag --version --bad',
            'kbdiag object partition --by=bogus',
            'kbdiag session --state=garbage',
            'kbdiag sql show',
            'kbdiag sql show --id=42 42',
            'kbdiag object table public.t --exact',
            'kbdiag txn --gid=x --xid=1',
            'kbdiag progress',
            'kbdiag repl',
            'kbdiag vacuum',
            'kbdiag session --limit=ten',
            'kbdiag session --limit ten',
            'kbdiag status sample --duration=bogus',
            'kbdiag lock --tree=maybe',
            'kbdiag sql show --id=',
            'kbdiag sql show --id=abc',
            'kbdiag sql show abc',
            'kbdiag object table --schema=public --all-schemas=true',
            'kbdiag object table --catalog-only=false',
            'kbdiag session --limit=',
            # P1-01: numeric ranges, PID type, and --help=false
            'kbdiag session nope',
            'kbdiag lock 0',
            'kbdiag session --sql-len=-1',
            'kbdiag session --limit=-1',
            'kbdiag status --port=0',
            'kbdiag txn --xid=0',
            'kbdiag txn --gid=',
            'kbdiag status sample --duration=61s',
            'kbdiag object index --exact-budget=0',
            'kbdiag sql show --help=false',
            # P1-02: flag dash syntax, compound commands, and strict placeholders
            'kbdiag session -limit 5',
            'kbdiag session ---limit 5',
            'kbdiag sql top ---by=time',
            'kbdiag status -json',
            'kbdiag status && kbdiag nonsense',
            'kbdiag lock --tree && kbdiag profile',
            'kbdiag sql show --id=abc{{foo}}xyz',
            # Shell redirections and escaped separators must not hide trailing invalid flags
            'kbdiag ha cluster -d esrep --events-limit 5 >/dev/null --bogus',
            'kbdiag ha cluster -d esrep --events-limit 5 > /dev/null --bogus',
            'kbdiag ha cluster -d esrep 2>&1 --bogus',
            "kbdiag txn --gid='a > b' --bogus",
            r'kbdiag txn --gid=order\;42 --bogus',
            r'kbdiag txn --gid=order\|42 --bogus',
            # Unterminated quotes and targetless redirections must be rejected
            "kbdiag check --json='true",
            'kbdiag check --json >',
            'kbdiag check --json > > out.json',
        ]
        for cmd in must_reject:
            with self.subTest(reject=cmd):
                err = module._validate_cli_invocation(cmd, cli_spec, 'test.md')
                self.assertIsNotNone(err, f'expected {cmd!r} to be rejected')

        must_allow = [
            'kbdiag sql show -- -42',
            'kbdiag sql show --id=0',
            'kbdiag object index --invalid --unused',
            'kbdiag check --json --html ./patrol.html',
            'kbdiag obj tables',
            'kbdiag object table --schema=public --all-schemas=false',
            'kbdiag session --state=',
            'kbdiag object partition --group-by=',
            "kbdiag txn --gid='a > b'",
            'kbdiag check --json >/dev/null 2>&1',
            'kbdiag lock <pid>',
        ]
        for cmd in must_allow:
            with self.subTest(allow=cmd):
                err = module._validate_cli_invocation(cmd, cli_spec, 'test.md')
                self.assertIsNone(err, f'expected {cmd!r} to be allowed, got: {err}')

    def test_validate_examples_scans_home_index_and_handles_matrix_exit64(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'cli-manifest.json').write_text(self.MANIFEST_PATH.read_text(encoding='utf-8'))
            (root / 'content').mkdir(parents=True, exist_ok=True)
            (root / 'content/_index.md').write_text('Try `kbdiag ha nonsense`.\n', encoding='utf-8')
            mx = root / 'content/docs/command-matrix.md'
            mx.parent.mkdir(parents=True, exist_ok=True)
            mx.write_text(
                '| `A-global-invalid-sslmode` | `kbdiag status --sslmode=bogus` | `host` | `64` | neg | [status](x) |\n'
                '| `A-status-primary` | `kbdiag ha nonsense` | `primary` | `0, 1` | bad | [status](x) |\n',
                encoding='utf-8',
            )
            errors = module.validate_examples_and_format(root, root / 'cli-manifest.json', module.CASES_PATH)
            self.assertTrue(any('content/_index.md' in e and 'nonsense' in e for e in errors))
            self.assertTrue(any('command-matrix.md:2' in e and 'nonsense' in e for e in errors))
            self.assertFalse(any('command-matrix.md:1' in e for e in errors))

    def test_coverage_gaps_bidirectional_gate_on_repo_and_mutations(self):
        # 1. Real repo matches TRANSITION_GAPS bidirectionally (0 new gaps, 0 stale exemptions)
        self.assertEqual(
            module.validate_coverage_gaps(self.REPO_ROOT, self.MANIFEST_PATH, module.CASES_PATH),
            [],
        )

        # 2. Copy content tree into temp dir and test BOTH directions
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            src_docs = self.REPO_ROOT / 'content' / 'docs'
            for p in src_docs.rglob('*.md'):
                dst = root / p.relative_to(self.REPO_ROOT)
                dst.parent.mkdir(parents=True, exist_ok=True)
                dst.write_text(p.read_text(encoding='utf-8'), encoding='utf-8')

            # 2a. Introducing a new coverage regression (drop a global flag, JSON op, and matrix case) must fail
            cli_ref = root / 'content/docs/cli-reference.md'
            cli_ref.write_text(cli_ref.read_text().replace('| `--timeout` |', '| `--removed` |'))
            rr = root / 'content/docs/get-started/reading-results.md'
            rr.write_text(rr.read_text().replace('| `wal.retention` |', '| `removed.op` |'))
            mx = root / 'content/docs/command-matrix.md'
            mx.write_text(mx.read_text().replace('| `A-global-help` |', '| `REMOVED-ID` |'))

            reg_errors = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(any('Coverage regression' in e and 'l4_global_flag:en:--timeout' in e for e in reg_errors))
            self.assertTrue(any('Coverage regression' in e and 'json_op:en:wal.retention' in e for e in reg_errors))
            self.assertTrue(any('Coverage regression' in e and 'matrix_case:en:A-global-help' in e for e in reg_errors))

            # 2b. Deleting a required L2 playbook or index link must fail as a regression,
            # and passing a non-empty exemption for an already-covered item must fail as stale.
            cli_ref.write_text((self.REPO_ROOT / 'content/docs/cli-reference.md').read_text(encoding='utf-8'))
            rr.write_text((self.REPO_ROOT / 'content/docs/get-started/reading-results.md').read_text(encoding='utf-8'))
            mx.write_text((self.REPO_ROOT / 'content/docs/command-matrix.md').read_text(encoding='utf-8'))
            pb = root / 'content/docs/scenarios/disk-and-wal.md'
            pb_saved = pb.read_text(encoding='utf-8')
            pb.unlink()
            pb_reg_errors = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(
                any('Coverage regression' in e and 'l2_playbook:en:disk-and-wal' in e for e in pb_reg_errors)
            )
            pb.write_text(pb_saved, encoding='utf-8')

            stale_errors = module.validate_coverage_gaps(
                root,
                self.MANIFEST_PATH,
                module.CASES_PATH,
                transition_gaps=frozenset({'l2_playbook:en:disk-and-wal'}),
            )
            self.assertTrue(
                any('Stale TRANSITION_GAPS exemption' in e and 'l2_playbook:en:disk-and-wal' in e for e in stale_errors)
            )

            # 2c. Real repo has ZERO coverage gaps (TRANSITION_GAPS locked to empty frozenset, CORE covers all 29 routes),
            # and a flag documented only on a sibling route (`sql top --limit`) must NOT credit `kbdiag sql --limit`.
            self.assertEqual(module.TRANSITION_GAPS, frozenset())
            self.assertEqual(len(module.CORE), 29)
            for slug in module.PLANNED_L2_PLAYBOOKS:
                self.assertIn(f'docs/scenarios/{slug}/', module.CORE)
            gaps = module.compute_coverage_gaps(self.REPO_ROOT, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertEqual(gaps, set())
            cli_spec = module._build_cli_spec(json.loads(self.MANIFEST_PATH.read_text(encoding='utf-8')))
            sql_top_only_pairs = module._extract_scoped_route_flags('```bash\nkbdiag sql top --limit 10\n```\n', 'sql', cli_spec)
            self.assertIn(('kbdiag sql top', '--limit'), sql_top_only_pairs)
            self.assertNotIn(('kbdiag sql', '--limit'), sql_top_only_pairs)

            # 2d. Scoped flag rows on reference cards pass example validation (even for `sql show`) while still checking description examples and rejecting `---flag`.
            sql_card = root / 'content/docs/reference/sql.md'
            sql_card.write_text(
                sql_card.read_text(encoding='utf-8')
                + '\n| `kbdiag sql show` | `--sql-db` | Filter by DB, e.g. `kbdiag sql show --id=42` |\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            sql_card.write_text(
                sql_card.read_text(encoding='utf-8')
                + '| `kbdiag sql show` | `---sql-db` | Extra leading dash |\n'
                + '| `kbdiag sql show` | `--sql-user` | Bad example `kbdiag ha nonsense` |\n',
                encoding='utf-8',
            )
            bad_desc_errors = module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(any('---sql-db' in e for e in bad_desc_errors))
            self.assertTrue(any('nonsense' in e for e in bad_desc_errors))
            sql_card.write_text((self.REPO_ROOT / 'content/docs/reference/sql.md').read_text(encoding='utf-8'), encoding='utf-8')

            # 2e. Prose route-flag binding handles full canonical routes, distributive adverbs, and multi-flag lists without crediting unrelated siblings.
            cli_spec = module._build_cli_spec(json.loads(self.MANIFEST_PATH.read_text(encoding='utf-8')))
            full_pairs = module._extract_scoped_route_flags(
                'Only `kbdiag maint vacuum` and `kbdiag maint freeze` both take `--schema`, `--all-schemas`, and `--limit` (default 20).\n',
                'maint',
                cli_spec,
            )
            for route in ('kbdiag maint vacuum', 'kbdiag maint freeze'):
                for fl in ('--schema', '--all-schemas', '--limit'):
                    self.assertIn((route, fl), full_pairs)
            zh_pairs = module._extract_scoped_route_flags(
                '`vacuum` 和 `freeze` 均支持 `--schema` 和 `--limit`。\n', 'maint', cli_spec
            )
            for route in ('kbdiag maint vacuum', 'kbdiag maint freeze'):
                for fl in ('--schema', '--limit'):
                    self.assertIn((route, fl), zh_pairs)
            unrelated_pairs = module._extract_scoped_route_flags(
                '`vacuum` takes `--limit`, while `freeze` defaults to all schemas.\n', 'maint', cli_spec
            )
            self.assertIn(('kbdiag maint vacuum', '--limit'), unrelated_pairs)
            self.assertNotIn(('kbdiag maint freeze', '--limit'), unrelated_pairs)

            # 2f. P1-03 adversarial coverage checks: no prose-substring path credit, standalone parent vs subcommand, no wrong-sibling sole-owner credit
            ha_en_orig = (self.REPO_ROOT / 'content/docs/reference/ha.md').read_text(encoding='utf-8')
            ha_card = root / 'content/docs/reference/ha.md'
            ha_no_events = '\n'.join(
                ln for ln in ha_en_orig.splitlines() if '--events-limit' not in ln
            ) + '\n'

            # (a) Removing `kbdiag ha repl` and writing plain prose "Compare ha replication lag across nodes." must report gap
            ha_no_repl = re.sub(r'kbdiag ha repl[^\n]*', 'Compare ha replication lag across nodes.', ha_en_orig)
            ha_no_repl = ha_no_repl.replace('`ha repl`', 'ha replication')
            ha_card.write_text(ha_no_repl, encoding='utf-8')
            self.assertIn(
                'l3_path:en:kbdiag ha repl',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (b) Removing standalone `kbdiag ha` while retaining subcommands must report gap for `kbdiag ha`
            ha_no_parent = '\n'.join(
                ln for ln in ha_en_orig.splitlines()
                if not re.search(r'(?:^|`)(?:kbdiag ha)(?:`|\s*$)', ln.strip())
            ) + '\n'
            ha_card.write_text(ha_no_parent, encoding='utf-8')
            self.assertIn(
                'l3_path:en:kbdiag ha',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (c) Removing `--events-limit` on `ha cluster` and writing "`slots` supports `--events-limit`." must report gap
            ha_wrong_sibling = ha_no_events + '\n`slots` supports `--events-limit`.\n'
            ha_card.write_text(ha_wrong_sibling, encoding='utf-8')
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (d) Invalid compound fenced example (`export ...; kbdiag ... --events-limit=-5`) must fail BOTH example validation AND earn NO coverage credit
            ha_bad_export = ha_no_events + '\n```bash\nexport KINGBASE_HOST=localhost; kbdiag ha cluster -d esrep --events-limit=-5\n```\n'
            ha_card.write_text(ha_bad_export, encoding='utf-8')
            self.assertTrue(
                any('--events-limit' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (e) Redirected fenced example with trailing bogus flag must fail BOTH example validation AND earn NO coverage credit
            ha_bad_redir = ha_no_events + '\n```bash\nkbdiag ha cluster -d esrep --events-limit 5 >/dev/null --bogus\n```\n'
            ha_card.write_text(ha_bad_redir, encoding='utf-8')
            self.assertTrue(
                any('--bogus' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (f) Annotated shell fences (`bash {linenos=true}`) must be validated AND earn coverage when valid
            ha_annotated_ok = ha_no_events + '\n```bash {linenos=true}\nkbdiag ha cluster -d esrep --events-limit 5\n```\n'
            ha_card.write_text(ha_annotated_ok, encoding='utf-8')
            self.assertEqual(module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            self.assertNotIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )
            ha_annotated_bad = ha_no_events + '\n```bash {linenos=true}\nkbdiag ha cluster -d esrep --events-limit 5 --bogus\n```\n'
            ha_card.write_text(ha_annotated_bad, encoding='utf-8')
            self.assertTrue(
                any('--bogus' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (g) Unterminated quotes and targetless redirections must fail validation AND earn NO coverage credit
            for bad_line in (
                "kbdiag ha cluster -d 'esrep --events-limit 5",
                'kbdiag ha cluster -d esrep --events-limit 5 >',
            ):
                ha_card.write_text(
                    ha_no_events + f'\n```bash\n{bad_line}\n```\n',
                    encoding='utf-8',
                )
                self.assertTrue(
                    any('shell syntax error' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH)),
                    f'expected syntax error for {bad_line!r}',
                )
                self.assertIn(
                    'l3_flag:en:kbdiag ha cluster:--events-limit',
                    module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
                )

            # (h) Four-backtick `text` fence is NOT shell (no validation/coverage), while four-backtick `bash {linenos=true}` IS shell
            ha_card.write_text(
                ha_no_events + '\n````text\nkbdiag ha cluster -d esrep --events-limit 5\n````\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )
            ha_card.write_text(
                ha_no_events + '\n````bash {linenos=true}\nkbdiag ha cluster -d esrep --events-limit 5\n````\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            self.assertNotIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (i) Multiline shell continuation inside quotes and outside quotes is valid and earns coverage
            ha_card.write_text(
                ha_no_events
                + '\n```bash\nkbdiag ha cluster \\\n  -d "es\\\nrep" \\\n  --events-limit 5\n```\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            self.assertNotIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )

            # (j) Comment with apostrophe after `;#`, console output with apostrophe, and 4-space indented fence markers must not hide invalid commands
            ha_card.write_text(
                ha_en_orig + "\n```bash\necho ready;# It's ready\nkbdiag ha cluster --events-limit=-1\n```\n",
                encoding='utf-8',
            )
            self.assertTrue(
                any('--events-limit' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            ha_card.write_text(
                ha_en_orig
                + "\n```console\n$ kbdiag ha\nCan't reach the database\n$ kbdiag ha cluster --events-limit=-1\n```\n",
                encoding='utf-8',
            )
            self.assertTrue(
                any('--events-limit' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            ha_card.write_text(
                ha_no_events
                + '\n    ~~~text\n\n```bash\nkbdiag ha cluster --events-limit=-1\n```\n',
                encoding='utf-8',
            )
            self.assertTrue(
                any('--events-limit' in e for e in module.validate_examples_and_format(root, self.MANIFEST_PATH, module.CASES_PATH))
            )
            ha_card.write_text(
                ha_no_events
                + '\n```text\n    ```\nkbdiag ha cluster -d esrep --events-limit 5\n```\n',
                encoding='utf-8',
            )
            self.assertIn(
                'l3_flag:en:kbdiag ha cluster:--events-limit',
                module.compute_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH),
            )
            ha_card.write_text(ha_en_orig, encoding='utf-8')

            # Verify all 7 L2 playbook slugs (including original lock-waits & slow-sql) are covered across files, scenarios/_index, and L1 docs/_index
            self.assertEqual(
                module.PLANNED_L2_PLAYBOOKS,
                (
                    'disk-and-wal',
                    'ha-and-replication',
                    'vacuum-and-freeze',
                    'connections-and-sessions',
                    'patrol-and-inventory',
                ),
            )
            self.assertEqual(
                module.ALL_L2_PLAYBOOKS,
                (
                    'lock-waits',
                    'slow-sql',
                    'disk-and-wal',
                    'ha-and-replication',
                    'vacuum-and-freeze',
                    'connections-and-sessions',
                    'patrol-and-inventory',
                ),
            )
            sc_idx = root / 'content/docs/scenarios/_index.md'
            sc_idx_saved = sc_idx.read_text(encoding='utf-8')
            sc_idx.write_text(sc_idx_saved.replace('/docs/scenarios/lock-waits', '/docs/scenarios/removed'), encoding='utf-8')
            sc_reg = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(any('Coverage regression' in e and 'l2_index_link:en:lock-waits' in e for e in sc_reg))
            sc_idx.write_text(sc_idx_saved, encoding='utf-8')

            docs_idx = root / 'content/docs/_index.md'
            docs_idx_saved = docs_idx.read_text(encoding='utf-8')
            docs_idx.write_text(docs_idx_saved.replace('/docs/scenarios/slow-sql', '/docs/scenarios/removed'), encoding='utf-8')
            l1_reg = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(any('Coverage regression' in e and 'l1_playbook_link:en:slow-sql' in e for e in l1_reg))
            docs_idx.write_text(docs_idx_saved, encoding='utf-8')

            docs_idx_zh = root / 'content/docs/_index.zh.md'
            docs_idx_zh_saved = docs_idx_zh.read_text(encoding='utf-8')
            docs_idx_zh.write_text(docs_idx_zh_saved.replace('/docs/scenarios/lock-waits', '/docs/scenarios/removed'), encoding='utf-8')
            l1_zh_reg = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
            self.assertTrue(any('Coverage regression' in e and 'l1_playbook_link:zh:lock-waits' in e for e in l1_zh_reg))
            docs_idx_zh.write_text(docs_idx_zh_saved, encoding='utf-8')

            # Replacing a clickable relref link with plain inline code, code-wrapped link,
            # escaped link (\[...]), image (![...]), fenced links (top-level or nested in blockquote/list),
            # or multiline inline code span must fail as a regression;
            # while a code-only label (`[`lock-waits`](...)`) and an HTML comment containing an unmatched fence opener
            # above the table must still pass.
            for replacement in (
                '`/docs/scenarios/lock-waits`',
                '`[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})`',
                '\\[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})',
                '![Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})',
                '\n~~~text\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n~~~\n',
                '\n> ```markdown\n> [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n> ```\n',
                '\n- example:\n  ~~~text\n  [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n  ~~~\n',
                '\n``\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n``\n',
                '\n```text\n- ```\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n```\n',
                '\nShow `` ` `` here. <!-- draft\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n-->\n',
                '\n- level 1\n  - level 2\n    - ```markdown\n      [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n      ```\n',
                '\nShow `\n#include <stdio.h>\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n`\n',
                '\nShow `\n| pipe line not a table\n[Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n`\n',
                '\n- Parent\n  - Child\n\n  Back to parent.\n\n      [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n',
                '\n- L1\n  - L2\n    - Example `start\n      2. [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n      end`\n',
                '\n\n`Choose A | [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})` | Example\n--- | ---\n',
            ):
                docs_idx.write_text(
                    docs_idx_saved.replace(
                        '[Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})',
                        replacement,
                    ),
                    encoding='utf-8',
                )
                reg = module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH)
                self.assertTrue(
                    any('Coverage regression' in e and 'l1_playbook_link:en:lock-waits' in e for e in reg),
                    f'expected l1_playbook_link regression for replacement {replacement!r}, got {reg}',
                )
            # Valid edge cases that MUST keep passing:
            # 1) code-only link label, 2) commented unmatched fence, 3) 4-space indented ``` before table,
            # 4) literal `<!--` inside double-backtick span, 5) unclosed fence inside prior list item,
            # 6) unmatched backticks in adjacent bullets around a real link.
            docs_idx.write_text(
                docs_idx_saved.replace(
                    '[Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})',
                    '[`lock-waits`]({{< relref "/docs/scenarios/lock-waits" >}})',
                ).replace(
                    '## Jump by symptom {#symptoms}',
                    '<!--\n```bash\ncommented unmatched fence\n-->\n\n'
                    '    ```\n\n'
                    'Show ``<!--`` here.\n\n'
                    '- ```text\n  unclosed fence in prior bullet\n'
                    '- unmatched ` backtick in bullet 1\n'
                    '- real text bullet 2\n'
                    '- unmatched ` backtick in bullet 3\n\n'
                    '## Jump by symptom {#symptoms}',
                ),
                encoding='utf-8',
            )
            self.assertEqual(module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            # Link in a list item between adjacent list items containing unmatched backticks,
            # and link in a short-dash GFM table cell flanked by backticks, must still count.
            docs_idx.write_text(
                docs_idx_saved.replace(
                    '[Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})',
                    'plain text',
                )
                + '\n- unmatched ` backtick 1\n'
                + '- [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}})\n'
                + '- unmatched ` backtick 2\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            docs_idx.write_text(
                docs_idx_saved.replace(
                    '[Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})',
                    'plain text',
                )
                + '\n| Col1 | Col2 | Col3 |\n'
                + '| - | - | - |\n'
                + '| literal ` tick | [Lock waits]({{< relref "/docs/scenarios/lock-waits" >}}) | `kbdiag status` |\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_coverage_gaps(root, self.MANIFEST_PATH, module.CASES_PATH), [])
            docs_idx.write_text(docs_idx_saved, encoding='utf-8')

    def test_mermaid_fence_cli_validation(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'content/docs/scenarios').mkdir(parents=True)
            manifest = root / 'cli-manifest.json'
            manifest.write_text(self.MANIFEST_PATH.read_text(encoding='utf-8'), encoding='utf-8')
            page = root / 'content/docs/scenarios/sample.md'
            page.write_text(
                '```mermaid\n'
                'flowchart TD\n'
                '  A["Step 1: kbdiag ha (primary & standby)"] --> B["Step 2: kbdiag sql show --id=-42"]\n'
                '  B --> C["Step 3: kbdiag object table public.orders --catalog-only"]\n'
                '  C --> D["步骤 4：kbdiag wal archive与 kbdiag wal checkpoint"]\n'
                '  D --> E["步骤 5：kbdiag -d 业务库 object table --by size"]\n'
                '  E --> F["Run kbdiag status."]\n'
                '  F --> G["步骤 6：kbdiag -d 和平库 status"]\n'
                '  G --> H["步骤 7：kbdiag status。"]\n'
                '```\n',
                encoding='utf-8',
            )
            self.assertEqual(module.validate_examples_and_format(root, manifest, module.CASES_PATH), [])

            page.write_text(
                '```mermaid\n'
                'flowchart TD\n'
                '  A["Step 1: kbdiag object table --catalog-only"] --> B["Step 2: kbdiag ha nonsense"]\n'
                '  B --> C["Step 3: kbdiag sql show --id=-42,0"]\n'
                '  C --> D["运行kbdiag ha nonsense"]\n'
                '  D --> E["Step 5: kbdiag status ---bogus"]\n'
                '  E --> F["Step 6: kbdiag sql show --id=-42，0"]\n'
                '```\n',
                encoding='utf-8',
            )
            errs = module.validate_examples_and_format(root, manifest, module.CASES_PATH)
            self.assertTrue(any('--catalog-only' in e for e in errs), f'expected --catalog-only error, got {errs}')
            self.assertTrue(any('sample.md:3:' in e and 'nonsense' in e for e in errs), f'expected line 3 nonsense error, got {errs}')
            self.assertTrue(any('-42,0' in e for e in errs), f'expected -42,0 error, got {errs}')
            self.assertTrue(any('sample.md:5:' in e and 'nonsense' in e for e in errs), f'expected line 5 CJK-adjacent nonsense error, got {errs}')
            self.assertTrue(any('---bogus' in e for e in errs), f'expected ---bogus error, got {errs}')
            self.assertTrue(any('-42，0' in e for e in errs), f'expected -42，0 error, got {errs}')

if __name__=='__main__':
    unittest.main()
