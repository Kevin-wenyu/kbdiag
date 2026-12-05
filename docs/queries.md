# kbdiag 2.0 查询与验证状态总表

状态: active | 最后核对: 2026-12-04（`v2.0.2` 加固合入：P0-1~P0-4、`go test -race` 1106 passed 与 `barn` 四节点 L4/L5 核心矩阵通过；其余命令实库证据见下表）

**职责**：统一记录所有命令的 `probe_id`、依赖开关、采集策略与风险级别、以及在 `barn` 双版本集群（`kes8`: `V008R006C009B0014`；`kes9`: `V009R002C016`）上的真实证据状态。

> 状态口径：`passed`（已在新环境实跑通过并有证据） / `smoke_ok`（仅主库或备库空闲冒烟跑通，尚未完成故障注入与三权限矩阵） / `L1/L2_only`（2c4g 无法安全造出，仅靠单测/golden 覆盖） / `not_run`（尚未实测） / `not_applicable`（该角色或版本不适用）。

## 0. 当前 CLI 路由（Gate 2 已完成）

当前规范 CLI 有 17 个可见诊断顶层命令，分为六组：

| 命令 | 入口与选项 | 帮助分组 |
|---|---|---|
| `status` | `—` | 总入口 |
| `check` | `--html <file>; --html-raw-sql` | 总入口 |
| `session` | `[pid]; waits; alias sessions` | 运行与并发 |
| `lock` | `[pid]; --tree; --table; alias locks` | 运行与并发 |
| `txn` | `—` | 运行与并发 |
| `progress` | `—` | 运行与并发 |
| `sql` | `top; show --id=<signed-int64>; --sql-db; --sql-user` | 工作负载 |
| `space` | `—` | 存储与对象 |
| `object` | `summary; table [name]; index [name]; seq [name]; --schema; --all-schemas` | 存储与对象 |
| `vacuum` | `--schema; --all-schemas` | 存储与对象 |
| `freeze` | `--schema; --all-schemas` | 存储与对象 |
| `wal` | `archive` | 持久化与刷盘 |
| `checkpoint` | `—` | 持久化与刷盘 |
| `repl` | `—` | 复制与实例 |
| `slots` | `—` | 复制与实例 |
| `cluster` | `default database: esrep` | 复制与实例 |
| `server` | `params; license` | 复制与实例 |

对象、vacuum 和 freeze 支持可重复的 `--schema`；与 `--all-schemas` 互斥。带 schema 的目标必须在所选范围内。默认无锁估算；显式 `--exact` 才在预算内测量大小。

兼容：`obj`（object 别名）、`maint vacuum/freeze`、`ha repl/slots/cluster`、`inst params/license` 保留。
旧 `wal checkpoint`、`session progress` 和扁平入口 `top`、`top-objects`、`archive`、`params`、`license`、`waits`、`table`、`seq` 继续可用，兼容命令不显示在帮助中。
JSON 的 `Report.Command`、probe_id、finding.id 与 evidence 契约保持兼容。

---

## 1. 现有命令与双版本验证矩阵

