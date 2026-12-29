# kbdiag v2.5 需求说明书（PRD）

状态: active | 发布前文档核对 2026-12-18

> 结构化模块规格索引见 [`spec/content/specs/`](../spec/content/specs/)（冷启动 Agent 优先按模块直读，本文件原位保留作历史全量契约基准与 CI 守门数据源）。

**职责**：需求、范围、输出契约、版本目标、DS 场景表。查询条目和它们属于哪个版本以 `docs/queries.md` 为准；选型、架构、测试以 `docs/engineering.md` 为准。

---

## 1. 为什么重写

旧版（Shell，36 个顶层命令）失败在两件事上，新版每条设计都要能回答"它怎么避免重蹈覆辙"：

| 旧版病根 | 表现（有代码证据） | 新版对策 |
|---|---|---|
| **测试不可信** | 测试只断言"exit 0"或"输出含某中文标签"；`test_locks_hold_shows_locks` 从未真正持锁 | 场景测试必须"注入故障 → 断言结构化证据指向被注入的那个对象"；且去掉注入后测试必须失败（见 `docs/engineering.md`） |
| **架构是堆出来的** | 同一场景多入口（`perf bloat`/`idx bloat`/`space frag`）；JSON 全局缓冲区不能嵌套；两套 exit-code 约定；`warn()` 在文本模式写 stdout | 先定统一的"采集→判定→渲染"三段架构和唯一的输出契约，命令只是场景的组合，不允许命令自己拼输出 |

**一句话定位**：kbdiag 是 DBA 在 KingbaseES 出事时敲的第一条命令——它回答"现在哪里不对、证据是什么、下一步查什么/做什么"，并且在它不知道的时候明确说"不知道"。

## 2. 用户与使用环境

- **主要用户**：值班 DBA / 运维（熟悉 KingbaseES，不想记系统视图）
- **运行位置**：
  - 默认：在数据库主机上以 `kingbase` OS 用户运行，走本地 Unix socket 免密
  - 也支持：从跳板机用 host/port/user/password 远程连（此时 OS 层指标不可用，必须明示而不是静默跳过）
- **部署约束**：单一可执行文件，目标机不装任何运行时/依赖，拷过去就能跑；不假设 sudo
- **集群形态**：单机、repmgr 主备；备库上运行必须可用（只读、无 `sys_stat_statements` 写入等）
- **目标版本**：主备矩阵实测 KES V8R6（`V008R006C009B0014`）和 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。其他兼容模式尚未完成同等级矩阵验证。其他版本（如 V8R3）未承诺支持。

## 3. 产品原则（所有设计决策的裁判标准）

1. **场景为王**：每个命令必须能追溯到至少一个 DS 场景。对不上场景的功能不做——不为"看起来全"而加命令。
2. **证据链而不是结论**：每条 finding 带 `症状 → 证据（原始数值+来源）→ 根因 → 下一步（验证命令 / 处置 SQL）`。
3. **不假装 OK**：查询失败、权限不足、超时，结果是 `UNKNOWN`/`skipped` 并写明原因，绝不输出 OK；只查到一部分（列被遮蔽）要在 `redacted` 里写明。
   - **不适用不等于没查到**：功能在当前角色或环境下没有意义（如备库上的 2PC），标 `not_applicable` 并指出该去哪查；它不参与 verdict，也不同于 `skipped`。
4. **全程只读（无写修复命令）**：所有诊断在 `default_transaction_read_only = on` 只读事务与有界 `lock_timeout` 中执行；kbdiag 2.x 不执行任何写入或 `kill` 终止操作（仅给出待确认的 `verify` / `fix` 建议，由 DBA 自行执行）。
5. **一个阈值一个来源**：同一指标在所有命令里用同一个阈值配置（修 GAP-6）。
6. **对自身影响可控**：只占 1 个连接；每条 SQL 有语句超时；不跑全表扫描级的重查询，重查询必须显式开关。

### 全工具输出设计宪法

1. 先说明实例身份和问题定性，再给可核对的证据和下一步验证命令（NEXT）。
2. 字段沿用数据库原生名称和值，结论用直白的英文说明对 DBA 的影响。
3. 正常项压缩，异常项展开证据，缺测显式说明原因，保留已确认的告警。
4. 默认按 100–120 列自适应终端宽度（平滑适配窄终端）；绝不为了凑列宽静默截断 IP、节点名、路径、报错原因或连接上下文。连接和会话计数标明是否包含诊断连接（incl self / excl self）。
5. 只读且如实报告观测边界。没有 `waitstart` 就不伪造等待起点，估算必须标注依据。未观测到等待不能证明正在使用 CPU，单节点异常不能证明集群无法接管。

### 默认文本验收标准（先在 `status` 落地）

- V1 去掉章节装饰横线。
- V2 相邻内容块最多隔一个空行。
- V3 简单项用键值，复杂的多行数据用带表头的表格。
- V4 前三行能看到最高级别告警。
- V5 概览正常最多 15 行，异常最多 22 行，空行计入。
- V6 默认按 100–120 列设计，自适应 `termWidth(w)`（窄终端平滑适配），绝不静默截断 IP、节点名、路径、报错原因或连接上下文；无颜色也能识别状态和严重程度。
- V7 复杂列表首屏先给摘要、总数和最严重项，明细随后展示。

`status` 的连接占用包含诊断连接。活动快照来自 `wait.summary`，排除诊断连接，后台进程不计入 clients。状态可见时，clients 按 `state` 互斥分为 `active`、`idle-in-txn`（含 `idle in transaction` 与 `idle in transaction (aborted)`）、`idle` 和 `other`（含 `fastpath function call` 等）。仅将 active 按 `no_wait` 和原生 `wait_event_type` 细分，分项之和等于 active。遮蔽或缺测时不能把未知状态填成零。文本输出中 `UNKNOWN` 缺测使用 DBA 人类标签并合并相同原因（`--json` 仍保留原始 `probe_id`）。

## 4. 命令模型

### 当前 v2.5 CLI（6 个帮助分组，12 个可见规范命令）

当前规范 CLI 有 12 个可见诊断顶层命令，分为 6 组：

| 命令 | 入口与选项 | 帮助分组 |
|---|---|---|
| `status` | `sample; --duration` | Entry（总入口） |
| `check` | `--html <file>; --html-raw-sql` | Entry（总入口） |
| `session` | `[pid]; waits; progress; alias sessions` | Runtime & Concurrency（运行与并发） |
| `lock` | `[pid]; --tree; --table; alias locks` | Runtime & Concurrency（运行与并发） |
| `txn` | `--xid=<id>; --gid=<gid>; --limit` | Runtime & Concurrency（运行与并发） |
| `sql` | `top; show [signed-int64] / --id=<signed-int64>; --by; --limit; --sql-db; --sql-user` | Workload（工作负载） |
| `space` | `db [name]; tablespace [name]` | Storage, Objects & Maintenance（存储、对象与维护） |
| `object` | `summary; table [name] (--catalog-only); partition [name] (--tree/--bounds/--group-by); index [name]; seq [name]; --schema; --all-schemas; --by; --limit; --exact; --exact-budget; --partitioned; --unused; --invalid` | Storage, Objects & Maintenance（存储、对象与维护） |
| `maint` | `summary; vacuum; freeze; --schema; --all-schemas` | Storage, Objects & Maintenance（存储、对象与维护） |
| `wal` | `archive; checkpoint; retention` | Durability & Flush（持久化与刷盘） |
| `ha` | `summary; repl; slots [name]; cluster (default database: esrep)` | Replication & Server（复制与实例） |
| `server` | `params; license` | Replication & Server（复制与实例） |

对象与维护（`object`、`maint vacuum`/`maint freeze`）支持可重复的 `--schema`；与 `--all-schemas` 互斥。带 schema 的目标必须在所选范围内。默认低锁目录估算；`object partition` 与 `object table --catalog-only` 保持低锁目录，显式 `--exact` 才在预算内测量精确大小。

公开别名包括 `sessions`、`locks`、`trx`、`obj`、`object tables`、`object partitions`、`object part`、`object indexes`、`object sequence` 和 `ha replication`。完整参数、默认值见 [CLI 参考](../site/content/docs/cli-reference.zh.md)。

兼容：`inst params/license`、`profile`（`status sample`）、`progress`、`vacuum`、`freeze`、`checkpoint`、`repl`、`slots`、`cluster` 以及历史扁平入口 `sessions`、`locks`、`top`、`top-objects`、`archive`、`params`、`license`、`waits`、`table`、`seq` 继续可用，兼容命令不显示在帮助中。
JSON 的 `Report.Command`、probe_id、finding.id 与 evidence 契约保持兼容。

`object` 的 `--schema` 和 `--all-schemas` 不能同时使用；对带 schema 的单对象目标，若目标 schema 不在 `--schema` 范围内，则在连接数据库前以用法错误拒绝。隐藏兼容命令 `top-objects --exact` 每个列表最多对 50 个按目录页数估算出的候选执行精确大小函数；默认估算不逐对象加锁。

**v0.1 命令模型（历史）**：最初采用 `kbdiag <命令> [flags]` 扁平入口，如 `sessions`、`locks`、`txn`，因为当时只有 7 条单次查询命令。下表保留当时各场景的行为边界；当前入口以本节的 v2.5 命令树为准。

**v0.1 命令清单**（历史扁平命令，含后续增加的内部兼容入口；不是当前可见顶层命令清单）：

