# kbdiag Post-v2.5.0 活跃计划

> 结构化研发黑板入口：活跃排期与长期观察已拆分为 [`spec/content/roadmap/`](../spec/content/roadmap/)（本文件原位保留供 CI `Doc hygiene` 守门与同步指针）。

`v2.5.0` 已发布（tag `v2.5.0`，`049cca56320bcbff1cd609dc9fe8e2f4b6fb02d4`），后续站点与门禁收口 PR #41–#44 已合入 `main`（基线 `be0a5e611f8b38c4c7c34f36667f857b92064349`）。历史阶段记录、旧批次表格及未立项的 2026-12-07 Output-First 草案已归档至 [`docs/chronicle/2026-12-18.md`](chronicle/2026-12-18.md)。当前产品契约见 [`docs/PRD.md`](PRD.md)，工程分层与验证环境见 [`docs/engineering.md`](engineering.md)，全局规则见 [`AGENTS.md`](../AGENTS.md)。

**本文仅作活跃规划与门禁基线，不授予任何合入或发布权限。**

---

## 1. 四条不可动摇的生产铁律

1. **绝不对生产带来二次伤害（默认低干扰、有预算、可取消、超限主动降级）**：单并发诊断连接、`default_transaction_read_only = on`、`lock_timeout = 500ms`、从连接开始的全生命周期 `--total-timeout` + `signal.NotifyContext` 取消闭环；默认禁止全库逐对象加 `AccessShareLock` 或 `COUNT(*)`；永不自动执行写修复或 `EXPLAIN ANALYZE`；未来任何进程追踪能力均明确排除会 `ptrace` 暂停进程的 `pstack`/`gdb`。
2. **双版本单二进制、按能力自适应**：通过 Identify 探测完整 KES build、`database_mode`、`xid` 字节宽（4/8）、实际视图列与函数存在性选明确 SQL 变体，不靠猜测版本号，未知能力安全降级。
3. **分证据等级诚实验收**：真实故障注入 + 阴性对照 + 诱饵 + 主备角色 + 三档权限矩阵；无法在实验集群安全造出的危险分支诚实标 `L1/L2_only`，未测组合标 `not_run`，绝不假绿。
4. **全透明与凭据安全**：`--debug` 输出 `probe_id`/`variant`/`SQL hash`/耗时/行数/SQLSTATE/剩余预算，绝不输出绑定参数、DSN、密码或结果行；敏感字段（密码散列、FDW/DBLink options、原始业务 SQL）默认白名单脱敏；离线 HTML 与未来取证包严格零 JS、CSP、Unix `0600` 原子落盘。

---

## 2. 内核契约、验证口径与审批门禁

1. **单事实源与全局 Verdict 优先级**：每个 `probe_id` 与规则保持唯一归属，单次执行内复用不重采；严格保持 `FAIL > WARN > UNKNOWN > OK`，局部缺失/遮蔽（`redacted[]`/`skipped`/`not_applicable`）不得掩盖同报告已确认的 `FAIL`/`WARN`。
2. **Output-First 防机械开发**：任何新增命令或 L2 实体钻取，写代码前须先产出 1 屏 4 态输出样本（健康 / 异常 / 权限遮蔽 / 超时部分）+ KES 数据源可行性核对，经用户拍板后再实施编码、单测与双版本实测。
3. **单仓单一 Manifest CI 护栏**：以 [`cmd/kbdiag/testdata/cli-manifest.json`](../cmd/kbdiag/testdata/cli-manifest.json) 为公开命令树、别名与参数的唯一权威，由 `consistency_test.go`、`matrix_coverage_test.go`、`scripts/sync-cli-docs.py --check`、`e2e/matrix/export_docs.py --check` 与 `site/scripts/check-site.py` 共同守门；门面与双语文档未通过护栏前绝不打发布 Tag。
4. **三档权限验证口径**：当前 MECE 矩阵（`e2e/matrix/cases.json`）与权限注入套件（`e2e/inject/permissions.sh`、`e2e/v202_test.go`）严格区分三档身份——普通非监控账号（矩阵中 `kbdiag_lab_order` 具实验业务表 DML 权限，见 `cmd/kbdiag-lab/init_clean.go:208,241`；注入中 `kbdiag_inj_ro` 为显式设置 `default_transaction_read_only=on` 的专用只读账号，见 `e2e/inject/permissions.sh:7-11`）、监控账号（`kbdiag_lab_mon` / `kbdiag_inj_monitor`，含 `sys_monitor`）、特权账号（`system`）。总览表中的 `not_run` 指该 `cases.json` + `permissions.sh` 统计范围内未覆盖；历史 `e2e/*_test.go` 与 [`docs/queries.md`](queries.md) 中另保留使用 `kbdiag_ro` 的既有实测记录，见 [`README.md`](../README.md) 与 [`docs/queries.md`](queries.md)。
5. **`L1/L2_only` 与安全边界**：破坏性停止线分支（`space.disk_full` 真实磁盘打满、`freeze` 2^31 XID 冻结停写线、真实授权过期）永不在真实集群制造，继续诚实保留 `L1/L2_only`（由 L1/L2 单测与 golden 覆盖）；`barn` 节点仅 `linux/arm64`，`linux/amd64` 真机运行标 `NOT RUN`（经 `GOOS=linux GOARCH=amd64 go vet ./...` 与单测守门）。复跑与注入安全流程见 [`e2e/matrix/README.md`](../e2e/matrix/README.md)。
6. **L6 用户验收与两类审批留痕**：编译成功、本地单测与冒烟均不替代 L4/L5 真机实测；最终 L6 验收由用户依据可复现命令与证据确认。「批准设计/范围」与「批准合入/发布」严格分开留痕，以 GitHub 原始留言链接 + 完整提交 SHA 为唯一权威凭证；批准后新增提交须就最新 SHA 重新获批。

