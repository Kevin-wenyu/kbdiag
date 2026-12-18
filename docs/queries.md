# kbdiag 2.0 查询与验证状态总表

状态: active | v2.5 文档核对 2026-12-18。2026-12-16 的 320/320 是历史执行结果。`e2e/matrix/cases.json` 目前定义 175 个用例。主机用例与按目标版本、节点展开的执行次数分别统计，实际执行数以对应提交的矩阵报告为准。

**职责**：记录 probe_id、数据源、权限、风险与验证状态。主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。

> 状态口径：`passed`（在真实 V8/V9R2 集群注入或 MECE 实测通过并有证据） / `smoke_ok`（仅主库或备库常规运行通过） / `L1/L2_only`（2c4g 无法安全造出，仅靠单测/golden 覆盖） / `not_run`（尚未实测） / `not_applicable`（该角色或版本不适用）。

## 0. 当前 CLI 路由（6 个帮助分组，与 `README.md` / `cli-manifest.json` 同步）

当前规范 CLI 有 12 个可见诊断顶层命令，分为 6 组：

| 命令 | 入口与选项 | 帮助分组 |
|---|---|---|
| `status` | `sample; --duration` | 总入口 |
| `check` | `--html <file>; --html-raw-sql` | 总入口 |
| `session` | `[pid]; waits; progress; alias sessions` | 运行与并发 |
| `lock` | `[pid]; --tree; --table; alias locks` | 运行与并发 |
| `txn` | `--xid=<id>; --gid=<gid>; --limit` | 运行与并发 |
| `sql` | `top; show [signed-int64] / --id=<signed-int64>; --by; --limit; --sql-db; --sql-user` | 工作负载 |
| `space` | `db [name]; tablespace [name]` | 存储、对象与维护 |
| `object` | `summary; table [name] (--catalog-only); partition [name] (--tree/--bounds/--group-by); index [name]; seq [name]; --schema; --all-schemas; --by; --limit; --exact; --exact-budget; --partitioned; --unused; --invalid` | 存储、对象与维护 |
| `maint` | `summary; vacuum; freeze; --schema; --all-schemas` | 存储、对象与维护 |
| `wal` | `archive; checkpoint; retention` | 持久化与刷盘 |
| `ha` | `summary; repl; slots [name]; cluster (default database: esrep)` | 复制与实例 |
| `server` | `params [--name]; license` | 复制与实例 |

对象与维护（`object`、`maint vacuum`/`maint freeze`）支持可重复的 `--schema`；与 `--all-schemas` 互斥。带 schema 的目标必须在所选范围内。默认低锁目录估算；`object partition` 与 `object table --catalog-only` 保持低锁目录，支持 `--exact` 的盘点路径按预算测量大小。具名表默认测量大小，可能触碰用户对象锁。

公开别名包括 `sessions`、`locks`、`trx`、`obj`、`object tables`、`object partitions`、`object part`、`object indexes`、`object sequence` 和 `ha replication`。完整参数、默认值见 [CLI 参考](../site/content/docs/cli-reference.zh.md)。

兼容：`inst params/license`、`profile`（`status sample`）、`progress`、`vacuum`、`freeze`、`checkpoint`、`repl`、`slots`、`cluster` 以及历史扁平入口 `top`、`top-objects`、`archive`、`params`、`license`、`waits`、`table`、`seq` 继续可用，兼容命令不显示在帮助中。
JSON 的 `Report.Command`、probe_id、finding.id 与 evidence 契约保持兼容。

---

## 1. 现有命令与双版本验证矩阵