| 命令 | 回答的问题 | probe_id | 备库上的行为 |
|---|---|---|---|
| `sessions`（`--all` 列出全部会话，含 idle 和后台进程；只影响文本，JSON 总是全部会话，只受 `--limit` 截断） | 连接是谁占的（按用户/库/应用/客户端汇总），谁在干活、干了多久，谁 idle in txn | `session.activity` | 正常 |
| `session <pid>` | 这个会话是谁、在干什么、干了多久、完整 SQL；在等什么锁、被谁挡住；挡住了谁；持有哪些锁。文本按这个顺序排；指向它自己的 next 去掉（JSON 的 `findings[].next` 也少了这一条，其余 JSON 不变） | `session.activity`、`lock.list` | 正常 |
| `locks` | 谁挡的人最多、它持有什么锁；谁在等锁、直接被谁挡住（一层）、等了多久。文本先列挡路者（按挡住的会话数排），再列等锁的会话（等得最久的在前）；JSON 不变 | `lock.list` | 正常 |
| `txn` | 谁压着 vacuum 视界（最老的 xid/xmin 和持有者）、开着的事务、未结束的 2PC；长事务和 2PC 都只报 WARN（2026-09-26 起不再 FAIL） | `session.activity`、`txn.prepared` | 2PC 部分 `not_applicable`，提示去主库查 |
| `waits` | 此刻在干活的会话在等什么（按等待事件和状态汇总，人多的在前）；idle 会话、空闲的后台进程（`Activity` 类等待）、在跑但没有等待事件的后台进程和看不到状态的会话只计数；后台进程卡在真正的等待上照样列出。没有判定，看不全时 UNKNOWN；JSON 不变 | `wait.summary` | 正常 |
| `status` | 刚登上实例时的基本盘：身份（短版本号、数据目录、端口）、角色和复制（主库列出每个备库，备库看上游在不在收 WAL）、启动时间、连接数/可用数、各库大小、数据目录所在磁盘。v0.1 只判两条：普通用户已经连不上（`inst.connections` FAIL），备库 WAL 接收异常（`inst.upstream` WARN：没有接收进程、状态不是 streaming，或 last_msg 超过 `wal_receiver_timeout`）；没有参数 | `inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk` | 主库上 `inst.upstream` 为 `not_applicable`；远程运行时 `inst.disk` 为 `not_applicable` |
| `slots` | 复制槽是否活跃、保留多少 WAL、xmin（逻辑槽的 catalog_xmin）是否压着视界；不活跃的排前面、保留 WAL 多的排前面；不活跃报 WARN（2026-09-26 起不再 FAIL）；JSON 除 evidence 加了 `catalog_xmin` 外不变 | `slot.list` | 正常；WAL 保留量改用 `sys_last_wal_replay_lsn()` 计算 |
| `space`（v0.2） | 空间账：数据目录、`sys_wal`、各表空间目录所在的文件系统（同一文件系统合并成一行，本机运行才有）；WAL 目录的文件数和大小，对照 `max_wal_size` 和 `wal_keep_segments`，超出两者时指向 slots、archive；各库大小；各表空间位置和大小。只判一条（用户 2026-09-27 定）：数据目录或 WAL 目录所在文件系统的可用空间不到一个 WAL 段（`space.disk_full` FAIL，每个文件系统一条）；其余只展示，有 probe 没采到或大小看不到时 UNKNOWN（kbdiag_ro 采不到 `space.wal`，拿不到段大小，这条也就不判；远程运行读不到盘，同样 UNKNOWN；某个表空间读不到时数据目录和 WAL 照判） | `space.disk`、`space.wal`、`inst.databases`、`space.tablespaces` | 正常；远程运行时 `space.disk` 为 `not_applicable` |
| `freeze`（v0.2） | 离事务号回卷还有多远：每个库的 xid/multixact 年龄对照 `autovacuum_freeze_max_age`（WARN）和回卷停止线（FAIL，服务器拒绝分配新 xid 或 multixact；PG12 内核的 xid 停止线是回卷线前 100 万，multixact 前 100，KES V8R6 相同），当前库最老的表（`relfrozenxid = 0` 的不算，大小按 relpages 估算）；next 指向 `txn`、`-d <库> freeze` 和 `VACUUM (FREEZE)`。`--limit` 只裁表 | `freeze.databases`、`freeze.tables`、`freeze.limits` | 正常（年龄和主库相同）；VACUUM 要到主库上跑 |
| `vacuum`（v0.2） | 当前库死元组最多的表、各自的 autovacuum 触发线（`threshold + scale_factor × reltuples`，表级 reloptions 覆盖）和是否已过线，最近 vacuum/autovacuum 多久前；正在跑的 vacuum；`autovacuum`、`track_counts` 开关。只报两种没人清的情况：开关关了（`vacuum.disabled`），表级关了 autovacuum 又过了线（`vacuum.table_disabled`），都是 WARN；过线而 autovacuum 开着的只标 due。`--limit` 只裁表 | `vacuum.tables`、`vacuum.progress`、`vacuum.settings` | `vacuum.tables`、`vacuum.progress` 为 `not_applicable`（统计是节点本地的，autovacuum 不在备库跑），不判定 |
| `archive`（v0.2） | 归档在不在正常工作：`archive_mode`、`archive_command`、`archive_timeout`，归档进程的成功/失败次数和各自最后一个 WAL、多久以前，`archive_status` 下 `.ready`/`.done` 的个数和最老的 `.ready` 等了多久。最后一次失败晚于最后一次成功（或从没成功过而有失败时间）报 WARN（`archive.failing`）；`archive_mode=off`、`archive_command` 为空不报；next 指向 `space` 和服务器日志 | `archive.status`、`archive.ready` | 正常；`archive_mode=on` 的备库不归档，不判定（只有 always 才判） |
| `params`（v0.2） | 哪些参数不是默认值、在哪设的（文件和行号；来源不含 default、override 和本连接自己的 client/session；等着重启的不管来源都列，原来是默认值的改了之后来源仍是 default），先列等着重启才生效的（服务器的 `pending_restart`，每个报一条 WARN `params.pending_restart`）；看不到来源文件的账号也看不到超级用户专属参数，没有 finding 时 UNKNOWN。没有参数 | `params.changed` | 正常 |
| `repl`（v0.2） | 从本节点看复制。主库：`synchronous_standby_names` 要几个、服务器现在算几个同步候选（`sync_state` 为 sync/quorum），每个下游的状态、同步状态、sent/flushed/replayed 落后本节点多少字节、replay_lag、上次回复多久前；备库：上游（复用 `inst.upstream`）、收到和回放的 LSN、差多少、最近回放的事务多久前、回放是否暂停，以及级联的下游。WARN 三条：同步候选不够数（`repl.sync_short`，repmgr 的 quorum 模式会在约 2 秒内把同步降成异步，提交不卡（2026-09-28 实证），所以不报 FAIL；OK 不代表提交在流动，候选不确认时只看得到 replay_lag 在涨）、回放暂停（`repl.replay_paused`）、备库 WAL 接收异常（`inst.upstream`，含消息超时：last_msg 超过 `wal_receiver_timeout`）；延迟只展示（没有客观线） | `repl.downstreams`、`repl.sync`、`repl.replay`、`inst.upstream` | 备库上 `repl.sync` 为 `not_applicable`；主库上 `repl.replay`、`inst.upstream` 为 `not_applicable` |
| `cluster`（v0.2） | repmgr 眼里的集群：节点、类型、上游、active、优先级、槽，标出本节点（repmgr 的 `get_local_node_id()` 给的节点，或槽名等于本实例的 `primary_slot_name`），最近 20 条 repmgr 事件；和数据库自己的看法对照。WARN 四条：多于一个 active 的 primary（`cluster.primaries`）、repmgr 标了 inactive 的节点（`cluster.inactive`）、本节点的类型和恢复角色不一致（`cluster.role_mismatch`）、主库上 repmgr 说跟着本节点的 active 备库没挂上来（`cluster.detached`）；主库上本节点 repmgr.conf 的 `synchronous` 是 sync/quorum/all 而 `synchronous_standby_names` 是空的（`cluster.sync_degraded`，repmgrd 在同步备库离开时会这样降级，只在本机运行时读文件，读不到时 UNKNOWN，远程运行也是，即使 repmgr 配的是 async）。节点能不能连上看不到（只连一个库）。没给 `-d` 时连 `esrep` 库（没有这个库就连默认库，连得上实例但 `esrep` 拒绝时也连默认库、元数据记 skipped）；当前库没有 repmgr schema 时 `not_applicable`，显式给了 `-d` 时是 skipped（UNKNOWN）；认不出本节点时 UNKNOWN | `cluster.nodes`、`cluster.events`、`inst.downstreams` | 正常（备库的元数据是复制过来的；witness 的由 repmgrd 拷过去）；`cluster.detached` 只在主库上判 |
| `top-objects`（v0.2） | 当前库最大的表（含分区表、物化视图；总大小 = 堆 + 索引 + TOAST，三部分分列，给估算行数）和最大的索引（TOAST 的索引算在 TOAST 里，不单列）。只展示，不判；默认目录估算不逐对象加锁；`--exact` 每个列表只精确测量至多 50 个估算候选。`--limit` 两个列表各自裁 | `object.tables`、`object.indexes` | 正常（大小是本地文件；unlogged 表在备库上只有 init 分支，读成 0） |
| `table <name>`（v0.2） | 一张表的全貌：大小（堆、索引、TOAST）、估算和实际的活/死元组、xid/multixact 年龄、reloptions；vacuum 和 analyze（触发线、最近手工/自动各多久前、次数、自上次 analyze 的修改数）；自统计重置以来的访问（顺序/索引扫描、写入、块的读和命中）；索引（大小、扫描次数、主键/唯一/无效、定义）。判定复用 freeze（`freeze.table_age`）和 vacuum（`vacuum.table_disabled`、`vacuum.disabled`）的规则，不另立。名字按 SQL 规则解析（`to_regclass`，不带引号的折成小写，按 search_path 找）；找不到或不是表时 UNKNOWN（退出码 3），stderr 写明；空名字是用法错误（64） | `table.info`、`table.size`、`table.stats`、`table.indexes`、`freeze.limits`、`vacuum.settings` | `table.stats` 为 `not_applicable`（统计是节点本地的），索引扫描次数为 NULL；年龄照判 |
| `top`（v0.2） | 累计 Top SQL（`sys_stat_statements`）：总时间、占全部执行时间的比例、次数、平均时间、行数、读盘块、临时块、用户、库、SQL；`--by`（time、mean、calls、io、temp）换排序（不是过滤）。标题写明是累计值、重置时间没有记录。只展示，不判；没装、没加载时 `skipped` 写明开关；本连接看到 `track=none` 时照样读已有的行，一行都没有才 `skipped`（UNKNOWN）；看不到别人的 SQL 时 UNKNOWN；`track=all` 时文本注明比例会重复计算嵌套语句。`--limit` 裁文本和 JSON 的行（同其他列表命令），比例按全部行算 | `sql.top` | 正常（统计的是本节点的查询） |
| `progress`（v0.2） | 正在跑的 VACUUM（标出 autovacuum）、CREATE INDEX、CLUSTER/VACUUM FULL 和 KES 的 CHECKPOINT：库、对象、阶段、已做/总量、百分比、跑了多久；CREATE INDEX CONCURRENTLY 还在等几个事务。V8R6 没有 ANALYZE 和 basebackup 的进度视图，文本写明。已做/总量按阶段取（VACUUM 扫描时算扫描的块、回收时算回收的块、索引阶段没有计数；CREATE INDEX 扫表算块、排序和加载算元组；CLUSTER 按索引扫描时只有元组数）。只展示；看不到别人的进度时 UNKNOWN（被遮蔽的 VACUUM 不说是手工还是 autovacuum） | `progress.list`、`progress.checkpoint` | 正常 |
| `checkpoint`（v0.2） | 最近一次 checkpoint（时间、redo LSN 和 WAL 文件），自统计重置以来：定时和被请求的 checkpoint 各多少（被请求的包括 WAL 量、手工 CHECKPOINT、基础备份、promote）、写和 sync 的总时间、脏页由 checkpointer/bgwriter/后端及其他进程各写了多少、后端自己 fsync 的次数、bgwriter 到上限停下的次数；相关参数。只展示（累计计数算不出服务器自己用的间隔线）；备库上计数是 restartpoint 的尝试次数，不给比例 | `checkpoint.last`、`checkpoint.stats`、`checkpoint.settings` | 正常，文本注明 restartpoint |
| `wal`（v0.2） | WAL 写到哪了（主库给当前位置和文件名，备库给回放位置）、`sys_wal` 多大，以及让 WAL 留在这里的每一样：`max_wal_size`、`wal_keep_segments`、每个槽保留多少、有几个 `.ready` 等着归档。只展示：槽和归档的判定在 `slots`、`archive` 里，这里只指过去 | `wal.position`、`space.wal`、`slot.list`、`archive.ready` | 正常（回放位置、没有文件名） |
| `seq`（v0.2） | 当前库的序列，按已用掉的比例排（从没调用过和看不到的放后面）：类型、当前值、上/下限、已用百分比、还能取几次（会循环的注明）。取不出下一个值时 FAIL（`seq.exhausted`：nextval 报错，插入失败）；快用完没有客观线，只展示。看不到 `last_value` 的账号 UNKNOWN（要授予序列的 SELECT）。`--limit` 裁文本和 JSON 的行 | `seq.list` | 不判定（序列值是 WAL 副本，会超前主库最多 32 个），文本注明 |
| `check` | 有界十域：connections → license → disk → replication → slots → archive → freeze → locks → txn → indexes；单次复用 probe，取消后保留已有证据并标 skipped；FAIL 不被缺失域覆盖；无 WARN/FAIL 但未覆盖则 UNKNOWN | `inst.info`、`license.info`、`space.disk`、`space.wal`、`inst.downstreams`、`inst.upstream`、`repl.sync`、`repl.replay`、`slot.list`、`archive.status`、`archive.ready`、`freeze.databases`、`freeze.limits`、`lock.list`、`session.activity`、`txn.prepared`、`obj.indexes`、`check.domains`（派生） | 2PC / repl.sync 不适用；盘仅 Unix socket，远程域 UNKNOWN |
| `license`（下一版） | 授权还剩几天、授权文件说了什么：剩余天数（永久写 permanent）、授权文件路径、产品名、细分版本模板、版本号、生产日期、有效期间、浮动基准日期、绑定的 MAC、最大连接数。KES 只在实例启动时校验授权，到期后实例照跑、下次启动失败，所以到期 FAIL（`license.expired`）；剩 30 天以内 WARN（`license.expiring`，线是服务器自己登录时提示的 30 天）；永久授权 OK；剩余天数读不到 UNKNOWN。不展示用户名称、项目名称、序列号（诊断用不到，又是客户信息） | `license.info` | 正常（每个节点各有一份授权文件，主备都判） |

