# kbdiag 2.0 查询与验证状态总表

状态: active | 最后核对: 2026-11-29（Gate 2 命令树与本地实现完成；实库证据状态见下表）

**职责**：统一记录所有命令的 `probe_id`、依赖开关、采集策略与风险级别、以及在 `barn` 双版本集群（`kes8`: `V008R006C009B0014`；`kes9`: `V009R002C016`）上的真实证据状态。

> 状态口径：`passed`（已在新环境实跑通过并有证据） / `smoke_ok`（仅主库或备库空闲冒烟跑通，尚未完成故障注入与三权限矩阵） / `L1/L2_only`（2c4g 无法安全造出，仅靠单测/golden 覆盖） / `not_run`（尚未实测） / `not_applicable`（该角色或版本不适用）。

## 0. 当前 CLI 路由（Gate 2 已完成）

当前可见的 12 个诊断顶层命令为：`status`、`session [pid]`、`lock [pid]`、`txn`、`sql`、`obj`、`space`、`wal`、`maint`、`ha`、`inst`、`check`。`session` 下有 `waits`/`progress`，`lock` 支持 `--tree`/`--table`，`sql` 下有 `top`/`show --id=<signed-int64>`，其中 `sql show` 用 `--sql-user`/`--sql-db` 而不是全局 `-U`/`-d`；`obj` 下有 `summary`/`table [name]`/`index [name]`/`seq`，对象范围支持重复 `--schema` 或 `--all-schemas`（互斥）；`wal` 下有 `archive`/`checkpoint`，`maint` 下有 `vacuum`/`freeze`，`ha` 下有 `repl`/`slots`/`cluster`，`inst` 下有 `params`/`license`；`check --html <file>` 写静态巡检报告，原始 SQL 仅通过 `--html-raw-sql` 显式包含。

本文件矩阵中的历史扁平命令名是 probe / evidence 的功能索引，不代表它们仍是可见的顶层 CLI；扁平兼容入口为隐藏 wrapper。

---

## 1. 现有命令与双版本验证矩阵

