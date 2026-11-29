# kbdiag 2.0 查询与验证状态总表

状态: active | 最后核对: 2026-11-29

**职责**：统一记录所有命令的 `probe_id`、依赖开关、生产风险级别、备库行为，以及在 KES V8 / V9 双环境上的验证状态。详细实现与实跑 SQL 以代码源为准，面向 DBA 的操作说明见 `kbdiag-docs` 实战卡。

> 风险级别说明：`低` = 仅读内存/轻量系统视图，无对象表锁；`中` = 读目录/统计视图，大库需关注预算；`高（待收敛）` = 含全库逐对象加锁函数或已知正确性隐患，Gate 1 须优先修复。

---

## 1. 现有命令与验证矩阵

| 命令 | probe_id | 依赖开关 / 权限 | 备库行为 | 风险级别 | KES V8 (`kes8`) | KES V9 (`kes9`) |
|---|---|---|---|---|---|---|
| `status` | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk` | 本机磁盘需本地运行 | `inst.upstream` 仅备库有效 | 中（loopback 磁盘待修） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `sessions` | `session.activity` | `track_activities`；别人 SQL 需 `sys_monitor` | 正常 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `session <pid>` | `session.activity`、`lock.list` | 同 `sessions` | 正常 | 中（跨库锁 OID 待修） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `locks` | `lock.list` | `wait_s` 需 `sys_monitor` | 正常 | 中（跨库锁 OID 待修） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `txn` | `session.activity`、`txn.prepared` | — | `txn.prepared` 为 `not_applicable` | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `waits` | `wait.summary` | `track_activities`；需 `sys_monitor` | 正常 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `slots` | `slot.list` | — | 按 `sys_last_wal_replay_lsn()` 算 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `repl` | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | — | 自动切换备库视角 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `cluster` | `cluster.nodes`、`cluster.events`、`inst.downstreams`、`cluster.sync` | `esrep` 权限 + 主库本机 `repmgr.conf` | `cluster.detached`/`sync` 仅主库判 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `space` | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | `sys_ls_waldir` 需超级用户/授权 | 正常（远程读不到盘 UNKNOWN） | 中（`next` 指 `top-objects` 待修） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `freeze` | `freeze.databases`、`freeze.tables`、`freeze.limits` | — | 正常（VACUUM 在主库跑） | 低（停止线需 V9 实证） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `vacuum` | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | `track_counts`、`autovacuum` | 表与进度 `not_applicable` | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `archive` | `archive.status`、`archive.ready` | `archive_mode`；`archive.ready` 需目录权限 | `archive_mode=on` 不判 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `params` | `params.changed` | 超级用户参数与来源文件需高权限 | 正常 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `top-objects` | `object.tables`、`object.indexes` | — | 正常 | **高（全库逐表加锁，Gate 1 立即收敛）** | 旧 Lima 已测，待收敛 | 待测 |
| `table <t>` | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | `track_counts` | `table.stats` 为 `not_applicable` | 低（大小与元数据已拆 probe） | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `top` | `sql.top` | `sys_stat_statements` 扩展与 `track` | 正常 | 低 | 旧 Lima 仅测 skipped 支 | 待测 |
| `progress` | `progress.list`、`progress.checkpoint` | 别人进度需 `sys_monitor` | 正常 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `checkpoint` | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | — | restartpoint 视角 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `wal` | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 同 `space`/`archive` | 回放位置 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `seq` | `seq.list` | 序列 SELECT/USAGE 权限 | 不判定 | 低 | 旧 Lima 已测，待 `barn` 复测 | 待测 |
| `license` | `license.info` | PUBLIC 可调 | 主备均判 | 低（告警/过期仅 L1/L2） | 旧 Lima 已测 OK 支 | 待测 |

---

## 2. 计划新增与暂缓

- **2.0 正式版新增（见 `docs/PLAN.md`）**：
  - `check`：一键健康总览（直接组合连接、主备/repmgr 同步降级、槽、磁盘/WAL 盘、`freeze`、`archive`、`license`、长事务/锁，显式列出覆盖/缺失域）。
  - `locks --tree`：防环、有界多级阻塞树与 DDL 阻塞识别。
- **2.1+ 暂缓**：`kill`、`kwr`/`ksh`、`log`、`host`（`/proc`）、`bloat`、`indexes --unused|--dup`、`top --interval`、`diagnose` 全量连环。

---

## 3. SQL 引入四关（所有新增或修改的 SQL 必须遵守）

1. **KES 语义适配**：`sys_` 视图优先、Oracle 模式下空串/`||`/`greatest`/`least` 用 `CASE`、interval 用 `extract(epoch ...)`、时间用 `now()`。
2. **能力存在性核对**：按目标 KES 构建实际视图列、函数签名与参数存在性选 SQL 变体，不凭 PG 版本号猜测。
3. **双环境实跑**：在 `barn` 的 `kes8-node1/2` 和 `kes9-node1/2`（含主备、普通账号/`sys_monitor`/超级用户）通过 L3/L4/L5 实测。
4. **单一源记录**：SQL 只维护在代码常量/嵌入资产中，构建生成 `probe_id + 变体 + SQL hash` 清单供 `kbdiag-docs` 实战卡绑定。