开关感知：`session` 依赖 `track_activities`，关着时 probe 标 `skipped` 并写明开关名，而不是给出空的 SQL 文本。`track_activity_query_size` 只决定 SQL 文本截断到多长，不是开关，不影响 status。

### 已否决的场景族草案（历史参考）

以下方案是早期讨论稿，不是 2.0 CLI，也不表示待实现功能；尤其 `diagnose`、`kill` 并不在已冻结的 2.0 范围内。当前命令树和延期项以 `docs/PLAN.md` 为准。

三层深度（看/查/断）保留为**概念**，但不体现在命令分组上：
- **看**：`kbdiag check`（巡检，各族的健康摘要，一屏给答案）
- **查**：`kbdiag <族> <问题>`（单维度深查，可独立使用，也是"断"的验证路径）
- **断**：`kbdiag diagnose`（跨族关联，输出完整证据链）

### 4.1 场景族草案（与 DS 场景的映射）

| 场景族 | 问题（子命令） | 回答的问题 | 覆盖场景 |
|---|---|---|---|
| `conn` | `summary` / `idle-txn` | 连接数快满了吗？谁占的？谁开了事务不提交？ | DS-01~04 |
| `lock` | `chain` / `ddl` / `deadlock` | 谁堵了谁（完整多级链）？DDL 被谁卡住？最近有没有死锁？ | DS-05~09（修 GAP-1/2/3） |
| `sql` | `slow` / `top` / `temp` | 现在在跑的慢 SQL？历史 Top SQL？谁在写临时文件？ | DS-10/11/15（修 GAP-4） |
| `wait` | `summary` | 实例整体在等什么（IO/锁/LWLock/未观测到等待）？ | DS-12/13/14 |
| `host` | `load` | 主机 CPU/内存/磁盘 IO 现在忙不忙（仅本机运行时） | DS-13/14（修 GAP-8） |
| `vacuum` | `bloat` / `stalled` / `freeze` | 哪些表/索引膨胀？autovacuum 为什么没清？冻结还有多少余量？ | DS-17~19 |
| `wal` | `growth` | WAL 为什么在涨（归档失败/复制槽/大事务）？ | DS-16/22 |
| `ha` | `repl` / `ready` | 复制延迟多少？备库断了是崩溃还是网络？能不能安全切换？ | DS-20~24（修 GAP-7） |
| `check` | — | 巡检：各族健康摘要 | DS-01/02/03/12/19/20 |
| `diagnose` | — | 断：跨族关联出根因链（如"膨胀 ← autovacuum 停滞 ← 长事务 pid X"） | 全部 |
| `kill`（v0.2） | `--pid` / `--idle-txn` | 唯一写操作：终止会话（带安全检查） | DS-03/04 |

**命名规则**：场景族是名词、子命令是问题；族内若只有一个问题，允许省略子命令。
**准入规则**：新增族或子命令必须在本表加一行并写明覆盖的 DS 编号；新增 DS 场景要先写进 §11 的 DS 表。

## 5. 输出契约（全命令唯一）

每个命令产出同一个结构，文本和 `--json` 只是它的两种渲染：

```text
Report
├── command
├── verdict: OK | WARN | FAIL | UNKNOWN
├── context: version、role(primary|standby)、location(local|remote)、user、database（v0.2 起，当前库，按库查询的命令以它为范围）、collected_at
├── data: {<probe_id>: {status, reason, columns[], rows[][], truncated}}
├── findings[]
│   ├── id           稳定标识，如 lock.waiting（测试和文档靠它引用）
│   ├── level        OK | WARN | FAIL
│   ├── symptom      一句话症状
│   ├── evidence[]   {probe_id, fields: 原始值}，可机读
│   ├── cause        根因判断（可空：看/查层只报事实）
│   └── next[]       {kind: verify|fix, command 或 sql, note}
└── redacted[]       {probe_id, field, reason, rows_affected}
```

**data（命令的主体）**
- 列表命令的主体放在 `data` 里；findings 只放被阈值标出的行，不重复整张表。
- 键是 probe_id，格式 `<域>.<对象>`（如 `session.activity`、`lock.list`、`txn.prepared`、`slot.list`、`inst.info`、`inst.downstreams`），和 finding.id 共用域前缀，不带命令名。每个 probe_id 登记在 `docs/queries.md` 的追溯表里。
- 每个 probe_id 标识一组结构化证据，可来自一条或多条 SQL、重复采样、本机 statfs 或已有事实的派生与复用。**列名和顺序属于契约**。例如 `check.domains` 是派生矩阵，`profile.db_delta` 来自采样差值。
- `rows` 是和 `columns` 对齐的数组；时长一律是秒（`*_s`），大小一律是字节（`*_bytes`），时间是带时区的 ISO 8601。
- `truncated` 是没显示的行数（修 GAP-4），0 表示没截断。
- `status`：
  - `ok`：采到了，`rows` 可以为空，表示"真的没有"。
  - `skipped`：想查但没查到（权限、超时、依赖的开关没开），`reason` 写明原因和具体开关。
  - `error`：SQL 报错，`reason` 带错误码。
  - `not_applicable`：这个 probe 在当前角色或环境下没有意义（如备库上查 2PC），`reason` 写明该去哪查。它**不参与 verdict**，也不同于 `skipped`。
- `status` 不是 `ok` 时，`rows` 为空数组，不能拿来判"没有问题"。

**redacted（部分降级）**：权限不足时 KES 不报错，而是把别人会话的部分列返回成 NULL 或 `<insufficient privilege>`（实测见 `docs/engineering.md` §3）。每个被遮蔽的列记一条：`probe_id`、`field`、`reason`、`rows_affected`（受影响的行数；聚合类 probe 按会话数计）。`reason` 目前有两种：`insufficient_privilege`（权限不足被遮蔽）；`track_activities_off`（那个会话自己关了活动跟踪，例如 `ALTER ROLE ... SET`，state 显示 `disabled`，而 kbdiag 自己的连接是开着的）。这两种行都不参与阈值判断；没有别的 WARN/FAIL 时 verdict 是 UNKNOWN。

**verdict 规则**
- 总体优先级为 **FAIL > WARN > UNKNOWN > OK**。只有无已确认告警且满足适用证据要求时才判 OK。
- 没有 WARN/FAIL，但命令依赖的 probe 是 `skipped`/`error`，或判定依赖的列被 `redacted`，verdict 为 UNKNOWN——没看全就不说 OK（原则 3）。
- `not_applicable` 不参与计算。
- `internal/rule/rule.go` 的 `rule.Defaults` 定义空闲事务、锁等待、事务、2PC 时长阈值（300、10、300、900 秒）。仅在相应命令提供参数时可覆盖。授权天数、磁盘使用率等由各自规则定义。

**check 覆盖契约**：`data["check.domains"]` 为派生矩阵（不是 SQL probe），由 17 个底层证据条目派生，固定十行。末行 indexes 用 `obj.indexes` 判断是否存在异常，钻取用 `kbdiag object index --invalid --all-schemas`。覆盖率不证明可恢复性（`recovery: unverified`）。域 `status` 为 `ok` / `skipped` / `error` / `redacted` / `not_applicable`；角色不适用的单项 probe 不算缺失，远程磁盘无法判定则域为 `not_applicable`、verdict UNKNOWN。缺失域与 FAIL/WARN 并存时整体保留最高 finding；矩阵 summary 明确标缺失 probe。

**其他约定**
- **evidence 字段名属于契约**：v0.2 的 finding 在 §5.2 登记，由契约测试强制；v0.1 的以 §5.1 示例为准，由 golden 固定。不另出 JSON schema 文件。场景测试的断言只能依赖登记过的字段
- **退出码**（全命令统一，不允许命令自定义；沿用 Nagios 约定便于接监控）：`0` OK，`1` WARN，`2` FAIL，`3` UNKNOWN（没能下结论），`64` 用法错误（需覆盖 cobra 默认的 1，避免与 WARN 撞码），`69` 连不上数据库
- **role**：只表示恢复角色，取自 `sys_is_in_recovery()`；不读 repmgr，不判断 standalone。repmgr 眼里的集群拓扑由 v0.2 的 `cluster` 命令给出，不进 context
- **stdout/stderr**：结果只进 stdout；日志、进度、调试信息只进 stderr
- **JSON 稳定性**：字段只增不改；finding.id 和 probe_id 一经发布不改名
- **输出语言**：工具输出的全部文字（help、finding 的 symptom 和 note、probe 的 reason、文本排版）一律英文，没有 `--lang`（用户 2026-09-26 定）

### 5.1 v0.1 各命令的 JSON 示例

示例按测试 VM 上的注入场景（`e2e/inject/`）构造，用来固定字段形状；pid、大小、路径等数值是示意，实际输出以 L2 golden 为准。

#### 示例：sessions

主库上有一个 idle in transaction 会话（`idle_txn` 注入）。JSON 的 `session.activity` 总是全部会话（后台进程、idle 会话都在），只受 `--limit` 影响；文本默认只给汇总和不是 idle 的客户端会话，`--all` 才列全部（2026-09-26 起）。

```json
{
  "command": "sessions",
  "verdict": "WARN",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "local", "user": "system", "collected_at": "2026-09-23T21:40:05+08:00"},
  "data": {
    "session.activity": {
      "status": "ok",
      "reason": null,
      "columns": ["pid", "usename", "datname", "application_name", "client_addr", "backend_type", "state", "backend_xid", "backend_xmin", "xact_age_s", "query_age_s", "state_age_s", "wait_event_type", "wait_event", "query", "client_port", "backend_age_s", "blocking_pids", "queryid"],
      "rows": [
        [236201, "system", "test", "kbdiag_inj_idle_txn", null, "client backend", "idle in transaction", 5855, 5855, 1830.4, 1830.4, 1830.4, "Client", "ClientRead", "select txid_current();", null, null, null, null],
        [236188, "system", "test", "ksql", "192.168.105.1", "client backend", "active", null, 5855, 0.2, 0.2, 0.2, null, null, "select * from orders where id = 42", null, null, null, null]
      ],
      "truncated": 0
    }
  },
  "findings": [
    {
      "id": "session.idle_in_txn",
      "level": "WARN",
      "symptom": "session 236201 has been idle in transaction for 1830s",
      "evidence": [{"probe_id": "session.activity", "fields": {"pid": 236201, "state": "idle in transaction", "state_age_s": 1830.4, "backend_xid": 5855}}],
      "cause": null,
      "next": [{"kind": "verify", "command": "kbdiag session 236201", "note": "which locks it holds, whether it blocks anyone"}]
    }
  ],
  "redacted": []
}
```