| 命令 | probe_id | 依赖开关 / 权限 | 备库行为 | 采集风险与预算 | KES V8 (`kes8`) | KES V9 (`kes9`) |
|---|---|---|---|---|---|---|
| `status` | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk` | 本机磁盘仅 Unix socket（已修 loopback 误判） | `inst.upstream` 仅备库有效 | 低（轻量视图 + 本地 statfs） | `smoke_ok`（主备，待三权限） | `smoke_ok`（主备，待三权限） |
| `check` | `inst.info`、`license.info`、`space.disk`、`space.wal`、`inst.downstreams`、`inst.upstream`、`repl.sync`、`repl.replay`、`slot.list`、`archive.status`、`archive.ready`、`freeze.databases`、`freeze.limits`、`lock.list`、`session.activity`、`txn.prepared`；`check.domains` 为派生矩阵 | 复用各域权限；disk 域仅 Unix socket，远程两个输入均 not_applicable / 域 UNKNOWN | sync / 2PC 不适用不算缺失 | 固定白名单，按致命优先顺序串行单次采集；复用 inst.info 与 downstreams；总预算耗尽后不启动后续 probe；无整套长事务 | `not_run`（本批 L1/L2 通过，待实库） | `not_run`（本批 L1/L2 通过，待实库） |
| `sessions` | `session.activity` (+ 按需有界采边) | `track_activities`；别人 SQL 需 `sys_monitor` | 正常 | 低（采边上限 50 PID） | `passed`（主库 13 会话实操；待备库与三权限） | `smoke_ok`（主库，待非空 `queryid` 与三权限） |
| `session <pid>` | `session.activity`、`lock.list` | 同 `sessions` | 正常 | 低（跨库锁 OID 已修） | `not_run`（待 Batch 1） | `not_run`（待 Batch 1） |
| `locks` | `lock.list` | `wait_s` 需 `sys_monitor` | 正常 | 低（跨库 OID 已修；V9 用 `waitstart`） | `smoke_ok`（主备，待多库锁注入） | `smoke_ok`（主备，待 `waitstart` 注入） |
| `txn` | `session.activity`、`txn.prepared` | — | `txn.prepared` `not_applicable` | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `waits` | `wait.summary` | `track_activities`；需 `sys_monitor` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `slots` | `slot.list` | — | 按 `sys_last_wal_replay_lsn()` 算 | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `repl` | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | — | 自动切换备库视角 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `cluster` | `cluster.nodes`、`cluster.events`、`inst.downstreams`、`cluster.sync` | `esrep` 权限 + 主库本机 `repmgr.conf` | `detached`/`sync` 仅主库判 | 低（无 repmgrd 主库识别待 Batch 3 修） | `smoke_ok`（备库 OK；主库无 repmgrd UNKNOWN） | `smoke_ok`（备库 OK；主库无 repmgrd UNKNOWN） |
| `space` | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | `sys_ls_waldir` 需高权限；盘仅 Unix socket | 正常 | 低（`disk_full` 仅 `L1/L2_only`） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `freeze` | `freeze.databases`、`freeze.tables`、`freeze.limits` | — | 正常（VACUUM 在主库跑） | 低（V9 64位已降级跳过 PG12 停止线） | `smoke_ok`（主备；停止线 `L1/L2_only`） | `smoke_ok`（主备；64位停止线 `L1/L2_only`） |
| `vacuum` | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | `track_counts`、`autovacuum` | 表与进度 `not_applicable` | 中（随表数线性） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `archive` | `archive.status`、`archive.ready` | `archive_mode`；`ready` 需目录权限 | `archive_mode=on` 不判 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `params` | `params.changed` | 超级用户参数与来源文件需高权限 | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `top-objects`（隐藏兼容入口） | `object.tables`、`object.indexes` | — | 正常 | 低（**默认已改为无表锁 `relpages` 估算**；`--exact` 每个列表最多对 50 个估算候选执行精确大小函数） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `table <t>` | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | `track_counts` | `table.stats` `not_applicable` | 低（单表大小与元数据已拆 probe） | `not_run`（待 Batch 4） | `not_run`（待 Batch 4） |
| `top` | `sql.top` | `sys_stat_statements` 扩展与 `track` | 正常 | 低 | `smoke_ok`（`track=none` skipped 支） | `smoke_ok`（`track=none` skipped 支） |
| `progress` | `progress.list`、`progress.checkpoint` | 别人进度需 `sys_monitor` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `checkpoint` | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | — | restartpoint 视角 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `wal` | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 同 `space`/`archive` | 回放位置 | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `seq` | `seq.list` | 序列 SELECT/USAGE 权限 | 不判定 | 中（随序列数线性） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `license` | `license.info` | PUBLIC 可调 | 主备均判 | 低（告警/过期 `L1/L2_only`） | `smoke_ok`（85天 OK） | `smoke_ok`（175天 OK） |

---

## 2. 后续版本（与 `docs/PLAN.md` 冻结线对齐）

- **2.0 Gate 2 已完成**：命令树与 `check --html` 已实现；Gate 3 双集群回归、证据矩阵核对与异构总审仍是发布前验收门槛。
- **2.1 延后**：`profile 10s`（采样估计）、`/proc` 融合与 `host`/`pgkernel` 风格内核检查、`triage`、深度索引根因分析（膨胀/冗余/缺索引/自动 `EXPLAIN` 评估）。
- **2.2 延后**：`trace <pid>`（仅无暂停 `perf`/eBPF/`wchan`，不含 `pstack`/`gdb`）、KWR/KSH 事后取证、`bundle` 脱敏取证包。

---

## 3. SQL 引入四关（所有新增或修改的 SQL 必须遵守）

1. **KES 语义适配**：`sys_` 视图优先、Oracle 模式下空串/`||`/`greatest`/`least` 用 `CASE`、interval 用 `extract(epoch ...)`、时间用 `now()`、xid 用 `::text` 兼容 4/8 字节。
2. **能力存在性核对**：按目标 KES 构建实际视图列、函数签名与参数存在性选 SQL 变体，不凭 PG 版本号猜测。
3. **双环境实跑**：在 `barn` 的 `kes8-node1/2` 和 `kes9-node1/2` 通过可注入生产场景与三档权限矩阵，不可注入分支诚实标 `L1/L2_only`。
4. **单一源与透明输出**：SQL 只维护在代码常量/嵌入资产中，构建生成 `probe_id + 变体 + SQL hash` 清单供 `kbdiag-docs` 实战卡绑定，并通过 `--debug` 透明输出。
