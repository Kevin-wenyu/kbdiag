---
title: "ADR-002：单事实源 Manifest 与双语 CI 门禁"
description: "以 cli-manifest.json 为唯一命令树权威，联动双语文档站、Doc hygiene 与发布校验门禁。"
weight: 20
---

- **状态**：Accepted（永久生效）
- **锚定来源**：`docs/PLAN.md §2`、`.github/workflows/ci.yml`、`scripts/pr_gate.py`、`scripts/release_check.py`

## 决策内容

1. **单一命令树事实源**：
   - 以 `cmd/kbdiag/testdata/cli-manifest.json` 作为公开命令树（6 组 12 个规范命令、36 条规范路径、84 项局部参数、34 个 JSON 操作 ID 与 10 个全局参数）的唯一权威。
   - 严禁手改 `README.md` / `README.zh-CN.md` 中的自动生成 CLI 区块，必须通过 `scripts/sync-cli-docs.py` 生成并经 CI `--check` 校验。
2. **五道联动自动化门禁**：
   - Go 契约测试：`consistency_test.go` 与 `matrix_coverage_test.go`（`TestMECECommandMatrixCoverage`）。
   - 文档同步检查：`scripts/sync-cli-docs.py --check` 与 `e2e/matrix/export_docs.py --check`。
   - 对外站门禁：`site/scripts/check-site.py`（含 `TRANSITION_GAPS = frozenset()` 零豁免与 CSS 对比度守门）。
   - `Doc hygiene`（`ci.yml:34-40`）：`docs/` 顶层 `.md` 严格等于 `docs/PLAN.md`、`docs/PRD.md`、`docs/engineering.md`、`docs/queries.md` 四文件，不可增删。
   - 发布校验与 PR 门禁：`scripts/release_check.py` 强制核对 `docs/chronicle/*.md` 中的发布 tag 与 SHA；`scripts/pr_gate.py` 强制 6 段中文 PR 任务卡并在实质改动 `> 20` 文件或 `> 800` 行时告警。
3. **双站物理隔离**：
   - 对外用户站 `site/` 由 `.github/workflows/github-pages.yaml` 自动构建发布公网；伴生研发站 `spec/` 仅用于本地 `make spec-serve` 监工与 Agent 共享黑板，绝不接入公网流水线。