#### 示例：session

`session 236155`：一个被挡住的会话（`lock` 注入的 waiter）。

```json
{
  "command": "session",
  "verdict": "WARN",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "local", "user": "system", "collected_at": "2026-09-23T21:41:10+08:00"},
  "data": {
    "session.activity": {
      "status": "ok",
      "reason": null,
      "columns": ["pid", "usename", "datname", "application_name", "client_addr", "backend_type", "state", "backend_xid", "backend_xmin", "xact_age_s", "query_age_s", "state_age_s", "wait_event_type", "wait_event", "query", "client_port", "backend_age_s", "blocking_pids", "queryid"],
      "rows": [
        [236155, "system", "test", "kbdiag_inj_lock_waiter", null, "client backend", "active", null, 5860, 42.0, 42.0, 42.0, "Lock", "relation", "select count(*) from kbdiag_inj_lock;", null, null, null, null]
      ],
      "truncated": 0
    },
    "lock.list": {
      "status": "ok",
      "reason": null,
      "columns": ["pid", "locktype", "relation", "mode", "granted", "wait_s", "blocked_by"],
      "rows": [
        [236155, "relation", "public.kbdiag_inj_lock", "AccessShareLock", false, 42.0, [236153]]
      ],
      "truncated": 0
    }
  },
  "findings": [
    {
      "id": "lock.waiting",
      "level": "WARN",
      "symptom": "session 236155 has waited 42s for AccessShareLock on public.kbdiag_inj_lock, blocked by 236153",
      "evidence": [{"probe_id": "lock.list", "fields": {"waiter_pid": 236155, "blocker_pids": [236153], "relation": "public.kbdiag_inj_lock", "lock_mode": "AccessShareLock", "wait_s": 42.0}}],
      "cause": null,
      "next": [{"kind": "verify", "command": "kbdiag session 236153", "note": "what the blocking session is doing"}]
    }
  ],
  "redacted": []
}
```

#### 示例：locks

`lock` 注入：holder 持 AccessExclusiveLock，waiter 在等。JSON 记录直接阻塞者，文本按这些边展开多级链。每个等锁超过阈值的会话各出一条 `lock.waiting`；表里只列等锁的行，以及挡路会话在同一对象上持有的锁。

```json
{
  "command": "locks",
  "verdict": "WARN",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "local", "user": "system", "collected_at": "2026-09-23T21:41:12+08:00"},
  "data": {
    "lock.list": {
      "status": "ok",
      "reason": null,
      "columns": ["pid", "locktype", "relation", "mode", "granted", "wait_s", "blocked_by"],
      "rows": [
        [236153, "relation", "public.kbdiag_inj_lock", "AccessExclusiveLock", true, null, []],
        [236155, "relation", "public.kbdiag_inj_lock", "AccessShareLock", false, 44.0, [236153]]
      ],
      "truncated": 0
    }
  },
  "findings": [
    {
      "id": "lock.waiting",
      "level": "WARN",
      "symptom": "session 236155 has waited 44s for AccessShareLock on public.kbdiag_inj_lock, blocked by 236153",
      "evidence": [{"probe_id": "lock.list", "fields": {"waiter_pid": 236155, "blocker_pids": [236153], "relation": "public.kbdiag_inj_lock", "lock_mode": "AccessShareLock", "wait_s": 44.0}}],
      "cause": null,
      "next": [{"kind": "verify", "command": "kbdiag session 236153", "note": "what the blocking session is doing"}]
    }
  ],
  "redacted": []
}
```

#### 示例：txn

在备库上运行：长事务与复制槽 horizon 证据均已采集；2PC 部分 `not_applicable`（实测备库看不到主库的 2PC）。未采集复制槽时不能判为 OK。

```json
{
  "command": "txn",
  "verdict": "OK",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "standby", "location": "local", "user": "system", "collected_at": "2026-09-23T21:45:00+08:00"},
  "data": {
    "session.activity": {
      "status": "ok",
      "reason": null,
      "columns": ["pid", "usename", "datname", "application_name", "client_addr", "backend_type", "state", "backend_xid", "backend_xmin", "xact_age_s", "query_age_s", "state_age_s", "wait_event_type", "wait_event", "query", "client_port", "backend_age_s", "blocking_pids", "queryid"],
      "rows": [],
      "truncated": 0
    },
    "txn.prepared": {
      "status": "not_applicable",
      "reason": "a standby cannot see the primary's two-phase transactions: run kbdiag txn on the primary",
      "columns": ["gid", "owner", "database", "prepared_at", "age_s", "transaction"],
      "rows": [],
      "truncated": 0
    },
    "slot.list": {
      "status": "ok",
      "reason": null,
      "columns": ["slot_name", "slot_type", "active", "active_pid", "xmin", "catalog_xmin", "xmin_age", "restart_lsn", "retained_wal_bytes"],
      "rows": [],
      "truncated": 0
    }
  },
  "findings": [],
  "redacted": []
}
```

#### 示例：waits

用不授监控角色的 `kbdiag_ro` 连接：别人会话的等待事件被遮蔽，没法判断，所以 verdict 是 UNKNOWN。

```json
{
  "command": "waits",
  "verdict": "UNKNOWN",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "remote", "user": "kbdiag_ro", "collected_at": "2026-09-23T21:47:30+08:00"},
  "data": {
    "wait.summary": {
      "status": "ok",
      "reason": null,
      "columns": ["wait_event_type", "wait_event", "state", "sessions", "pids"],
      "rows": [
        [null, null, null, 7, [3120, 3121, 3125, 236153, 236155, 236188, 236201]],
        [null, null, "active", 1, [237010]]
      ],
      "truncated": 0
    }
  },
  "findings": [],
  "redacted": [
    {"probe_id": "wait.summary", "field": "wait_event_type", "reason": "insufficient_privilege", "rows_affected": 7},
    {"probe_id": "wait.summary", "field": "wait_event", "reason": "insufficient_privilege", "rows_affected": 7},
    {"probe_id": "wait.summary", "field": "state", "reason": "insufficient_privilege", "rows_affected": 7}
  ]
}
```

#### v2.5 lock 文本契约

- 首行使用 `lock <VERDICT>  <role>  <user>@<endpoint>[  db=<db>]  <timestamp>`。无等待且采集正常时第二行是 `No lock waits observed.`。采集失败显示原因。
- 告警先于 `SUMMARY`。根阻塞者按去重后的下游会话数、最长可见等待排序。等待中的 AccessExclusiveLock 挡住同对象上的后续请求时提示 DDL 队列，PID 0 提示 2PC，无法关联的 GID 写作 `?`。这些文本提示不改变阈值、判定和退出码。
- `ROOT BLOCKERS` 展示状态、可见事务时长、非普通后台类型、用户与来源、应用、持锁对象和可见 SQL。子节点按 PID 展示各请求与时长。`--tree` 补充等待者身份与 SQL。多父节点只在影响最大的父节点展开，列出其他父节点。环路标记回边并终止。未探测的等待者单列，与已探测但无可见阻塞者区分。
- `--limit` 限制文本展示的等待 PID 数，0 不限。PID 和 `--table` 按连通分量取交集，判定仍覆盖采集全域。跨库 `db.oid` 提供保留连接参数的 `lock -d db`。中文可见，控制字符转义。
- 仅非空 `waitstart` 给出精确时长。V8R6 和 V9R2 空起点逐行标 `<=… (est.)`，表示来自 `state_change` 的估计上界。被遮蔽的时间显示 `? (masked)`，隐藏事务时长与 SQL。JSON 保持 `locks`、`lock.list` 七列及 `lock.waiting` 证据结构，估算依据写入 symptom。

#### v2.5 status 文本示例

同步主库，全部可见。

```text
status OK  primary  system@local:54321  db=kingbase  2026-09-26 18:28:09+08
KES V008R006C009B0014  database_mode=oracle  up=5d20h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data

connections  6/97 (max 100, reserved 3, incl self)
clients      0 (excl self)
replication  node2  192.168.105.11  streaming  quorum  sync=1/1  replay_gap=0 B
data_disk    7% used  185 GB avail
databases    5  total=382 MB
```

主库同步候选不足，存在长事务与锁等待。

```text
status WARN  primary  system@local:54321  db=kingbase  2026-09-26 18:28:09+08
WARN  sync candidates=0/1  synchronous_commit=remote_apply
WARN  oldest_xact=1h32m  state=idle in transaction  threshold=5m

KES V008R006C009B0014  database_mode=oracle  up=5d20h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data
connections  86/97 (max 100, reserved 3, incl self)
clients      80 (excl self)  active=21  idle-in-txn=3  idle=56
active_wait  no_wait=9  Lock=12  top=Lock:transactionid (10/12)
lock_wait    max=47s  source=sys_locks.waitstart
replication  downstreams=0  synchronous_standby_names=ANY 1 (node2)
data_disk    7% used  185 GB avail
wal_disk     58% used  42 GB avail
databases    5  total=382 MB

NEXT
  kbdiag ha repl
  kbdiag lock
```

备库接收超时。本机回放差距为零不能证明已追平主库。

```text
status WARN  standby  system@local:54321  2026-09-26 18:28:10+08
WARN  WAL receiver stale: last_msg=47s > wal_receiver_timeout=30s
      Primary-to-standby gap unknown.

KES V008R006C009B0014  up=3d2h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data
connections  3/97 (max 100, reserved 3, incl self)
clients      0 (excl self)
receiver     streaming  from=192.168.105.10:54321  slot=repmgr_slot_2
replay       paused=no  replay_gap=0 B
data_disk    6% used  187 GB avail
databases    5  total=382 MB

NEXT
  kbdiag ha repl
```

#### v2.5 status 新增证据与判定

新增检查参与整体 verdict，升级后同一实例的退出码可能改变。异常按 FAIL > WARN > UNKNOWN 合并，缺测不覆盖已确认的告警，`not_applicable` 不参与判定。原 JSON 列保持不变。

- `wait.summary.meta.oldest_xact_s` 和 `oldest_xact_state` 来自同一次活动快照中最老的可见客户端事务，排除诊断连接、后台、禁用跟踪及权限遮蔽的会话。未观测到事务时省略这两个键。有遮蔽时仅报告可见范围，不能据此排除更老事务。
- `status.lock_wait` 只针对上述快照中 `active` 且 `wait_event_type=Lock` 的客户端 PID。没有目标或内核无 `sys_locks.waitstart` 能力时为 `not_applicable`。以初始 PID 数为分母，只计算仍在等待且起点可见的 PID。部分覆盖标 `max_observed`，全缺标 unknown，两者均降级 UNKNOWN。不得用事务或会话状态开始时间替代。
- `status.wal_disk` 只判本机独立 WAL 文件系统。与数据目录同盘时由 `inst.disk` 统一判定，同盘和远程连接均将 WAL 盘标为 `not_applicable`。
- `repl.sync`、`slot.list`、`archive.status` 复用同步候选不足、非活跃槽、归档失败及空操作命令告警。同步配置可解析且要求同步、下游信息完整时，`repl.sync.meta` 给出 `available` 和 `required`。先判定再将 `status` 报告的 `archive_command` 强制置为 null，识别出的空操作仍报 `archive.noop`。不采 `archive.ready`，不扫描 WAL 目录。

