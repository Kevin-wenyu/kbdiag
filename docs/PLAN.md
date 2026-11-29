# kbdiag 2.0 生产正式版重塑与打磨计划

状态: active | 创建日期: 2026-11-29 | 审查状态: 已通过 Codex 独立只读审查并获用户批准（Gate 0 通过）

> **本文职责**：指导 kbdiag 2.0 首个生产正式版（Git tag `v2.0.0`，避开旧 shell 版 `v1.0.0`）的架构审视、范围与安全预算、双版本能力识别、文档与代码绑定机制，以及 Gate 推进流程。

---

## 已确认决策（Gate 0，2026-11-29 用户批准）

- **D1（现有 22 条命令处置）**：**分风险保留**——Gate 1 立即收敛危险默认采集与危险 `next`（如 `top-objects`），致命健康摘要前置进 `check`，安全兼容的命令保留；2.0 正式版仍暴露的每条命令均须具备承诺平台的 V8/V9 兼容与降级证据，低价值命令在 Batch 5 决定精简或隐藏。
- **D2（一命令一实战卡落点）**：实战卡放在配套仓库 `kbdiag-docs`（升级现有中英命令页为 5 节实战卡）；本仓库保留单一可执行 SQL 源、构建生成 `probe_id`/变体/SQL hash 清单、`README.md` 索引、跨仓库配对检查和 `--debug`。
- **D3（版本与产品口径）**：统一叫 `kbdiag 2.0` / `v2.0.0`（不再并行称“1.0”，避免与已冻结的旧 shell 版 `v1.0.0` 混淆）。

---

## 1. 现状审视：保留与收敛

### 1.1 保留的架构底子（不推倒重来）
1. **单文件静态二进制 + 直连线协议**（Go + `pgx/v5`，直连 `/tmp/.s.KINGBASE.<port>`）。
2. **清晰的包边界**：`cmd`（参数解析与组装）调用 `conn`/`probe`/`scenario`/`report`，`facts` 为共享数据类型，`rule` 为纯函数不碰数据库，`scenario` 负责跨事实组合。不盲目合包，不造泛型 DSL。
3. **诚实契约**：区分 `ok` / `skipped` / `error` / `not_applicable` / `redacted`（权限遮蔽），绝不把没采到当 `OK`。
4. **只读基线与实采驱动测试**：默认 `default_transaction_read_only = on` + `lock_timeout = 500ms`，验证靠真实故障注入。

### 1.2 必须解决的生产级短板
1. **已发现的 3 个生产坑（Gate 1 立即收敛）**：
   - `top-objects` 默认对全库逐表调 `pg_total_relation_size` 加锁，且 `space.disk_full` 的 `next` 指向它；
   - `internal/probe/lock.go` 把集群级 `sys_locks.relation` 直接 join 当前库 `sys_class`，未判 `l.database`，多库 OID 重合会误标表名；
   - `internal/probe/inst.go` 用 loopback + 同名路径存在判本机磁盘，端口转发时可能读错机器磁盘。
2. **致命健康覆盖面断层**：缺少统一的 `check` 健康入口；`space`（含 WAL 盘）、`freeze`、`archive`、`license` 的廉价健康摘要必须前置进 `check`。
3. **单命令信息与交互偏克制**：以 `sessions` 为例，缺按互斥 `state` 与 `wait_event_type` 的双维汇总、缺 `backend_start`/`client_port`、文本未展 `state_age_s`、缺等锁会话阻塞关系与高频过滤（避开全局 `-U/--user`，用 `--session-user` 等明确参数）。
4. **缺少横切基建**：KES V8/V9 按真实能力的 SQL 变体层、覆盖建连/Identify/probe 的整命令总超时与 `signal.NotifyContext` 取消闭环（N-02）、`--debug` 脱敏 SQL 透视（N-06）。
5. **真实样板膨胀**：同一字段在 SQL/Scan/结构体/Columns/Row/文档多处手工维护；文档与代码 SQL 缺少同源校验。

---

## 2. 生产安全六条硬红线（可验收）

1. **有预算、可观测、可取消的低干扰**：单诊断连接、`default_transaction_read_only = on`、`lock_timeout = 500ms`、2.0 不含写操作；整命令总期限覆盖建连/Identify/能力探测/全 probe，配 `signal.NotifyContext` 与有界关闭窗口；`check` 不把多 probe 包进长事务；`sys_blocking_pids()` 只对实际等锁 PID 去重采边并在 Go 建图（限定节点/边/深度预算）。
2. **区分采集预算 / 显示上限 / 判定覆盖范围**：禁止把 `--limit` 盲目下推到判定 SQL；禁止默认扫业务表；采集截断或采样必须显式标不完整，未覆盖判定不得报 `OK`。
3. **默认零隐性全库加锁**：Gate 1 完成全部 22 条命令及 `next` 安全分级，收敛危险默认采集与 `next`，修正本机磁盘身份判定。
4. **按实际能力选 SQL 变体，不猜版本号**：Identify 记录完整 KES build、`server_version_num`、`database_mode`、架构、repmgr/扩展版本；按视图列/函数/参数存在性选明确变体（不在 `CASE` 中引用不存在的列）；未知能力安全降级；权限矩阵区分普通账号、`sys_monitor`、超级用户。
5. **敏感信息边界清晰**：区分 `redacted`（权限遮蔽）与隐私脱敏；`--debug` 默认只打 SQL 模板、`probe_id`、变体、耗时、行数、SQLSTATE；不承诺“绝对完整 SQL”（受 `track_activity_query_size` 限制）。
6. **跨库锁对象身份正确**：扩阻塞树前先修 `sys_locks` 跨库 `relation` OID，且不把多个 2PC 的 `pid=0` 误并成同一阻塞者。

