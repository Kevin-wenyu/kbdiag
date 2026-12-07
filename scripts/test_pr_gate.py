import unittest

import pr_gate


VALID_BODY = """
## 验收标准
- `go test -race -count=1 ./...` 全部通过

## 用户批准
"确认" (2026-12-06 22:19)

## 影响清单
- [x] 代码（Go 源码 / 脚本）
- [ ] 文档

## 验证证据
`go test -race -count=1 ./...` -> 1315 passed

## NOT RUN 项
barn 4 节点真机 VM 未重跑

## 风险与回滚
`git revert` 即可回退
"""


class PRGateTests(unittest.TestCase):
    def test_draft_approval_sha_mismatch_does_not_warn(self):
        errs, warns, _ = pr_gate.evaluate_pr(
            "ci(pr-gate): warn on approval SHA mismatch", VALID_BODY, [],
            is_draft=True, head_sha="1234567890abcdef1234567890abcdef12345678",
        )
        self.assertEqual(errs, [])
        self.assertEqual(warns, [])

    def test_current_approval_sha_prefix_or_full_does_not_warn(self):
        head_sha = "1234567890abcdef1234567890abcdef12345678"
        for approved_sha in (head_sha[:7], head_sha.upper()):
            with self.subTest(approved_sha=approved_sha):
                body = VALID_BODY.replace('"确认" (2026-12-06 22:19)', f"Approved `{approved_sha}`")
                errs, warns, _ = pr_gate.evaluate_pr(
                    "ci(pr-gate): warn on approval SHA mismatch", body, [],
                    is_draft=False, head_sha=head_sha,
                )
                self.assertEqual(errs, [])
                self.assertEqual(warns, [])

    def test_missing_or_old_approval_sha_warns_without_errors(self):
        for approval in ("Approved without SHA", "Approved `abcdef0123456789abcdef0123456789abcdef01`"):
            with self.subTest(approval=approval):
                body = VALID_BODY.replace('"确认" (2026-12-06 22:19)', approval)
                errs, warns, _ = pr_gate.evaluate_pr(
                    "ci(pr-gate): warn on approval SHA mismatch", body, [],
                    is_draft=False, head_sha="1234567890abcdef1234567890abcdef12345678",
                )
                self.assertEqual(errs, [])
                self.assertEqual(warns, [
                    "Approval SHA mismatch warning (non-blocking): '## 用户批准' does not reference current HEAD 1234567."
                ])

    def test_different_full_approval_sha_with_same_prefix_warns(self):
        body = VALID_BODY.replace(
            '"确认" (2026-12-06 22:19)',
            "Approved `1234567a90abcdef1234567890abcdef12345678`",
        )
        errs, warns, _ = pr_gate.evaluate_pr(
            "ci(pr-gate): warn on approval SHA mismatch", body, [],
            is_draft=False, head_sha="1234567890abcdef1234567890abcdef12345678",
        )
        self.assertEqual(errs, [])
        self.assertEqual(warns, [
            "Approval SHA mismatch warning (non-blocking): '## 用户批准' does not reference current HEAD 1234567."
        ])

    def test_valid_pr_passes(self):
        errs, warns, _ = pr_gate.evaluate_pr(
            "feat(ci): add pr task card gate",
            VALID_BODY,
            [{"filename": "scripts/pr_gate.py", "additions": 50, "deletions": 0}],
        )
        self.assertEqual(errs, [])
        self.assertEqual(warns, [])

    def test_missing_or_placeholder_section_fails(self):
        bad_body = VALID_BODY.replace('"确认" (2026-12-06 22:19)', "TODO")
        errs, _, _ = pr_gate.evaluate_pr("docs(core): update readme", bad_body, [])
        self.assertTrue(any("用户批准" in e for e in errs))

        missing_body = "\n".join(ln for ln in VALID_BODY.splitlines() if "## 风险与回滚" not in ln)
        errs, _, _ = pr_gate.evaluate_pr("docs(core): update readme", missing_body, [])
        self.assertTrue(any("风险与回滚" in e for e in errs))

    def test_dual_repo_checked_requires_docs_reference(self):
        dual_body = VALID_BODY.replace("- [ ] 文档", "- [x] 双仓（kbdiag-docs）")
        errs, _, _ = pr_gate.evaluate_pr("feat(docs): update cli", dual_body, [])
        self.assertTrue(any("kbdiag-docs" in e for e in errs))

        dual_ok = dual_body + "\nhttps://github.com/Kevin-wenyu/kbdiag-docs/pull/1\n"
        errs, _, _ = pr_gate.evaluate_pr("feat(docs): update cli", dual_ok, [])
        self.assertEqual(errs, [])

    def test_golden_change_requires_rationale(self):
        files = [{"filename": "internal/scenario/testdata/check_ok.txt.golden", "additions": 5, "deletions": 2}]
        errs, _, _ = pr_gate.evaluate_pr("test(scenario): update output", VALID_BODY, files)
        self.assertTrue(any("Golden 变更原因摘要" in e for e in errs))

        with_reason = VALID_BODY + "\n### Golden 变更原因摘要\n新增 check 文本格式断言覆盖\n"
        errs, _, _ = pr_gate.evaluate_pr("test(scenario): update output", with_reason, files)
        self.assertEqual(errs, [])

    def test_sensitive_path_disallows_chore_and_allows_fix_or_test_only(self):
        prod_sec = [{"filename": "internal/conn/conn.go", "additions": 3, "deletions": 0}]
        errs, _, notes = pr_gate.evaluate_pr("chore(conn): tweak startup", VALID_BODY, prod_sec)
        self.assertTrue(any("disallowed" in e for e in errs))
        self.assertTrue(any("SECURITY NOTICE" in n for n in notes))

        errs, _, _ = pr_gate.evaluate_pr("fix(conn): strip PGOPTIONS", VALID_BODY, prod_sec)
        self.assertEqual(errs, [])

        test_sec = [{"filename": "internal/conn/conn_test.go", "additions": 20, "deletions": 0}]
        errs, _, _ = pr_gate.evaluate_pr("test(conn): verify read-only startup", VALID_BODY, test_sec)
        self.assertEqual(errs, [])

    def test_granularity_warning_triggered_over_threshold(self):
        big_files = [{"filename": f"internal/rule/f{i}.go", "additions": 50, "deletions": 0} for i in range(21)]
        errs, warns, _ = pr_gate.evaluate_pr("refactor(rule): split helpers", VALID_BODY, big_files)
        self.assertEqual(errs, [])
        self.assertEqual(len(warns), 1)


if __name__ == "__main__":
    unittest.main()