#### 示例：status

以下主备 JSON 样例保留历史字段子集。除上节新增证据外，当前 `status` 还返回 `license.info`、`repl.replay`、`wait.summary` 和 `repl.downstreams`，判定还覆盖授权、本地磁盘、回放暂停和活动可见性。

node1（主库），2026-09-26 18:28 实采（chronicle/2026-09-26.md）。`inst.info.version` 是短版本号，完整的 `version()` 不再输出；`usable_connections` = `max_connections - superuser_reserved_connections`；`inst.downstreams` 每个备库一行，`sync_state` 保留原值（repmgr 下是 `quorum`）；`inst.disk` 的 `used_bytes + avail_bytes` 小于 `total_bytes`，差值是给 root 保留的块，和 df 一致。文本输出另有排版（大小、时长换成人能读的单位），JSON 保留字节和秒。

```json
{
  "command": "status",
  "verdict": "OK",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "local", "user": "system", "collected_at": "2026-09-26T18:28:09+08:00"},
  "data": {
    "inst.info": {
      "status": "ok",
      "reason": null,
      "columns": ["version", "start_time", "uptime_s", "connections", "max_connections", "superuser_reserved_connections", "data_directory", "port", "usable_connections"],
      "rows": [
        ["V008R006C009B0014", "2026-09-20T22:19:13+08:00", 504535.0, 6, 100, 3, "/home/kingbase/cluster/install/kingbase/data", 54321, 97]
      ],
      "truncated": 0
    },
    "inst.downstreams": {
      "status": "ok",
      "reason": null,
      "columns": ["application_name", "client_addr", "state", "sync_state"],
      "rows": [["node2", "192.168.105.11", "streaming", "quorum"]],
      "truncated": 0
    },
    "inst.upstream": {
      "status": "not_applicable",
      "reason": "primary",
      "columns": ["status", "sender_host", "sender_port", "slot_name", "last_msg_age_s", "wal_receiver_timeout_s", "received_tli"],
      "rows": [],
      "truncated": 0
    },
    "inst.databases": {
      "status": "ok",
      "reason": null,
      "columns": ["datname", "size_bytes"],
      "rows": [["esrep", 15614003], ["kingbase", 15024179], ["mydb", 14877187], ["security", 14844419], ["test", 340459571]],
      "truncated": 0
    },
    "inst.disk": {
      "status": "ok",
      "reason": null,
      "columns": ["total_bytes", "used_bytes", "avail_bytes"],
      "rows": [[213452304384, 15089946624, 198362357760]],
      "truncated": 0
    }
  },
  "findings": [],
  "redacted": []
}
```

#### 示例：status（备库）

node2（备库），同一次采集。`inst.upstream` 没有 repmgr 节点名，只有上游地址；`last_msg_age_s` 超过 `wal_receiver_timeout_s`（服务器自己的线：正常的接收进程在一半时就向主库要回复，满了就重连）而状态仍是 `streaming` 时报 WARN（用户 2026-09-27 选 B）；空闲时 8 秒是正常值。`wal_receiver_timeout_s` 为 0 表示关闭，不判。

```json
{
  "command": "status",
  "verdict": "OK",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "standby", "location": "local", "user": "system", "collected_at": "2026-09-26T18:28:10+08:00"},
  "data": {
    "inst.info": {
      "status": "ok",
      "reason": null,
      "columns": ["version", "start_time", "uptime_s", "connections", "max_connections", "superuser_reserved_connections", "data_directory", "port", "usable_connections"],
      "rows": [
        ["V008R006C009B0014", "2026-09-23T15:44:58+08:00", 268991.0, 3, 100, 3, "/home/kingbase/cluster/install/kingbase/data", 54321, 97]
      ],
      "truncated": 0
    },
    "inst.upstream": {
      "status": "ok",
      "reason": null,
      "columns": ["status", "sender_host", "sender_port", "slot_name", "last_msg_age_s", "wal_receiver_timeout_s", "received_tli"],
      "rows": [["streaming", "192.168.105.10", 54321, "repmgr_slot_2", 8.0, 30.0, 3]],
      "truncated": 0
    },
    "inst.downstreams": {
      "status": "ok",
      "reason": null,
      "columns": ["application_name", "client_addr", "state", "sync_state"],
      "rows": [],
      "truncated": 0
    },
    "inst.databases": {
      "status": "ok",
      "reason": null,
      "columns": ["datname", "size_bytes"],
      "rows": [["esrep", 15614003], ["kingbase", 15024179], ["mydb", 14877187], ["security", 14844419], ["test", 340459571]],
      "truncated": 0
    },
    "inst.disk": {
      "status": "ok",
      "reason": null,
      "columns": ["total_bytes", "used_bytes", "avail_bytes"],
      "rows": [[213452304384, 12501807104, 200950497280]],
      "truncated": 0
    }
  },
  "findings": [],
  "redacted": []
}
```

备库未观测到 WAL 接收进程时，findings 为：

```text
{"id": "inst.upstream", "level": "WARN",
 "symptom": "no WAL receiver on this standby. Primary-to-standby gap unknown.",
 "evidence": [{"probe_id": "inst.upstream", "fields": {"status": null}}],
 "cause": null,
 "next": [{"kind": "verify", "command": "kbdiag ha slots", "note": "run on the primary: is this standby's slot inactive?"}]}
```

有接收进程但状态不是 `streaming` 时，symptom 写出状态，evidence 字段为 `status`、`sender_host`、`sender_port`、`slot_name`。状态是 `streaming` 但 `last_msg_age_s` 超过 `wal_receiver_timeout_s`时，evidence 字段另加 `last_msg_age_s`、`wal_receiver_timeout_s`。`inst.connections`（FAIL）的 evidence 字段为 `connections`、`max_connections`、`superuser_reserved_connections`。

#### 示例：slots

`slot` 注入：备库 walreceiver 被暂停后，主库上的物理槽变成非活跃，而且 xmin 还压着视界。

```json
{
  "command": "slots",
  "verdict": "WARN",
  "context": {"version": "KingbaseES V008R006C009B0014", "role": "primary", "location": "local", "user": "system", "collected_at": "2026-09-23T21:52:40+08:00"},
  "data": {
    "slot.list": {
      "status": "ok",
      "reason": null,
      "columns": ["slot_name", "slot_type", "active", "active_pid", "xmin", "catalog_xmin", "xmin_age", "restart_lsn", "retained_wal_bytes"],
      "rows": [
        ["repmgr_slot_2", "physical", false, null, 5859, null, 14, "0/A4013160", 50331648]
      ],
      "truncated": 0
    }
  },
  "findings": [
    {
      "id": "slot.inactive",
      "level": "WARN",
      "symptom": "replication slot repmgr_slot_2 is inactive, retaining 48 MB WAL, xmin 5859 holding back the vacuum horizon. Check the downstream subscriber/consumer on its own host; downstream address unknown.",
      "evidence": [{"probe_id": "slot.list", "fields": {"slot_name": "repmgr_slot_2", "active": false, "xmin": 5859, "catalog_xmin": null, "retained_wal_bytes": 50331648}}],
      "cause": null,
      "next": []
    }
  ],
  "redacted": []
}
```

### 5.2 v0.2 各命令的列契约

xmin 归因（Kevin 批准 1A + 2A + 3A）：只在普通 `txn` 顶部显示 HORIZON / HOLDERS / HORIZON COVERAGE。`txn.feedback` 串行采集全量 `sys_stat_replication.backend_xmin::text`，不受显示上限影响，不调用 snapshot 函数。会话排除诊断连接；XID 按 Identify 的 4/8 字节能力比较（V8 回绕、V9R2 数值），新增 XID 字段均为十进制字符串，未知 null，集合为空时 []。

`oldest_observed_xid` 包括全部来源；`user_table_candidate_xid` 排除 catalog_xmin；`catalog_candidate_xid` 仅来自 catalog_xmin。HOLDERS 分别记录 backend_xid/2PC 的 owner、backend_xmin 的 snapshot_reference、slot_retainer、feedback_retainer，包含同值的所有候选；候选不证明死元组滞留，也不宣称唯一根因。`scope=primary_cleanup`；`coverage=complete/partial`，`missing_sources` 列出未采来源或实际遮蔽字段。反馈的 NULL state 记列遮蔽，单独 NULL xmin 表示无反馈值而非遮蔽。

摘要只沿用事务、2PC、槽位既有阈值，无独立 horizon FAIL 门限；主库缺失使 OK 降 UNKNOWN，已确认 WARN/FAIL 优先。备库摘要恒 UNKNOWN，显式列出主库槽位/反馈与不可见 2PC；普通 txn 顶层沿用本地既有判定，txn --gid 仍 UNKNOWN/3。vacuum/freeze 仅条件性 NEXT 跳转，无新增采集。串行跨来源采样非原子，结果仅代表观测候选。

v0.2 的命令不再逐条写 JSON 示例（形状和 5.1 相同），这里登记 probe 的列和 finding 的 evidence 字段，是契约；golden 和 e2e 只能依赖这里登记过的字段。