| 命令 | probe_id | 依赖开关 / 权限 | 备库行为 | 采集风险与预算 | KES V8 (`kes8`) | KES V9R2 (`kes9`) |
|---|---|---|---|---|---|---|
| `status` | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk`、`license.info`、`repl.replay`、`wait.summary`、`repl.downstreams` | 活动分布复用 `wait.summary`（排除自身，受 `track_activities` 与权限约束）；本机磁盘仅 Unix socket（已修 loopback 误判） | `inst.upstream` 仅备库有效 | 低（仅系统目录 `AccessShareLock` + 本地 statfs；`pg_database_size` 扫描库目录，不逐表加锁；库大小后置且受预算约束） | `passed`（四节点含普通账号 TCP `status` 实跑通过） | `passed`（四节点含普通账号 TCP `status` 实跑通过） |
| `status`（v2.5 增量） | `wait.summary` 元数据、`status.lock_wait`、`status.wal_disk`、`repl.sync`、`slot.list`、`archive.status` | 最老可见客户端事务复用活动快照；仅有活跃客户端锁等待且支持 `waitstart` 时按 PID 聚合 `sys_locks`；独立 WAL 盘仅本机 statfs | 备库仅 `archive_mode=always` 判归档 | 低，复用目录与统计视图；不查 `archive.ready`，不遍历 WAL 文件；归档命令判定后输出 null | 主备 system / kbdiag_ro 实跑，均识别 archive.noop。无 waitstart 能力 | 主备两账号实跑，主库时钟异常且授权过期。waitstart SQL 空样本通过，未注入真实等待 |
| `check` | `inst.info`、`license.info`、`space.disk`、`space.wal`、`inst.downstreams`、`inst.upstream`、`repl.sync`、`repl.replay`、`slot.list`、`archive.status`、`archive.ready`、`freeze.databases`、`freeze.limits`、`lock.list`、`session.activity`、`txn.prepared`、`obj.indexes`；`check.domains` 为派生矩阵 | 复用各域权限；disk 域仅 Unix socket，远程两个输入均 not_applicable / 域 UNKNOWN | sync / 2PC 不适用不算缺失 | 固定白名单，按致命优先顺序串行单次采集；复用 inst.info 与 downstreams；总预算耗尽后不启动后续 probe；无整套长事务 | `passed`（连接耗尽 FAIL+缺失域、预算/取消零残留、三权限矩阵） | `passed`（连接耗尽 FAIL+缺失域、预算/取消零残留、三权限矩阵） |
| `session`（兼容 `sessions`） | `session.activity` (+ 按需有界采边) | `track_activities`；跨用户活动可见性取决于权限（如 `sys_monitor`） | 正常 | 低（采边上限 50 PID） | `passed`（主库并发筛选 + `kbdiag-lab` 全量矩阵通过） | `passed`（主备实跑与 MECE 矩阵通过） |
| `session <pid>` | `session.activity`、`lock.list` | 同 `session` | 正常 | 低（跨库锁 OID 已修；优先采目标 PID 阻塞边） | `passed`（四节点超 50 等待 PID 定点钻取实跑通过） | `passed`（四节点超 50 等待 PID 定点钻取实跑通过） |
| `lock`（兼容 `locks`） | `lock.list` | V8 `wait_s` 需 `sys_monitor`；V9R2 可读 `waitstart` | 正常 | 低（跨库 OID 已修；复用活动视图关联采集持锁者上下文，遮蔽时事务年龄为空。V9R2 非空 `waitstart` 精确计时，否则与 V8 一样按 `state_change` 估算上界；5000 行 / 50 等待 PID 预算，超限标 `blocked_by` redacted/UNKNOWN） | `passed`（主库多库 OID 诱饵 + 四节点 55 等待者/定点钻取） | `passed`（主库多库 OID 诱饵 + 四节点 55 等待者/`waitstart`） |
| `txn` | `txn.feedback`、`txn.horizon`、`txn.horizon_holders`、`slot.list`、`txn.long`、`txn.prepared`、`txn.target`、`session.activity`、`lock.list` | `--xid`/`--gid` 参数前置校验 | `txn.prepared` `not_applicable` | 低（64位 xid 已兼容） | `passed`（V8 主备 + Chain 2/3 实测通过） | `passed`（V9R2 主备 + Chain 2/3 实测通过） |
| `session waits`（兼容 `waits`） | `wait.summary` | `track_activities`；普通账号可见部分活动，`sys_monitor` 可扩大范围 | 正常 | 低 | `passed`（MECE 矩阵主备通过） | `passed`（MECE 矩阵主备通过） |
| `slots` | `slot.list`、`slot.detail` | 非监控只读可查元数据 | 按 `sys_last_wal_replay_lsn()` 算 | 低（64位 xid 已兼容；`sys_attribute` 探测 `wal_status`） | `passed`（V8 主备 + Chain 3 实测通过） | `passed`（V9R2 主备 + Chain 3 实测通过） |
| `repl` | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | `inst.upstream.received_tli` 为末列，取自 `sys_stat_wal_receiver.received_tli`，表示接收端最后收到的 WAL 时间线。NULL 保留为未知，无接收进程时允许零行。新增列未单独复测真机 | 自动切换备库视角 | 低 | `passed`（主备矩阵通过） | `passed`（主备矩阵通过） |
| `cluster` | `cluster.nodes`、`cluster.events`、`inst.downstreams`、`cluster.sync` | `esrep` 权限 + 主库本机 `repmgr.conf`（仅 Unix socket） | `detached`/`sync` 仅主库判 | 低（已支持无 repmgrd 主库识别及 TCP 回路隔离） | `smoke_ok`（主备实跑通过） | `smoke_ok`（主备实跑通过） |
| `space` | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | `sys_ls_waldir()` 按执行权限降级，库和表空间大小取决于下方权限条件；盘仅 Unix socket | 正常 | 低（仅系统目录 `AccessShareLock`；`pg_database_size` / `pg_tablespace_size` 扫描目录，不逐表加锁；目录扫描仍有 I/O 成本，受采集预算约束；`disk_full` 仅 `L1/L2_only`） | `passed`（主机与临时空间实跑通过） | `passed`（主机与临时空间实跑通过） |
| `freeze` | `freeze.databases`、`freeze.tables`、`freeze.limits` | — | 正常（VACUUM 在主库跑） | 低（V9R2 64位已降级跳过 PG12 停止线；缺表探测并入 Verdict） | `smoke_ok`（主备；停止线 `L1/L2_only`） | `smoke_ok`（主备；64位停止线 `L1/L2_only`） |
| `vacuum` | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | `track_counts`、`autovacuum` | 表与进度 `not_applicable` | 中（随表数线性；默认排除内置 `sys_hm`/`kdb_schedule`） | `passed`（`kbdiag-lab` 死元组注入实测通过） | `passed`（`kbdiag-lab` 死元组注入实测通过） |
| `wal archive`（兼容 `archive`） | `archive.status`、`archive.ready` | `archive_mode`；`ready` 需目录权限 | `archive_mode=on` 不判 | 低（`ready` 权限缺失并入 Verdict） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `server params`（兼容 `params`） | `params.changed` | 受限设置及来源文件检查超级用户或 `sys_read_all_settings` / `pg_read_all_settings` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `object`（兼容 `obj`） | `obj.summary`、`obj.tables`、`obj.indexes`（`object` 本身仅采 `obj.summary`） | — | 正常 | 低（默认目录估算，仅系统目录 `AccessShareLock`，排除 `sys_hm`/`kdb_schedule`；显式 `--exact` 的 `pg_table_size` / `pg_relation_size` 触碰用户对象 `AccessShareLock`，受 `lock_timeout=500ms` 与 `--exact-budget=20` 默认预算约束） | `passed`（四节点估算/`--exact`/三权限/Chain 4 实测通过） | `passed`（四节点估算/`--exact`/三权限/Chain 4 实测通过） |
| `top-objects`（兼容入口） | `object.tables`、`object.indexes` | — | 正常 | 默认目录估算，仅系统目录 `AccessShareLock`；显式 `--exact` 用 `pg_*_size` 触碰用户对象 `AccessShareLock`，受 `lock_timeout=500ms` 约束；每类最多测量估算最大的 50 个候选，与显示 `--limit` 分离 | `not_run`（本次仅核对代码；不沿用 `object` 验证结论） | `not_run`（本次仅核对代码；不沿用 `object` 验证结论） |
| `object table <t>`（兼容 `table <t>`） | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | `track_counts` | `table.stats` `not_applicable` | 单对象查询：元数据仅系统目录 `AccessShareLock`；`table.size` 的 `pg_*_size` 与 `table.indexes` 的 `pg_get_indexdef` / 按需 `pg_relation_size` 触碰用户对象 `AccessShareLock`，受 `lock_timeout=500ms` 约束；传目标名时拒收列表参数，退出码 `64` | `passed`（主库实测通过） | `passed`（主库实测通过） |
| `sql`（兼容 `top`） | `sql.top`、`sql.show`、`sql.show.active` | `sys_stat_statements` 扩展与 `track` | 正常 | 低（含 `sql show`、`sql top -> show -> PID` 及三权限矩阵） | `passed`（主库统计链路、`track=none`、三权限矩阵） | `passed`（主库统计链路、`track=none`、三权限矩阵） |
| `profile` | `profile.window`、`profile.db_delta`、`profile.waits` | `track_counts`、`track_activities`；`track_io_timing` 影响 I/O 计时；别人会话受监控权限遮蔽 | WAL 改用回放 LSN；计数与等待样本为节点本地视角 | 低（统计视图与系统目录 `AccessShareLock`，不逐表加锁；默认 10s、范围 1s..60s，每 1s 串行采样；受总超时与取消约束，缺采样保留部分事实并降级） | `passed`（2026-12-06 四节点 226/226 矩阵，见当日 chronicle） | `passed`（2026-12-06 四节点 226/226 矩阵，见当日 chronicle） |
| `progress` | `progress.list`、`progress.checkpoint` | 别人进度需 `sys_monitor` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `checkpoint` | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | `sys_stat_bgwriter`、`sys_control_checkpoint()`（需执行权限）、`sys_settings` | restartpoint 视角 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `wal` | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 同 `space`/`wal archive` | 回放位置 | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `object seq`（兼容 `seq`） | `seq.list` | `has_sequence_privilege` 检查 SELECT 或 USAGE，只读优先 SELECT | 不判定 | 中（随序列数线性） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `server license`（兼容 `license`） | `license.info` | 实测构建 PUBLIC 可调用 `get_license_validdays()`、`get_license_info()` | 主备均判 | 低（告警/过期 `L1/L2_only`） | `smoke_ok`（85天 OK） | `smoke_ok`（175天 OK） |

---

### 最小权限与取证范围

先用专用只读登录账号，确认目标库的 `CONNECT` 权限。`kbdiag_ro` 只是示例账号名。先看 `redacted[]` 和跳过的探针，再按需要申请额外权限。

- 查看他人活动可评估 `sys_monitor`。查看受限参数时核对实例是否提供 `sys_read_all_settings` 或 `pg_read_all_settings`。
- 仅对必要序列申请 `SELECT`。使用 repmgr 时核对元数据库、schema 及 `repmgr.nodes`、`repmgr.events` 的读取权限。
- 分别核对 `sys_ls_waldir()` 和 `sys_ls_archive_statusdir()` 的执行权限。无需目录证据时可接受部分覆盖。

不建议授予 `SUPERUSER` 或写权限。本清单用于权限核对，本次未重跑授权前后真机对照。

| 证据 | 实际来源与降级条件 |
|---|---|
| 身份和容量 | `inst.identity` 从 Identify 派生 `full_version`、`server_version_num`、`database_mode`、`role`。`sys_database` 只有在 `has_database_privilege(oid, 'CONNECT')` 成立时才调用 `pg_database_size`。`sys_tablespace` 通过 `pg_tablespace_location` 取位置。拥有该表空间 CREATE、该空间是当前库默认空间或账号属于 `sys_monitor` 时才计算 `pg_tablespace_size`。无权查看的大小记入 `redacted[]`，无需为诊断授予 CREATE。 |
| 会话、等待、锁 | `sys_stat_activity` 排除 `sys_backend_pid()`，按能力读取 queryid。诊断连接关闭 `track_activities` 时会话探针跳过，个别会话 disabled 或权限不足时保留可见事实。`sys_locks` 结合 `sys_blocking_pids()`、`sys_prepared_xacts` 和当前库或共享对象名称。`lock.list` 最多为 50 个等待 PID 采边，非空 waitstart 给精确时长，否则可见 state_change 仅给估计上界。`status.lock_wait` 不做该回退。 |
| 事务与复制 | `sys_prepared_xacts` 在备库不用于判断主库 2PC。`sys_stat_replication` 提供下游和反馈，`sys_stat_wal_receiver` 提供上游。`sys_replication_slots` 的 wal_status 用 `sys_attribute` 探测，缺列属于能力差异。主库用 `sys_current_wal_lsn()`，备库用 `sys_last_wal_replay_lsn()`。repmgr 拓扑另读元数据及适用的本机 repmgr.conf。 |
| WAL 和归档 | `sys_settings`、`sys_stat_archiver`、`sys_ls_waldir()` 及 `sys_ls_archive_statusdir()` 分别提供配置、归档结果及目录计数。SQLSTATE 42501 使对应探针 skipped。`status` 不扫描 WAL 和归档队列目录。 |
| 维护与进度 | `sys_database` 取全实例库龄，`sys_class` 与 `pg_catalog.pg_namespace` 按真实 schema 过滤表龄。`sys_stat_user_tables`、reloptions、`current_setting` 提供阈值与表级开关。进度来自 `sys_stat_progress_vacuum`、`sys_stat_progress_create_index`、`sys_stat_progress_cluster`、`sys_stat_progress_checkpoint`，权限不足的字段不能按零解释。 |
| 表、索引和序列 | 单表用 `to_regclass` 解析，需关注 schema USAGE。`sys_stat_user_tables` 关联 `sys_statio_user_tables` 取堆和索引块命中、读取次数。`sys_stat_user_indexes` 提供索引统计。目录模式跳过单表大小与 `pg_get_indexdef`。`sys_sequences` 配合 `has_sequence_privilege` 区分不可读与尚未取值。 |
| SQL 与采样 | 通过 `sys_extension` 和 `sys_namespace` 定位 `sys_stat_statements`，关联 `sys_database` 与 `pg_get_userbyid`。缺扩展、track=none 且无记录、无法关联活动 queryid 分别提示。`status sample` 比较 `sys_stat_database` 计数器及 stats_reset，结合活动快照和主备 WAL 位置。计数重置后不推算该窗口增量。 |

### 组合命令与派生证据

| 路径 | 复用关系 |
|---|---|
| `ha` / `ha summary` | 合并 cluster、repl、slots、wal、archive。下游共用 `repl.downstreams`，归档队列共用 `archive.ready`。 |
| `maint` / `maint summary` | 合并 vacuum、freeze 和 checkpoint。`maint.scope` 派生 `table_database`、`table_schemas`、`database_freeze_scope`。默认仅 public 表，独立 `maint freeze` 默认全部 schema，均不缩小库龄范围。 |
| `space db [name]` | `inst.databases`，只判断所选范围的可见性。 |
| `space tablespace [name]` | `space.tablespaces`，具名目标不存在或不可见为 UNKNOWN。 |
| `wal retention` | `wal.position`、`space.wal`、`slot.list`、`archive.ready`。槽跨度可重叠，不能相加。 |
| `server` | `inst.identity`、`inst.info`、`params.changed`、`license.info`。 |
| `check` | 见上表 17 项。`obj.indexes` 在全 schema 先筛选 invalid 或 not ready，再取一条存在性证据。`check.domains` 是派生的 10 行矩阵。 |

## 2. 后续版本（与 `docs/PLAN.md` 冻结线对齐）

- **`v2.1.0` / `v2.1.1` 已完成**：17 规范命令树、`check --html`、`v2.1` L2 深钻（`slots`/`txn`/`object index`）、`cmd/kbdiag-lab`、`e2e/matrix` 全量回归与红队收口（双仓 Manifest 守卫 + 可执行 `[NEXT]`）。
- **`v2.2.0` 已发布**：全局“极简对齐风”输出改版、`object index <name>` 跳回父表 `[NEXT]`、`EmptySchemas` JSON 契约、`profile 10s`（18 规范命令闭环）。
- **后续规划（待立项）**：`trace <pid>`（仅无暂停 `/proc`/`perf`，严禁 `pstack`/`gdb`）及 `bundle` 脱敏取证包。

---

## 3. SQL 引入四关（所有新增或修改的 SQL 必须遵守）

1. **KES 语义适配**：`sys_` 视图优先、Oracle 模式下空串/`||`/`greatest`/`least` 用 `CASE`、interval 用 `extract(epoch ...)`、时间用 `now()`、xid 用 `::text` 兼容 4/8 字节；`LIKE` 模式转义字面量下划线（`escape '\'`）。
2. **能力存在性核对**：按目标 KES 构建实际视图列、函数签名与参数存在性选 SQL 变体，不凭 PG 版本号猜测。
3. **双环境实跑**：在 `barn` 的 `kes8-node1/2` 和 `kes9-node1/2` 通过可注入生产场景与三档权限矩阵，不可注入分支诚实标 `L1/L2_only`。
4. **单一源与透明输出**：SQL 只维护在代码常量/嵌入资产中，运行时由 `--debug` 输出 `probe_id + variant + SQL hash`（绝不打绑定参数或密码）；命令与参数树以 `cmd/kbdiag/testdata/cli-manifest.json` 为单一权威，由 `site/scripts/check-site.py` 与 `scripts/sync-cli-docs.py` 直接校验。