---

## 3. 分批推进范围

| 批次 | 命令范围 | 目标 |
|---|---|---|
| **Batch 0（Gate 1）** | `barn` 摸底 + 能力识别 + N-02 总超时/取消 + `--debug` + 3 个生产坑收敛 + **`sessions` 薄切片样板** | 用 `sessions` 跑通“能力变体 + 总超时 + `--debug` + 单一 SQL 源清单 + 实战卡样板”，同时消除已知危险路径 |
| **Batch 1** | `status` + **`check`（最小骨架 + 核心致命域）** | `check` 直接组合核心健康规则（连接、主备/repmgr 同步降级、槽、磁盘/WAL 盘、`freeze`、`archive`、`license`、长事务/锁），明确列出覆盖/缺失域 |
| **Batch 2** | `sessions`、`txn`、`waits` | 共用 `sys_stat_activity`：双维汇总、补全字段、等锁 PID 采阻塞边、高频过滤（明确作用于展示还是判定） |
| **Batch 3** | `locks`（`--tree` + DDL 识别）、`session <pid>` | 修跨库 OID 与 2PC 身份，建防环有界阻塞树，标注采样时刻 |
| **Batch 4** | `repl`、`slots`、`cluster` | 理清边界不重复报警，验证 V8/V9 主备与 repmgr 差异 |
| **Batch 5** | 其余已暴露命令（`space`、`freeze`、`vacuum`、`archive`、`top`、`table`、`params`、`license`、`wal`、`progress`、`checkpoint`、`seq`、`top-objects`） | 凡 2.0 仍暴露命令均具备 V8/V9 兼容/降级/安全证据；评估合并或隐藏低价值命令；JSON 列追加收口 |
| **暂缓（2.1+）** | `kill`、`kwr`/`ksh`、`log`、`host`、`bloat`、`diagnose` 全量连环、AI 导出薄层（默认不含原始 query/archive_command/conninfo） | 2.0 生产稳跑后再排 |

---

## 4. 文档与代码强绑定（防漂移）

1. **单一 SQL 源**：执行 SQL 与实战卡 SQL 来自同一代码常量/嵌入资产。
2. **构建清单与 CI 校验**：构建生成 `probe_id + 变体 + SQL hash` 清单；CI 校验命令/flag/help、SQL hash、`next` 目标与成本、示例 JSON 契约。
3. **跨仓库配对**：实战卡落在 `kbdiag-docs`（5 节：什么时候敲 / 高频用法 / 背后 SQL 与生产成本 / 代表样例与验证矩阵 / 下一步），以 **代码 commit + SQL hash + 完整 KES build + 角色/权限/模式 + 实跑日期** 绑定证据。

---

## 5. Gate 流程与多 Agent 自治 Loop

### 5.1 四个把控 Gate
- **Gate 0（已通过）**：总方案与 D1/D2/D3 确认，文档精简完成。
- **Gate 1（进行中）**：拉起 `barn`（`kes8`+`kes9`）摸底 → 收敛 3 个生产坑 → 以 `sessions` 薄切片跑通基建与第一份实战卡样板 → **用户一次完整批准样板标准**。
- **Gate 2**：按 Batch 1→5 推进，每批经异构 Agent 审查 + `barn` 双集群实测 → **用户按实战卡抽验确认**（新增权限/重 SQL/破坏性契约变更单独前置确认）。
- **Gate 3**：全量双集群回归 + 跨仓库 SQL hash 配对检查 + 异构总审 → **用户批准打 `v2.0.0` 并发布手册**。

### 5.2 多 Agent 分工、额度切换与 Loop
本机可用：`codex`、`copilot`、`grok` + 主控协调者。

- **分工**：主控（总方案/Gate/`barn` 实测汇总/合并/`chronicle/`）；Codex（核心代码实现 + 深度 SQL/安全对抗审查）；Copilot（并行命令切片、L1/L2 单测、`kbdiag-docs` 实战卡）；Grok（KES V8/V9 文档调研、第二视角审查、边界用例）。写手走隔离 worktree 或不同仓库，只读审查共享工作区。
- **额度耗尽降级链**：编码/审查 `codex → copilot → grok → 主控`；文档/调研 `copilot / grok → codex → 主控`。切换前将已完成 diff、测试结果和剩余项落盘 `chronicle/` 与交接 spec，从检查点无损续跑。
- **Gate 内 Loop**：`拆任务 → 实现/写卡 → go test + barn 双集群实测 → 异构只读审查 → 回炉修复（最多 3 轮）→ 全绿并写 chronicle`。只在到达 Gate 验收、遇到前提变化/阻塞（含全员额度耗尽）、或需推远程/打 tag 时停下来找用户。