| probe_id | 命令 | columns |
|---|---|---|
| `space.disk` | space | `path_kind`（data_directory / wal / tablespace）、`path`、`total_bytes`、`used_bytes`、`avail_bytes` |
| `space.wal` | space | `files`、`bytes`、`max_wal_size_bytes`、`wal_keep_bytes`、`wal_segment_bytes` |
| `space.tablespaces` | space | `spcname`、`location`（默认表空间为空串）、`size_bytes`（看不到时 NULL，记 `redacted[]`） |
| `freeze.databases` | freeze | `datname`、`datfrozenxid`、`xid_age`、`datminmxid`、`mxid_age`、`datallowconn` |
| `freeze.tables` | freeze | `relation`（schema 限定）、`relkind`、`relfrozenxid`、`xid_age`、`relminmxid`、`mxid_age`、`heap_bytes_est`（relpages × block_size） |
| `freeze.limits` | freeze | `autovacuum_freeze_max_age`、`autovacuum_multixact_freeze_max_age`、`vacuum_freeze_table_age` |
| `vacuum.tables` | vacuum | `schemaname`、`relname`、`n_live_tup`、`n_dead_tup`、`reltuples`（float4）、`reloptions`（原样的 `name=value` 数组，没有时为 `[]`）、`last_vacuum_age_s`、`last_autovacuum_age_s`（NULL 表示从没做过）、`vacuum_count`、`autovacuum_count`、`last_analysis_age_s`（手动与自动分析中最近一次，NULL 表示无记录） |
| `vacuum.progress` | vacuum | `pid`、`datname`、`relation`（当前库是名字，别的库是 oid）、`phase`（看不到时 NULL，记 `redacted[]`）、`heap_blks_total`、`heap_blks_scanned`、`is_autovacuum`、`xact_age_s` |
| `vacuum.settings` | vacuum | `autovacuum`、`track_counts`、`autovacuum_vacuum_threshold`、`autovacuum_vacuum_scale_factor`、`autovacuum_naptime_s`、`autovacuum_max_workers` |
| `status.wal_disk` | status | `total_bytes`、`used_bytes`、`avail_bytes`（文件系统身份无法确认时降级 UNKNOWN，保留已采数据盘） |
| `status.lock_wait` | status | `max_wait_s`（无实测值时 null）、`covered`（测得的 PID 数）、`total`（初始 PID 数） |
| `archive.status` | archive | `archive_mode`、`archive_command`、`archive_timeout_s`、`archived_count`、`last_archived_wal`、`last_archived_time`、`last_archived_age_s`、`failed_count`、`last_failed_wal`、`last_failed_time`、`last_failed_age_s`、`stats_reset` |
| `archive.ready` | archive | `ready`、`done`、`oldest_ready_age_s`（没有 `.ready` 时 NULL）；只展示 |
| `params.changed` | params | `name`、`setting`、`unit`、`source`、`sourcefile`、`sourceline`（这两列看不到时 NULL，记 `redacted[]`）、`boot_val`、`reset_val`、`context`、`pending_restart` |
| `repl.downstreams` | repl | `pid`、`application_name`、`client_addr`、`state`、`sync_state`、`sync_priority`、`sent_lsn`、`write_lsn`、`flush_lsn`、`replay_lsn`、`sent_lag_bytes`、`flush_lag_bytes`、`replay_lag_bytes`（落后本节点当前位置，备库上按收到和回放中较远的那个）、`write_lag_s`、`flush_lag_s`、`replay_lag_s`（空闲追平时 NULL）、`reply_age_s` |
| `repl.sync` | repl | `synchronous_standby_names`、`synchronous_commit` |
| `repl.replay` | repl | `receive_lsn`、`replay_lsn`、`replay_gap_bytes`、`last_replay_age_s`（主库空闲时也会涨，只展示）、`replay_paused` |
| `cluster.nodes` | cluster | `node_id`、`node_name`、`type`、`upstream_node_id`、`active`、`priority`、`location`、`slot_name`、`is_local`（不采 conninfo：可能带密码） |
| `cluster.events` | cluster | `node_id`、`event`、`successful`、`event_time`、`event_age_s`、`details`（最近 20 条，这是 probe 的定义，不算截断） |
| `cluster.sync` | cluster | `conf_path`（本节点的 repmgr.conf：`sys_bindir/../etc/repmgr.conf`）、`synchronous`（文件里配的，没写时 NULL）、`synchronous_standby_names`（主库当前值，repmgrd 清空后实测是空串）；只在主库、本机运行时读，备库上 `not_applicable`，远程运行 skipped |
| `object.tables` | top-objects | `schemaname`、`relname`、`relkind`、`total_bytes`、`table_bytes`（堆，含 FSM/VM：`pg_table_size` 减 TOAST，三部分加起来等于总大小）、`index_bytes`、`toast_bytes`（没有 TOAST 表时 NULL）、`reltuples`（估算） |
| `object.indexes` | top-objects | `schemaname`、`relname`、`table_name`、`bytes` |
| `table.info` | table | `oid`、`schemaname`、`relname`、`relkind`、`relpersistence`、`reltuples`、`relpages`、`reloptions`、`xid_age`、`mxid_age`（没有 frozen xid 时 NULL）；不调大小函数，元数据查询仅持系统目录 `AccessShareLock`；找不到时 0 行 |
| `table.size` | table | `total_bytes`、`table_bytes`（堆，含 FSM/VM，同 `object.tables`）、`index_bytes`、`toast_bytes`；大小函数加锁，表被独占锁住时 lock_timeout 上 skipped；显式 `--catalog-only` 时跳过大小函数（`not_applicable`，`meta.mode="catalog-only"` 携带 `relpages` 估算） |
| `table.stats` | table | `n_live_tup`、`n_dead_tup`、`n_mod_since_analyze`、`last_vacuum_age_s`、`last_autovacuum_age_s`、`last_analyze_age_s`、`last_autoanalyze_age_s`、`vacuum_count`、`autovacuum_count`、`analyze_count`、`autoanalyze_count`、`seq_scan`、`seq_tup_read`、`idx_scan`、`idx_tup_fetch`、`n_tup_ins`、`n_tup_upd`、`n_tup_del`、`n_tup_hot_upd`、`heap_blks_read`、`heap_blks_hit`、`idx_blks_read`、`idx_blks_hit` |
| `table.indexes` | table | `indexrelname`、`definition`、`bytes`（`table.size` 没读到时 NULL：索引被独占锁着；`--catalog-only` 时用 `relpages * block_size` 估算并跳过 `pg_get_indexdef`）、`is_unique`、`is_primary`、`is_valid`、`idx_scan`（备库上 NULL） |
| `sql.top` | top | `queryid`、`username`、`datname`、`calls`、`total_exec_s`、`mean_exec_s`、`max_exec_s`（毫秒换成秒）、`rows`、`shared_blks_hit`、`shared_blks_read`、`temp_blks_written`、`query`（看不到时 `<insufficient privilege>`、queryid 为 NULL，记 `redacted[]`）；行按 `--by` 排 |
| `progress.list`、`progress.checkpoint` | progress | 两个 probe 同一组列（KES 自己的 checkpoint 视图单独一个，它出错时其余照常）：`pid`、`command`、`datname`、`relation`（当前库是名字，别的库是 oid）、`phase`（看不到时 NULL，记 `redacted[]`）、`done`、`total`、`unit`（blocks、tuples 或 buffers）、`running_s`、`waiting_lockers` |
| `checkpoint.stats` | checkpoint | `checkpoints_timed`、`checkpoints_req`、`checkpoint_write_s`、`checkpoint_sync_s`（毫秒换成秒）、`buffers_checkpoint`、`buffers_clean`、`maxwritten_clean`、`buffers_backend`、`buffers_backend_fsync`、`buffers_alloc`、`stats_reset`、`stats_reset_age_s` |
| `checkpoint.last` | checkpoint | `checkpoint_time`、`checkpoint_age_s`、`checkpoint_lsn`、`redo_lsn`、`redo_wal_file` |
| `checkpoint.settings` | checkpoint | `checkpoint_timeout_s`、`max_wal_size_bytes`、`checkpoint_completion_target`、`checkpoint_warning_s`、`log_checkpoints` |
| `wal.position` | wal | `in_recovery`、`lsn`（主库是写入位置，备库是回放位置）、`wal_file`（备库上 NULL） |
| `seq.list` | seq | `schemaname`、`sequencename`、`data_type`、`start_value`、`min_value`、`max_value`、`increment_by`、`cycle`、`cache_size`、`last_value`（从没调用过或看不到时 NULL）、`readable`（有没有 SELECT/USAGE：分开这两种 NULL） |
| `check.domains` | check | `domain`、`status`、`verdict`、`summary`、`drilldown`（派生覆盖矩阵，无 SQL） |
| `license.info` | license | `valid_days`（-2 永久；其他负数已过期；否则剩余天数）、`file`、`product`、`edition`、`product_version`、`produced_on`、`validity_period`、`floating_base`、`mac`、`max_connections` |
| `slot.detail` | slots（v2.1 定点钻取） | `slot_name`、`plugin`、`slot_type`、`database`、`temporary`、`active`、`active_pid`、`xmin`、`catalog_xmin`、`xmin_age`、`restart_lsn`、`confirmed_flush_lsn`、`retained_wal_bytes`、`wal_status`（不支持版本按能力缺失说明，不记 `redacted[]`）；未找到保留 `Status=ok`、`Rows=[]`、`Verdict=UNKNOWN` |
| `txn.feedback` | txn | `pid`、`backend_xmin`（十进制字符串或 null）、`state` |
| `txn.horizon` | txn | `verdict`、`scope`、`oldest_observed_xid`、`user_table_candidate_xid`、`catalog_candidate_xid`、`coverage`、`missing_sources` |
| `txn.horizon_holders` | txn | `xid`、`kind`、`source`、`identity`、`scope` |
| `txn.target` | txn（v2.1 定点钻取） | `target_kind`、`target_xid`（十进制字符串，保留 64 位精度）、`target_gid`（原始不裁剪）、`match_kind`（`owner`/`horizon_reference`/`none`）、`owner_pids`、`horizon_refs`、`prepared_gid`、`prepared_owner`、`prepared_database`、`prepared_age_s`、`blocking_pids`、`blocked_by_pids`（派生定位摘要探针：无论命中或未命中始终保留 1 行） |
| `txn.long` | txn（v2.1 定点钻取筛选） | 复用 `session.activity` 列集（按 `--xid`/`--gid` 归属者过滤后的长事务行） |
| `obj.summary` | object / object summary | `schema`、`object_type`、`partition_role`、`objects`、`estimated_bytes`、`exact_bytes`（文本模式另展示 `total` 与 `empty schemas`；`status="ok"` 时在可选 `meta.empty_schemas` 暴露按字典序排列的零统计关系对象 schema 列表，无则为 `[]`，非 `ok` 省略；该列表仍可能含视图/函数/类型，不代表可安全删除） |
| `obj.partition.summary`、`obj.partition.nodes` | object partition | `oid`、`parent_oid`、`schema`、`name`、`role`（`root`/`branch`/`leaf`）、`level`、`strategy`、`keys`、`default_oid`、`has_default`、`depth`、`direct`、`second`、`branches`、`leaves`、`out_of_scope_leaves`、`cross_schema`、`estimated_heap_bytes`、`scope_heap_bytes`（低锁目录，零重复计容，跨 schema 缺失叶子强制降级 `UNKNOWN`） |
| `obj.partition.schemas` | object partition | `schema`、`leaves`、`estimated_heap_bytes`、`out_of_scope`（按叶子 schema 分组的容量分布） |
| `obj.partition.bounds` | object partition（`--bounds`） | `oid`、`bound`（经低锁 `pg_get_expr(c.relpartbound, 0::oid)` 采集，单条异常降级标注） |
| `obj.tables` | object table | `oid`、`schema`、`name`、`relkind`、`partition_role`、`estimated_bytes`、`subtree_bytes`、`exact_bytes`、`estimated_rows`、`live_tuples`、`dead_tuples`、`seq_scan`、`idx_scan` |
| `obj.indexes` | object index | `oid`、`schema`、`name`、`table_schema`、`table_name`、`partition_role`、`estimated_bytes`、`exact_bytes`、`idx_scan`、`is_primary`、`is_unique`、`is_valid`、`is_ready`、`is_live` |
| `obj.index.detail` | object index（v2.1 定点钻取） | `oid`、`schema`、`index_name`、`table_schema`、`table_name`、`table_oid`、`access_method`、`tablespace`、`estimated_bytes`、`exact_bytes`、`estimated_rows`、`idx_scan`、`idx_tup_read`、`idx_tup_fetch`、`table_seq_scan`、`table_idx_scan`、`is_primary`、`is_unique`、`is_valid`、`is_ready`、`is_live`、`stats_reset`、`indexdef`（备库扫描列保留 `NULL`；未找到或同名歧义保留 `Status=ok`、`Rows=[]`、`Verdict=UNKNOWN`） |
| `sql.show` | sql show | `queryid`、`username`、`datname`、`calls`、`total_exec_s`、`mean_exec_s`、`max_exec_s`、`rows`、`shared_blks_hit`、`shared_blks_read`、`temp_blks_written`、`query`、`dbid`、`userid`、`queryid_str` |
| `sql.show.active` | sql show | `dbid`、`userid`、`queryid`、`queryid_str`、`pid`、`query_age_s`、`wait_event_type`、`wait_event` |
| `profile.window` | profile（v2.2 有界增量窗口，派生窗口元数据，无单条汇总 SQL） | `requested_duration_s`、`elapsed_s`、`completion`、`samples_requested`、`samples_completed`、`samples_missed`、`wal_role`、`wal_bytes`、`wal_bytes_per_s`、`track_activities`、`track_io_timing`、`track_counts` |
| `profile.db_delta` | profile（v2.2 数据库计数器增量，按 `datid` 配对并核验 `stats_reset`） | `datid`、`datname`、`valid`、`invalid_reason`、`numbackends`、`peak_backends`、`xact_commit`、`xact_rollback`、`blks_hit`、`blks_read`、`hit_ratio`、`tup_returned`、`tup_fetched`、`tup_inserted`、`tup_updated`、`tup_deleted`、`conflicts`、`temp_files`、`temp_bytes`、`deadlocks`、`blk_read_s`、`blk_write_s`（毫秒换算为秒；`track_io_timing=off` 或无效窗口时为 NULL） |
| `profile.waits` | profile（v2.2 实例级等待采样观测，排除诊断连接自身） | `wait_event_type`、`wait_event`、`state`、`sample_observations`、`peak_sessions`、`max_wait_age_s` |
| `inst.identity` | server（派生自 Identify） | `full_version`、`server_version_num`、`database_mode`、`role` |
| `maint.scope` | maint.summary | `table_database`、`table_schemas`、`database_freeze_scope`（派生，schema 仅限制表级范围） |