## 4. `v2.1.x` 新增/完善 probe 证据注册（权威合并表，与 `docs/PRD.md §5.2` 一致）

| 规范入口 | probe_id | 策略与证据状态 |
|---|---|---|
| object summary | obj.summary | 默认目录估算，仅系统目录 `AccessShareLock`；显式 `--exact` 的大小函数触碰用户对象 `AccessShareLock`，受 `lock_timeout=500ms` 与精确预算约束；主备冒烟通过 |
| object table | obj.tables；table.info；table.size；table.stats；table.indexes | 列表默认目录估算，仅系统目录 `AccessShareLock`；显式 `--exact` / 单表定点的 `pg_*_size` 与 `pg_get_indexdef` 触碰用户对象 `AccessShareLock`，受 `lock_timeout=500ms` 约束；`--catalog-only` 跳过 `table.size` 与 `pg_get_indexdef`/`pg_relation_size`，仅走纯目录 `relpages` 估算与 `sys_stat_user_tables`，表被 `AccessExclusiveLock` 持锁时可避开这些测量锁；V8+V9R2 四节点通过 |
| object partition（别名 `partitions`、`part`） | obj.partition.summary；obj.partition.nodes；obj.partition.schemas；obj.partition.bounds | 低锁目录优先（`sys_class`/`sys_inherits`/`sys_partitioned_table`/`sys_attribute`）；三层严格分账（root/branch/leaf），根/中间分区 `relpages` 绝不与叶子重复计容；全拓扑构建后再做 schema 作用域展示，跨 schema 缺失叶子强制标缺口并降级 `UNKNOWN`；`--bounds` 使用低锁 `pg_get_expr(c.relpartbound, 0::oid)`（单条异常降级不拖垮整表）；V8+V9R2 四节点实测 |
| object index | obj.indexes；obj.index.detail | 列表默认目录估算，仅系统目录 `AccessShareLock`；显式 `--exact` 才调用 `pg_relation_size`；单索引详情始终查询 `pg_get_indexdef`，触碰用户对象 `AccessShareLock`（受 `lock_timeout=500ms` 约束），不等同列表低锁估算；无 SQL `to_regclass`；备库扫描为 NULL；同名歧义/未找到 UNKNOWN(3)；`--unused`/`--invalid` 互斥(64)；V8+V9R2 四节点通过（Chain 4） |
| object seq | seq.list | 按 `--schema`/`--all-schemas`/目标过滤；权限缺失明确报告；主备冒烟通过 |
| sql show / top | sql.top；sql.show；sql.show.active | `sql top` 默认加全实例作用域提示（保留 `track=none`）；累计画像与活跃关联，不自动 EXPLAIN；V8+V9R2 四节点通过（Chain 1/4） |
| slots | slot.list；slot.detail | 列出全量或钻取单槽明细（`sys_attribute` 探测 `wal_status`，V8 按版本能力缺失而非 `redacted`）；未找到 `Status=ok, Rows=[], UNKNOWN(3)`；V8+V9R2 四节点通过（Chain 3） |
| txn | txn.long；txn.prepared；txn.target | 支持 `--xid`/`--gid` 定点钻取与 `owner` vs `horizon_reference` 分离；单/多并发 2PC 诚实归因；64-bit XID 字符串高精度与原始 GID；V8+V9R2 四节点通过（Chain 2/3） |
| lock | lock.list | `lock --tree` 区分未采边（`[blocker unprobed]`）与快照空边（`[no visible blocker at snapshot]`）及未采上游中间持锁者；V8+V9R2 四节点通过（Chain 1） |
| server（兼容 inst） | inst.identity；inst.info；params.changed；license.info | 复用既有 probe，operation ID `inst.summary` 稳定；仅系统目录 `AccessShareLock`，不调用用户对象大小函数（库大小采集属于 `status` / `space`）；主备冒烟通过；license 到期等危险分支保持 `L1/L2_only` |
| check | check.domains（派生） | 17 个底层证据条目组成十域矩阵。indexes 钻取用 `kbdiag object index --invalid --all-schemas`。覆盖率不证明可恢复性。主备冒烟及离线 HTML 通过，磁盘满等危险分支保持 `L1/L2_only` |