---

## 3. 当前公开命令树（`v2.5.0` 基线）

以 [`cmd/kbdiag/testdata/cli-manifest.json`](../cmd/kbdiag/testdata/cli-manifest.json) 和 [CLI 参考](../site/content/docs/cli-reference.zh.md) 为准：6 组共 12 个规范顶层命令，另有 24 个公开子命令。

| 帮助分组 | 公开入口与子命令 |
|---|---|
| 总入口 | `status [sample]`、`check` |
| 运行与并发 | `session [pid]`、`session waits`、`session progress`、`lock [pid]`、`txn` |
| 工作负载 | `sql top`、`sql show` |
| 存储、对象与维护 | `space`（`db`、`tablespace`）、`object`（`summary`、`table`、`partition`、`index`、`seq`）、`maint`（`summary`、`vacuum`、`freeze`） |
| 持久化与刷盘 | `wal`（`archive`、`checkpoint`、`retention`） |
| 复制与实例 | `ha`（`summary`、`repl`、`slots`、`cluster`）、`server`（`params`、`license`） |

`check` 采集 17 个底层证据条目组成 10 域矩阵；覆盖率 `10/10` 仅证明证据齐全，`recovery` 仍为 `unverified`。

---

## 4. 真实现场反馈收集清单

面向实际 KingbaseES 现场与测试反馈，重点收集以下 6 类信号（沉淀后再排入 `v2.5.1` 或 `v2.6`）：

- **KES 构建与小版本差异**：除 `V008R006C009B0014` 与 `V009R002C016` 外的视图列、函数签名、OID 或 `interval` 返回差异。
- **非 Oracle 兼容模式反馈**：PG / MySQL / SQLServer 模式下的 SQL 兼容行为与实际需求优先级。
- **大规模实例与预算调优**：高对象数/多 schema 实例下默认 `--timeout`、`--total-timeout`、`--exact-budget` 与目录估算耗时表现。
- **最小权限与遮蔽体验**：现场只读账号实际授权集合下 `redacted[]` / `skipped` 提示是否清晰、是否存在误判或可避免的权限降级。
- **输出可读性与离线 HTML**：窄屏终端对齐、`[NEXT]` 跳转准确性与 `check --html` 脱敏/分享体验。
- **高可用与拓扑边界**：多备库、级联备库、无槽备库、`synchronous_standby_names` 多种写法及非 `repmgr` 部署形态。

---

## 5. `v2.5.1` 微修队列（不扩命令面）

仅承接现场缺陷修复、测试矩阵补齐与文档/工具收口：

- 现场反馈的高优先级缺陷与 KES 兼容小修（单点纵向闭环 + 回归测试）。
- 补齐 `e2e/matrix/cases.json` 中当前标 `not_run` 的普通非监控账号（`kbdiag_lab_order`/`kbdiag_inj_ro`）与监控账号（`kbdiag_lab_mon`/`kbdiag_inj_monitor`）组合覆盖（如 `lock`/`txn`/`space`/`wal`）。
- 按需为 `e2e/matrix/run.py` 增补单用例过滤参数（如 `--case`）与同步刷新 `docs/queries.md` 验证台账。

---

## 6. `v2.6` 候选范围（待立项，须先经 Output-First 拍板）

以下方向均**尚未立项或获批**，仅在收集现场反馈并完成 §2 Output-First 评审与用户批准后启动：

- **主机与深层只读观测**：`server host`（本机 `/proc` 与 THP 观测）、`maint`/`vacuum bloat`（纯目录膨胀估算）、`sql temp`（累计与当前临时文件观测）、无暂停 `trace <pid>`（仅 `/proc` + 显式 `--perf`，严禁 `pstack`/`gdb`）。
- **只读取证归档**：`bundle --output <file.tar.gz>`（单连接串行采集、严格字段白名单脱敏、零 JS HTML、`0600` 原子落盘）。
- **目录与调度资产盘点**：`server users` / `server ext` / `server jobs`、`object invalid` / `object package` / `object proc`（按能力探测目录，不读密码散列与源码正文）。
- **多兼容模式验证评估**：基于现场反馈评估 PG 兼容模式矩阵验证投入。
- 上述候选方向的 2026-12-07 原始四态草案已完整归档至 [`docs/chronicle/2026-12-18.md`](chronicle/2026-12-18.md)，重新立项时可检索复核。