父表 NEXT 优先选择跨 schema 的直接子分区，要求有 schema USAGE 且 schema 和分区名均为可打印 ASCII（32–126）。若仅有中文名等不满足条件的子分区，只提示检查权限和名称，不生成直达命令。

**分区容量与精确候选**：`obj.tables` 的 `subtree_bytes` 为所选 schema 内可连接的本地表分区（p → p/r，不含外部存储、普通继承）目录表页估算（含本体，父表本体按 0；上下级不可累加），不代表整树物理总量。`exact_bytes` 仅测本关系的 `pg_table_size`。先按过滤条件和 `--by` 选择物理候选，失败计入尝试次数，`--limit` 只裁展示。JSON `meta` 增加 `subtree_scope=selected_schemas`、`subtree_basis=catalog_table_pages`、`schemas`、`all_schemas`、全范围 `incomplete_subtrees` 与当前显示行的 `visible_incomplete_oids`。缺子边向祖先传播，标 `obj.subtree.incomplete` 并降级 UNKNOWN。兼容命令 `top-objects --exact` 两榜分别用 `meta.candidates`、`meta.missing` 标识候选数及必需大小为 NULL 的数量，保留已测值，缺测降级 UNKNOWN；无 TOAST 的可空字段不算缺测。表和索引估算缺测同样记录，`meta.exact` 区分测量模式。

| finding.id | 级别 | 命令 | evidence 字段 |
|---|---|---|---|
| `status.oldest_xact` | WARN（≥ 300 秒） | status | `oldest_xact_s`、`state`、`threshold_s`（来源 `wait.summary`） |
| `status.wal_disk` | WARN（≥ 90%）/ FAIL（≥ 95%） | status | `used_bytes`、`avail_bytes`、`total_bytes` |
| `inst.connections` | FAIL | status/check | `connections`、`max_connections`、`superuser_reserved_connections` |
| `txn.long` | WARN | txn/check | `pid`、`state`、`xact_age_s`、`backend_xid`、`backend_xmin` |
| `space.disk_full` | FAIL（数据目录或 WAL 目录所在文件系统的可用空间 < 一个 WAL 段） | space | `paths`（这个文件系统上的数据目录和 WAL 目录）、`avail_bytes`、`total_bytes`、`wal_segment_bytes` |
| `freeze.database_age` | WARN（≥ `autovacuum_freeze_max_age` 或 multixact ≥ `autovacuum_multixact_freeze_max_age`）/ FAIL（xid 年龄 ≥ 2^31−1−100 万，或 multixact 年龄 ≥ 2^31−1−100） | freeze | `datname`、`xid_age`、`mxid_age`、`autovacuum_freeze_max_age`、`autovacuum_multixact_freeze_max_age`（没采到时为 null） |
| `freeze.table_age` | 同 `freeze.database_age` | table | `schemaname`、`relname`、`xid_age`、`mxid_age` |
| `vacuum.disabled` | WARN | vacuum、table | `autovacuum`、`track_counts` |
| `vacuum.table_disabled` | WARN | vacuum、table | `schemaname`、`relname`、`n_dead_tup`、`reltuples`、`threshold` |
| `archive.failing` | WARN | archive | `archive_mode`、`failed_count`、`last_failed_wal`、`last_failed_time`、`archived_count`、`last_archived_wal`、`last_archived_time` |
| `params.pending_restart` | WARN | params | `name`、`setting`、`sourcefile`、`sourceline`、`context` |
| `repl.sync_short` | WARN | repl | `synchronous_standby_names`、`synchronous_commit`、`required`、`candidates`（服务器算作同步候选的应用名） |
| `repl.replay_paused` | WARN | repl | `replay_paused`、`receive_lsn`、`replay_lsn`、`replay_gap_bytes` |
| `cluster.primaries` | WARN | cluster | `primaries` |
| `cluster.inactive` | WARN | cluster | `node_id`、`node_name`、`type`、`active` |
| `cluster.role_mismatch` | WARN | cluster | `node_id`、`node_name`、`type`、`role` |
| `cluster.detached` | WARN | cluster | `node_id`、`node_name`、`upstream_node_id` |
| `cluster.sync_degraded` | WARN | cluster | `synchronous`、`synchronous_standby_names`、`conf_path` |
| `seq.exhausted` | FAIL | seq | `schemaname`、`sequencename`、`data_type`、`last_value`、`min_value`、`max_value`、`increment_by` |
| `license.expired` | FAIL | license | `valid_days`、`file`、`edition` |
| `license.expiring` | WARN | license | `valid_days`、`file`、`edition` |
| `slot.not_found` | OK（配 UNKNOWN verdict） | slots `<name>` | `slot_name` |
| `slot.wal_lost` | WARN（`unreserved`）/ FAIL（`lost`） | slots `<name>` | `slot_name`、`wal_status`、`retained_wal_bytes` |
| `obj.index_invalid` | WARN | object index `<name>` | `oid`、`schema`、`name`、`is_valid`、`is_ready`、`is_live` |
| `obj.index_not_found` / `obj.index_ambiguous` / `obj.index_exact_partial` | OK（配 UNKNOWN verdict） | object index `<name>` | `target` / `candidates` / `oid` |
| `txn.not_found` / `txn.gid_standby_na` | OK（配 UNKNOWN verdict） | txn `--xid`/`--gid` | `target_kind`、`target_xid`、`target_gid` |
| `txn.prepared_blocker_ambiguous` | OK（配 UNKNOWN verdict） | txn `--gid` | `pid`、`blocked_by`、`relation`、`locktype` |
| `profile.deadlocks` | WARN | profile | `datname`、`deadlocks`、`elapsed_s` |
| `profile.temp_spill` | WARN | profile | `temp_bytes`、`temp_bytes_per_s`、`temp_files`、`elapsed_s` |
| `profile.lock_waits` | WARN | profile | `wait_samples`、`max_wait_age_s`、`peak_waiters`、`elapsed_s` |

## 6. 功能性需求（当前实现与演进状态）

| 编号 | 需求 | 验收（对应 DS / GAP） | 当前状态（2026-12-06） |
|---|---|---|---|
| F-01 | 连接：本地 socket（兼容 `.s.KINGBASE.<port>` 命名）/ TCP + SCRAM | 两种方式都能在测试 VM 上连通 | 已实现（`-W` 前置校验 + `scram-sm3` 指引） |
| F-02 | 角色识别：primary/standby（`sys_is_in_recovery()`），外加每个下游备库（`inst.downstreams`）和备库的上游（`inst.upstream`） | 备库上不适用的 probe 标 `not_applicable` 而非报错；repmgr 状态 v0.2 起 | 已实现 |
| F-03 | 连接族 | DS-01~04；DS-04 对照组（持排他锁的 idle-in-txn）**不得**被标记为可安全终止 | 已实现（`session` / `status`，只读不终止） |
| F-04 | 锁族：多级阻塞链、按等待时长分级、DDL 专项建议 | DS-05~09；修 GAP-1/2/3 | 已实现：`lock --tree` 多级阻塞链、DDL 队列标注与定点钻取 |
| F-05 | SQL 族：Top N 截断必须提示"还有 M 条未显示" | DS-10/11/15；修 GAP-4 | 已实现：`sql top` 截断提示、全实例作用域说明与 `sql show` |
| F-06 | 等待 + 主机负载：区分"累计值"和"当前值"，读 `/proc` 给 CPU/IO 实时指标 | DS-12~14；修 GAP-5/8 | 已实现：`sql top` 标明累计值，`profile` 提供有界时间窗增量采样（`v2.2.0`） |
| F-07 | vacuum 族：膨胀、停滞原因（关联阻挡 xmin 的会话）、冻结余量 | DS-17~19；修 GAP-6 | 部分：冻结余量（`freeze`）、停滞原因指向 `txn`/`slots`；深度膨胀分析待后续 |
| F-08 | WAL 族 | DS-16/22 | 已实现：`wal`、`wal archive`、`slots`、`space` |
| F-09 | HA 族：延迟、断连原因提示（崩溃 vs 网络）、切换就绪检查 | DS-20~24；修 GAP-7 | 已实现：`repl`、`cluster` 覆盖复制状态与 repmgr 角色/同步核对 |
| F-10 | 综合巡检与跨域关联 | 10 域聚合 + 因果跳转 | 已实现：`check` 10 域健康检查 + 零 JS 离线 HTML |
| F-11 | `kill`：终止会话 | — | 已弃用（按 `docs/PLAN.md` 铁律永不执行写操作） |
| F-12 | 采集快照导出/回放：`--dump-facts` / `--from-facts` | DS-12~14 | 未做（现有场景可直接在 V8/V9R2 注入） |

## 7. 非功能性需求

| 编号 | 需求 | 指标 | 当前状态（2026-12-06） |
|---|---|---|---|
| N-01 | 部署 | 单文件静态二进制，linux/amd64 + linux/arm64，不依赖 glibc 版本/libpq | 已实现 |
| N-02 | 自身开销 | 只占 1 个诊断连接；`lock_timeout` 500ms；`--timeout` 默认 10s（单条 SQL 上限），`--total-timeout` 默认 30s（含 `-W` 提示在内的整条命令总预算）；超限时未采到的探针记 `skipped` 而不假装 OK | 已实现（`--timeout` 10s + `--total-timeout` 30s + `signal.NotifyContext`） |
| N-03 | 满连接下可用 | `system` 超级用户走 `superuser_reserved_connections`（VM 实测 = 3）；连不上时退出码 69 + 明确原因 | 已实现（`e2e/inject/conn.sh`） |
| N-04 | 只读保证 | 诊断连接固定 `default_transaction_read_only = on`，全程无写操作命令 | 已实现 |
| N-05 | 可测试性 | 判定逻辑不接触数据库，能用纯数据跑单测（见 `docs/engineering.md` 架构） | 已实现 |
| N-06 | 可观测 | `--debug` 在 stderr 打出探针元信息、SQL hash、耗时、行数与 SQLSTATE，不打参数或口令 | 已实现（`probe.WithDebug`） |

## 8. 非目标（明确不做）

- 不做常驻进程/监控/历史存储（只做"此刻"的快照；趋势靠外部监控或 `watch`）
- 不做 TUI/GUI，不开交互式 SQL 会话
- 不做自动修复（包括不提供 `kill` 写操作，仅给处置 SQL 由人确认执行）
- 保留内部兼容路由：12 个可见规范命令以外的历史旧路径（`profile`/`progress`/`vacuum`/`freeze`/`checkpoint`/`repl`/`slots`/`cluster`/`obj`/`inst` 及扁平别名等）保留为隐藏兼容别名以维持兼容性，JSON `Report.Command` 与字段保持稳定
- 不支持 Windows 目标机