### xmin 归因新增查询（2026-12-07）

| 命令 | probe_id | 数据源 / 风险 / 覆盖 | V8 | V9R2 |
|---|---|---|---|---|
| txn | `txn.feedback` | sys_stat_replication：pid、backend_xmin::text、state::text；排除 sys_backend_pid；全活跃复制连接，无 LIMIT / snapshot 函数；低风险目录只读、单连接串行、受既有 timeout / total-timeout 约束；NULL state 或查询错误诚实降级，不按账号名猜权限。**拓扑限制**：`repmgr` 带槽拓扑下备库反馈记录在物理槽 `xmin`（`slot.list`），`sys_stat_replication.backend_xmin` 为 `NULL`；仅无槽物理备库产生非空 `backend_xmin` | `passed`（带槽 NULL+streaming 三权限实测；临时无槽备库实测非空 `backend_xmin`=`"372628"` 与 `feedback_retainer`） | `partial`（带槽 `repmgr_slot_2` 下 `NULL` + `streaming` 三权限实测；V9R2 无槽非空 `backend_xmin` 分支**仅单元测试验证**） |
| txn | `txn.horizon`、`txn.horizon_holders` | 纯函数派生，无 SQL；区分用户表 / catalog 候选及 owner / snapshot_reference / slot_retainer / feedback_retainer（`feedback_retainer` 仅无槽物理备库可触发）；备库子 verdict UNKNOWN、不覆盖普通 txn 顶层 | `passed`（V8 干净/多源/三权限/备库/无槽反馈 + 226 矩阵通过） | `passed`（V9R2 干净/多源/三权限/备库 + 226 矩阵通过；无槽非空 `backend_xmin` 仅单元测试验证） |

### v2-ready 巡检
复用 obj.indexes 的 invalid-witness 目录查询，当前库所有 schema 先过滤无效或未就绪索引，最多取一个告警样本，非清单。超时降级 UNKNOWN。无关系大小调用。