| 命令 | probe_id | 依赖开关 / 权限 | 备库行为 | 采集风险与预算 | KES V8 (`kes8`) | KES V9 (`kes9`) |
|---|---|---|---|---|---|---|
| `status` | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk` | 本机磁盘仅 Unix socket（已修 loopback 误判） | `inst.upstream` 仅备库有效 | 低（轻量视图 + 本地 statfs；库大小后置且受预算约束） | `passed`（四节点含普通账号 TCP `status` 实跑通过） | `passed`（四节点含普通账号 TCP `status` 实跑通过） |
| `check` | `inst.info`、`license.info`、`space.disk`、`space.wal`、`inst.downstreams`、`inst.upstream`、`repl.sync`、`repl.replay`、`slot.list`、`archive.status`、`archive.ready`、`freeze.databases`、`freeze.limits`、`lock.list`、`session.activity`、`txn.prepared`；`check.domains` 为派生矩阵 | 复用各域权限；disk 域仅 Unix socket，远程两个输入均 not_applicable / 域 UNKNOWN | sync / 2PC 不适用不算缺失 | 固定白名单，按致命优先顺序串行单次采集；复用 inst.info 与 downstreams；总预算耗尽后不启动后续 probe；无整套长事务 | `passed`（连接耗尽 FAIL+缺失域、预算/取消零残留、三权限矩阵） | `passed`（连接耗尽 FAIL+缺失域、预算/取消零残留、三权限矩阵） |
| `session`（兼容 `sessions`） | `session.activity` (+ 按需有界采边) | `track_activities`；别人 SQL 需 `sys_monitor` | 正常 | 低（采边上限 50 PID） | `passed`（主库 13 会话实操；待三权限矩阵） | `smoke_ok`（主备） |
| `session <pid>` | `session.activity`、`lock.list` | 同 `session` | 正常 | 低（跨库锁 OID 已修；优先采目标 PID 阻塞边） | `passed`（四节点超 50 等待 PID 定点钻取实跑通过） | `passed`（四节点超 50 等待 PID 定点钻取实跑通过） |
| `lock`（兼容 `locks`） | `lock.list` | `wait_s` 需 `sys_monitor` | 正常 | 低（跨库 OID 已修；V9 用 `waitstart`；5000 行 / 50 等待 PID 预算，超限标 `blocked_by` redacted/UNKNOWN） | `passed`（主库多库 OID 诱饵 + 四节点 55 等待者/定点钻取） | `passed`（主库多库 OID 诱饵 + 四节点 55 等待者/`waitstart`） |
| `txn` | `session.activity`、`txn.prepared` | — | `txn.prepared` `not_applicable` | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `session waits`（兼容 `waits`） | `wait.summary` | `track_activities`；需 `sys_monitor` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `slots` | `slot.list` | — | 按 `sys_last_wal_replay_lsn()` 算 | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `repl` | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | — | 自动切换备库视角 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `cluster` | `cluster.nodes`、`cluster.events`、`inst.downstreams`、`cluster.sync` | `esrep` 权限 + 主库本机 `repmgr.conf`（仅 Unix socket） | `detached`/`sync` 仅主库判 | 低（已支持无 repmgrd 主库识别及 TCP 回路隔离） | `smoke_ok`（主备实跑通过） | `smoke_ok`（主备实跑通过） |
| `space` | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | `sys_ls_waldir` 需高权限；盘仅 Unix socket | 正常 | 低（`disk_full` 仅 `L1/L2_only`） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `freeze` | `freeze.databases`、`freeze.tables`、`freeze.limits` | — | 正常（VACUUM 在主库跑） | 低（V9 64位已降级跳过 PG12 停止线；缺表探测并入 Verdict） | `smoke_ok`（主备；停止线 `L1/L2_only`） | `smoke_ok`（主备；64位停止线 `L1/L2_only`） |
| `vacuum` | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | `track_counts`、`autovacuum` | 表与进度 `not_applicable` | 中（随表数线性；进度失败并入 Verdict） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `wal archive`（兼容 `archive`） | `archive.status`、`archive.ready` | `archive_mode`；`ready` 需目录权限 | `archive_mode=on` 不判 | 低（`ready` 权限缺失并入 Verdict） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `server params`（兼容 `params`） | `params.changed` | 超级用户参数与来源文件需高权限 | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `object`（兼容 `top-objects`） | `obj.summary`、`obj.tables`、`obj.indexes`（`object` 本身仅采 `obj.summary`） | — | 正常 | 低（**默认无表锁 `relpages` 估算**；`--exact` 默认预算 `--exact-budget=20`，最多测量 20 个估算候选） | `passed`（四节点目录估算/`--exact` 与三权限矩阵） | `passed`（四节点目录估算/`--exact` 与三权限矩阵） |
| `object table <t>`（兼容 `table <t>`） | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | `track_counts` | `table.stats` `not_applicable` | 低（单表大小与元数据已拆 probe；size/indexes 失败并入 Verdict） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `sql`（兼容 `top`） | `sql.top` | `sys_stat_statements` 扩展与 `track` | 正常 | 低（含 `sql show`、`sql top -> show -> PID` 及三权限矩阵） | `passed`（主库统计链路、`track=none`、三权限矩阵） | `passed`（主库统计链路、`track=none`、三权限矩阵） |
| `progress` | `progress.list`、`progress.checkpoint` | 别人进度需 `sys_monitor` | 正常 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `checkpoint` | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | — | restartpoint 视角 | 低 | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `wal` | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 同 `space`/`wal archive` | 回放位置 | 低（64位 xid 已兼容） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `object seq`（兼容 `seq`） | `seq.list` | 序列 SELECT/USAGE 权限 | 不判定 | 中（随序列数线性） | `smoke_ok`（主备） | `smoke_ok`（主备） |
| `server license`（兼容 `license`） | `license.info` | PUBLIC 可调 | 主备均判 | 低（告警/过期 `L1/L2_only`） | `smoke_ok`（85天 OK） | `smoke_ok`（175天 OK） |

---

## 2. 后续版本（与 `docs/PLAN.md` 冻结线对齐）

- **2.0 Batch A 已完成**：17 规范命令树、`check --html` 与全量审计修复已完成并进入双仓一致性对齐。
- **2.1 延后**：`profile 10s`（采样估计）、`/proc` 融合与 `host`/`pgkernel` 风格内核检查、`triage`、深度索引根因分析（膨胀/冗余/缺索引/自动 `EXPLAIN` 评估）。
- **2.2 延后**：`trace <pid>`（仅无暂停 `perf`/eBPF/`wchan`，不含 `pstack`/`gdb`）、KWR/KSH 事后取证、`bundle` 脱敏取证包。

---

## 3. SQL 引入四关（所有新增或修改的 SQL 必须遵守）

1. **KES 语义适配**：`sys_` 视图优先、Oracle 模式下空串/`||`/`greatest`/`least` 用 `CASE`、interval 用 `extract(epoch ...)`、时间用 `now()`、xid 用 `::text` 兼容 4/8 字节。
2. **能力存在性核对**：按目标 KES 构建实际视图列、函数签名与参数存在性选 SQL 变体，不凭 PG 版本号猜测。
3. **双环境实跑**：在 `barn` 的 `kes8-node1/2` 和 `kes9-node1/2` 通过可注入生产场景与三档权限矩阵，不可注入分支诚实标 `L1/L2_only`。
4. **单一源与透明输出**：SQL 只维护在代码常量/嵌入资产中，构建生成 `probe_id + 变体 + SQL hash` 清单供 `kbdiag-docs` 实战卡绑定，并通过 `--debug` 透明输出。

## 4. 2.0 新增 probe 注册（稳定 ID）

| 规范入口 | probe_id | 策略与证据状态 |
|---|---|---|
| object summary | obj.summary | 目录汇总；默认估算，显式 `--exact` 有预算；主备冒烟通过 |
| object table | obj.tables；table.info；table.size；table.stats；table.indexes | 列表估算（支持 `--by`/`--exact`）/ 单表定点；V8+V9 四节点通过（Chain 4） |
| object index | obj.indexes；obj.index.detail | 默认估算，单索引精确解析（无 SQL `to_regclass`，单次 `pg_relation_size`）；备库扫描为 NULL；同名歧义/未找到 UNKNOWN(3)；`--unused`/`--invalid` 互斥(64)；V8+V9 四节点通过（Chain 4） |
| object seq | seq.list | 按 `--schema`/`--all-schemas`/目标过滤；权限缺失明确报告；主备冒烟通过 |
| sql show / top | sql.top；sql.show；sql.show.active | `sql top` 默认加全实例作用域提示（保留 `track=none`）；累计画像与活跃关联，不自动 EXPLAIN；V8+V9 四节点通过（Chain 1/4） |
| slots | slot.list；slot.detail | 列出全量或钻取单槽明细（`sys_attribute` 探测 `wal_status`，V8 按版本能力缺失而非 `redacted`）；未找到 `Status=ok, Rows=[], UNKNOWN(3)`；V8+V9 四节点通过（Chain 3） |
| txn | txn.long；txn.prepared；txn.target | 支持 `--xid`/`--gid` 定点钻取与 `owner` vs `horizon_reference` 分离；单/多并发 2PC 诚实归因；64-bit XID 字符串高精度与原始 GID；V8+V9 四节点通过（Chain 2/3） |
| lock | lock.list | `lock --tree` 区分未采边（`[blocker unprobed]`）与快照空边（`[no visible blocker at snapshot]`）及未采上游中间持锁者；V8+V9 四节点通过（Chain 1） |
| server（兼容 inst） | inst.info；params.changed；license.info | 复用既有 probe，operation ID `inst.summary` 稳定；主备冒烟通过；license 到期等危险分支保持 `L1/L2_only` |
| check | check.domains（派生） | 复用 §1 白名单 probe，零重复注册；主备冒烟 + 离线 HTML 通过；磁盘满等危险分支保持 `L1/L2_only` |