## 9. 开放问题

| # | 问题 | 我的建议 | 理由 |
|---|---|---|---|
| Q1 | MVP 范围 | **已定（2026-09-23）**：v0.1 是 7 条单次查询命令（见 §10），不做 check/diagnose；`kill` 推到 v0.2 以后 | 用户纠正"简单查询优先"（§12）；取代原先"conn+lock+check+diagnose"的建议 |
| Q2 | 版本支持范围 | 支持 V8R6 + V9R2，按能力选择 probe 变体 | barn 双版本环境验证；完整 build 与证据等级见 queries.md |
| Q3 | 旧代码处置 | 同仓库：旧 shell 打 tag `shell-final` 后整体删除，新代码从零开始 | 保留历史可追溯，又不让旧代码继续干扰 |
| Q4 | 输出语言 | **已定（2026-09-26）**：全部英文，不做 `--lang` | 取代原先"finding 默认中文、`--lang en` 可选"：同一屏里 help、列名、状态值都是英文，只有 finding 是中文，混排不合理；两套文案也要两套测试 |
| Q5 | 远程模式范围 | MVP 就支持 TCP，但 `host` 族在远程模式下进 `skipped` | 直连协议天然支持远程，成本低；OS 指标在远程不可得要明说 |

## 10. 版本路线

这里只写每个版本的目标和验收；具体做哪些查询，以 `docs/queries.md` 的"版本"列为准。

| 版本 | 目标 | 验收 |
|---|---|---|
| v0.1 | 出事时的第一问：会话、锁、事务、等待、实例概况、复制槽，全是单次查询，不做跨维度关联 | 每条命令的注入场景、阴性场景、诱饵在主库和备库上都通过；只读账号的降级输出正确；用户本人按验收步骤走一遍。对外 tag `v2.0.0-alpha.1` |
| v0.2 | 巡检类（参数、空间、对象、维护、归档）和复制延迟、repmgr 集群状态 | 14 条新命令（§4 标了（v0.2）的），两节点 VM 实跑通过（2026-09-28）；场景验收同 v0.1。对外 tag `v2.0.0-alpha.3`（待用户确认；alpha.2 是 v0.1 打磨版） |
| 之后 | 连环分析：`diagnose` 跨维度关联、事前/事中/事后三种模式（§12） | 待定 |

## 11. DS 场景表

24 个 DBA 故障场景（25 起是 v0.2 新增，来自计划附录 B）和 8 个旧版能力缺口（GAP），由旧 shell 版逐场景验收整理而来，原文在 tag `shell-final` 里。每条命令都要能追溯到至少一个 DS（原则 1）。

| DS | 场景 | 要点 | 覆盖（2026-09-29） |
|---|---|---|---|
| 01 | 连接数正常 | 全局阴性对照 | `status`、`sessions` |
| 02 | 连接数接近 WARN | | 不再判（80% WARN 2026-09-26 删除：快满没有客观线）；`status` 只展示 |
| 03 | 连接数达到 FAIL | 满连接下工具自身仍要能连上（N-03） | `status`（`inst.connections` FAIL） |
| 04 | 大量 idle in transaction | 对照组：持排他锁的 idle-in-txn **不得**标为可安全终止 | `sessions`、`txn`；对照组随 F-11，未做 |
| 05 | 普通锁等待 | 短暂的正常等待不能升级为严重（GAP-2） | `locks`（10 秒下限） |
| 06 | 长事务阻塞 | 锁等待的根因是长事务 | `locks`、`txn`、`session` |
| 07 | 多级锁等待 | 中间会话自己也在等，杀它不解决问题（GAP-1） | 部分：`locks` 一层 + `session`；多级链未做 |
| 08 | 死锁 | 要能定位到 PID/SQL | 未覆盖 |
| 09 | DDL 被业务事务阻塞 | 要给 DDL 专项建议（GAP-3） | 部分：`locks` 看得到等锁；DDL 专项建议未做 |
| 10 | 单条慢 SQL | | `sessions`、`top` |
| 11 | 多条慢 SQL 并发 | 截断要提示还剩多少条（GAP-4） | `sessions`、`top`（截断提示） |
| 12 | 缓存命中率异常 | 累计值和当前值要分开（GAP-5） | 部分：`table` 单表命中率（累计）；实例级、当前值未做 |
| 13 | IO 等待异常 | 需要 OS 层指标（GAP-8） | 未覆盖（GAP-8） |
| 14 | CPU/负载异常但 SQL 不明显 | 需要 OS 层指标（GAP-8） | 未覆盖（GAP-8） |
| 15 | 临时文件溢出 | | 部分：`top --by temp`（累计） |
| 16 | WAL 增长异常 | 归档失败/复制槽/大事务 | `wal`、`archive`、`slots`、`space` |
| 17 | 死元组/膨胀 | | `vacuum`、`table`；膨胀估算未做 |
| 18 | autovacuum 长时间未执行 | 要和 DS-06 的长事务关联起来（GAP-1） | `vacuum`（next 指向 `txn`、`slots`） |
| 19 | 冻结年龄风险 | 阈值来源要统一（GAP-6） | `freeze`、`table` |
| 20 | 备库复制延迟 | | `repl` |
| 21 | 备库断连 | 要区分进程崩溃还是网络分区（GAP-7） | 部分：`status`、`repl`（`inst.upstream`）；崩溃还是网络未做 |
| 22 | 复制槽堵塞 | | `slots`、`wal` |
| 23 | repmgrd 异常 | | 部分：`cluster`（repmgr 元数据）；repmgrd 在不在跑看不到 |
| 24 | 备库不具备 promote 条件 | | 未覆盖 |
| 25 | 磁盘或表空间快满 | v0.2 `space`；快满没有客观线，只展示；数据目录或 WAL 所在盘不够一个 WAL 段时 FAIL（`space.disk_full`，用户 2026-09-27 定）。L6 造不出（要真的填满数据盘），只有 L1/L2 | `space` |
| 26 | 归档失败 | v0.2 `archive`；WAL 堆在主库、备份缺段 | `archive` |
| 27 | 参数改了没生效（待重启） | v0.2 `params`；下次重启会突然换成新值 | `params` |
| 28 | 同步备库不够数 | v0.2 `repl`；断开同步备库时 repmgr 约 2 秒内降成异步，提交不卡（2026-09-28 实证） | `repl` |
| 29 | 空间被哪些对象占了 | v0.2 `top-objects` | `top-objects` |
| 30 | 单表体检 | v0.2 `table <t>`；复用 17、19 的判定 | `table` |
| 31 | 长操作进度 | v0.2 `progress`（VACUUM、CREATE INDEX、CLUSTER、CHECKPOINT） | `progress` |
| 32 | checkpoint 过频 | v0.2 `checkpoint`；只展示 | `checkpoint` |
| 33 | 序列耗尽 | v0.2 `seq`；取不出下一个值时 FAIL | `seq` |
| 34 | 授权到期 | KES 只在启动时校验授权：到期后实例照跑，重启才起不来（用户现场 2026-07~09 至少 4 起）。下一版 `license`；到期 FAIL、剩 30 天以内 WARN。快到期和已到期在 VM 上造不出来（要一份快到期的授权文件），只有 L1/L2 | `license` |

| GAP | 旧版缺口 | 状态（2026-09-29） |
|---|---|---|
| 1 | 锁链路不自动拼接，同根同源的 finding 要 DBA 自己关联 | 部分：`locks` 按挡路者聚合一层，vacuum/freeze 的 next 指向 `txn`、`slots`；多级链未做 |
| 2 | 锁等待不按时长区分严重程度 | 已修：等锁 10 秒下限，短暂等待不报；只有一级 WARN（2026-09-26 定不升 FAIL） |
| 3 | DDL 被阻塞时没有专门建议 | 未修 |
| 4 | Top N 静默截断 | 已修：`truncated` 加文本"还有 N 条" |
| 5 | 缓存命中率是启动以来的累计值，文案不提示 | 部分：`top`、`table` 写明累计；当前值未做 |
| 6 | 冻结阈值在两个命令里来源不同 | 已修：`freeze` 只用服务器的线 |
| 7 | 备库失联不区分崩溃和网络分区 | 未修 |
| 8 | 没有 OS 层实时资源指标 | 未修 |

## 12. 需求探索结论

**已确认的环境事实**（VM 实测 2026-09-23，另有注明除外）：
- V8R6 内核基线是 PG12（`server_version_num=120001`），`data_checksums=on`
- 自带 `sys_kwr` 1.8，含会话级历史采样 KSH（`perf.ksh_*`）；默认 `sys_kwr.enable=off`、`collect_ksh=off`，`track_os=on`
- 客户生产库 **KWR 常开，KSH 通常不开**（用户确认）
- `sys_hypo`、`sys_stat_statements` 可用

**案例 1：某基金公司 insert 偶发 34s（2026-09-08）**。平时毫秒级的 insert，50 个并发同时卡了 34 秒。当时依次查了数据库日志、KWR（等待占比 55%，`buffer_content`）、OS IO（100%，同时段有 checkpoint）、WAL 解析（FSM FPI 加叶子页分裂），根因仍没能坐实。待验证的假设是：单调递增的索引键 + 大量删除页 + 当时有东西压住了 xmin 视界（长事务、复制槽、备库 `hot_standby_feedback`、2PC），导致删除页不能复用。

启示：
1. 快照式实时诊断在这个案例里帮不上：故障已经过去，只持续了 34 秒
2. 最缺的是出事时的会话级证据；KSH 本来能提供，但没开
3. 深度要有边界：WAL 解析和读源码是内核研发的活；kbdiag 该做的是把证据收全、把容易漏掉的关联点出来、给出排查方向
4. 由此得到按时间分三种模式的构想：**事前**（可观测性就绪检查 + 结构性风险扫描）、**事中**（实时诊断）、**事后**（按时间窗取证：KWR、日志切片、checkpoint、OS、LSN 范围）

**用户纠正：简单查询优先**（2026-09-23）：
> "查询也可以是单次的，就是看看有没有锁、会话信息等，可能只是看看，就知道了；但有时候是需要连环分析。我们先把简单的做了，再考虑深度的、复杂场景。"

所以 v0.1 只做单次查询；三种模式和案例 1 这类深度分析放到 v0.1 之后。

**待讨论**：更多不同类型的案例，用来检验三种模式的划分；KSH 的开销，以及事前模式要不要建议客户打开它；KWR 到底快照了哪些内容（有没有活动会话和 xmin），这决定事后模式能还原到什么程度。

### v2-ready 巡检
check 新增 indexes 域，obj.indexes 只作存在性证据。archive.noop 为 WARN，识别已启用的显式空操作，不执行或解释任意 shell。覆盖表示证据可用，不证明备份可恢复。

## v2.4 路由增量（覆盖历史入口表）

README 生成表列出 12 个规范顶层。原扁平入口继续解析，status sample 的操作 ID 为 profile。其他归位路径保留原 ID 和退出码。space.db、space.tablespace 使用 inst.databases 和 space.tablespaces，先选名称后按容量排名，缺值 UNKNOWN。wal.retention 复用 wal 证据，最大槽跨度与归档积压可能重叠，禁止相加。支持 trx、object sequence、ha replication 别名。
