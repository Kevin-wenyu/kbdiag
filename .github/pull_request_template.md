## 变更说明
- 简要描述本 PR 的目的与对应条目（如 `docs/PLAN.md` / 差异编号）。

## 一致性与契约检查清单
- [ ] **CLI / 文档同步**：本次变更是否影响命令、子命令、别名、参数、默认值、输出格式或退出码？
  - 若是，已更新 `cmd/kbdiag/testdata/cli-manifest.json`，已运行 `python3 scripts/sync-cli-docs.py --write --docs-repo ../kbdiag-docs`，并同步修改 `docs/PRD.md` / `docs/queries.md` 与 `kbdiag-docs` 实战卡。
- [ ] **只读与包边界**：未在诊断路径（`cmd/kbdiag`、`internal/conn`、`internal/probe`）引入写操作；`internal/rule` 保持纯函数且不 import `conn`/`probe`。
- [ ] **本地必跑**：
  - [ ] `go vet ./... && go test -race -count=1 ./...`
  - [ ] `python3 scripts/sync-cli-docs.py --check-main`
  - [ ] 若涉及 `kbdiag-docs`，已运行 `python3 scripts/sync-cli-docs.py --check --docs-repo ../kbdiag-docs`
