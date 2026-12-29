---
title: "探针矩阵与 SQL 四关"
description: "核心 probe_id 分域索引、三档权限降级边界与新增/修改 SQL 必过四关（锚定 docs/queries.md）。"
weight: 30
---

> 锚定数据源：`docs/queries.md`。新增、修改 SQL 或调整权限降级逻辑前先核对本页。

## 1. SQL 引入四关（所有新增/修改 SQL 必过）

1. **KES 语义适配**：`sys_` 视图优先；Oracle 模式下空串/`||`/`greatest`/`least` 用 `CASE`；`interval` 用 `extract(epoch ...)`；时间用 `now()`；xid 用 `::text` 兼容 4/8 字节；`LIKE` 模式转义字面量下划线（`escape '\'`）。
2. **能力存在性核对**：按目标 KES 构建实际视图列（如 `sys_attribute` 探测 `wal_status`、`waitstart`）、函数签名与参数存在性选 SQL 变体，不凭 PG 版本号猜测。
3. **双环境实跑**：在 `barn` 四节点（`kes8-node1/2` + `kes9-node1/2`）通过可注入场景与三档权限矩阵；无法安全造出的停止线分支（如 `space.disk_full`、`freeze` 2^31 停写线、真实授权过期）诚实标 `L1/L2_only`。
4. **单一源与透明输出**：SQL 只维护在代码常量/嵌入资产中，`--debug` 仅输出 `probe_id + variant + SQL hash + 耗时 + 行数 + SQLSTATE`（绝不输出密码、DSN、绑定参数或结果行）。

## 2. 分域探针与数据源速查

| 诊断域 | 核心 `probe_id` | 主要数据源与权限降级要点 |
|---|---|---|
| **总入口** | `inst.identity`、`inst.info`、`inst.databases`、`inst.disk`、`status.wal_disk`、`status.lock_wait`、`check.domains` | `check` 串行单次采集 17 项证据派生 10 域矩阵（`recovery: unverified`）；磁盘仅本机 Unix socket 有效，远程标 `not_applicable`；`status` 不扫描 WAL/归档目录 |
| **会话与锁** | `session.activity`、`wait.summary`、`lock.list`、`progress.list`、`progress.checkpoint` | 受 `track_activities` 与 `sys_monitor` 影响；`lock.list` 最多为 50 等待 PID 采边（5000 行预算）；V9R2 非空 `waitstart` 精确计时，否则按 `state_change` 给上界估计 |
| **事务与视界** | `txn.long`、`txn.prepared`、`txn.feedback`、`txn.horizon`、`txn.horizon_holders`、`txn.target` | 备库 `txn.prepared` 标 `not_applicable`；`repmgr` 带槽拓扑下 `sys_stat_replication.backend_xmin` 为 `NULL`（反馈在物理槽 `xmin`） |
| **工作负载** | `sql.top`、`sql.show`、`sql.show.active`、`profile.window`、`profile.db_delta`、`profile.waits` | 依赖 `sys_stat_statements`（`track=none` 但有历史行时照读）；`status sample`/`profile` 为 1s–60s 有界增量窗口，计数重置后不推算增量 |
| **空间与对象** | `space.disk`、`space.wal`、`space.tablespaces`、`obj.summary`、`obj.tables`、`obj.indexes`、`obj.index.detail`、`obj.partition.*`、`table.*`、`seq.list` | 列表默认纯目录估算（不逐表加锁）；显式 `--exact` 受 `lock_timeout=500ms` 与 `--exact-budget=20` 约束；`object partition` 严格分 root/branch/leaf 零重复计容 |
| **维护** | `vacuum.tables`、`vacuum.progress`、`vacuum.settings`、`freeze.databases`、`freeze.tables`、`freeze.limits`、`maint.scope` | 备库 `vacuum.tables`/`vacuum.progress` 标 `not_applicable`；`maint` 默认仅 `public` 表，`maint freeze` 默认全 schema，均不缩小库龄范围 |
| **WAL 与归档** | `wal.position`、`archive.status`、`archive.ready`、`checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | `sys_ls_waldir()`/`sys_ls_archive_statusdir()` 遇 `42501` 标 `skipped`；备库仅 `archive_mode=always` 判归档；`wal retention` 槽跨度与归档积压禁止相加 |
| **复制与实例** | `inst.downstreams`、`inst.upstream`、`repl.downstreams`、`repl.sync`、`repl.replay`、`slot.list`、`slot.detail`、`cluster.*`、`params.changed`、`license.info` | `ha cluster` 默认连 `esrep` 库，主库本机读 `repmgr.conf`；`params` 受限配置需超管或 `sys_read_all_settings` |

## 3. 三档权限验证矩阵口径

- **普通非监控账号**：矩阵中 `kbdiag_lab_order`（具实验业务表 DML 权限），注入中 `kbdiag_inj_ro`（专用只读 `default_transaction_read_only=on`）。
- **监控账号**：`kbdiag_lab_mon` / `kbdiag_inj_monitor`（授予 `sys_monitor`）。
- **特权账号**：`system`。
- 完整逐命令 V8/V9R2 验证状态明细以 `docs/queries.md §1` 与 `e2e/matrix/cases.json`（175 用例）为准。
