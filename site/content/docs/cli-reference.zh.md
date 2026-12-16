---
title: "命令与参数速查"
linkTitle: "命令参数速查"
description: "由 Cobra 命令注册表自动生成的 kbdiag 全量 12 个命令、子命令与参数参考。"
weight: 45
---

> 本页由 `cli-manifest.json` 自动生成，覆盖全部 **12** 个规范顶层命令（6 组）、全部可见子命令及参数；请勿手工修改。

## 全局参数

所有命令均继承以下全局连接与控制参数（优先级：命令行参数 > `KINGBASE_*` > `PG*` > 默认值；所有命令均提供 `--help`，`--version` 仅限根命令 `kbdiag --version`）：

| 参数 | 短参数 | 默认值 | 说明 |
|---|---|---|---|
| `--dbname` | `-d` | `test` | database to connect to |
| `--debug` | — | `false` | log probe SQL templates, timings and row counts to stderr |
| `--host` | `-h` | — | server host, or socket directory (default /tmp) |
| `--json` | — | `false` | print the report as JSON |
| `--password` | `-W` | `false` | prompt for a password without echo |
| `--port` | `-p` | `54321` | server port |
| `--sslmode` | — | — | SSL mode (PGSSLMODE environment; default prefer) |
| `--timeout` | — | `10s` | statement timeout for each query |
| `--total-timeout` | — | `30s` | overall deadline for the whole command |
| `--user` | `-U` | `system` | database user (KINGBASE_* environment overrides PG*; password from -W, KINGBASE_PASSWORD, PGPASSWORD or ~/.pgpass) |

## 总入口 {#group-0}

### `status`

- 用法：`kbdiag status` · 实战卡：[`status`]({{< relref "/docs/reference/status" >}})
- 说明：Show what this instance is and whether its basics hold: role, replication, connections, sizes, disk [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag status sample` | — | Sample bounded 1s deltas of database counters, WAL rate, and wait events |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag status sample` | `--duration` | `10s` | sampling window length between 1s and 60s |

### `check`

- 用法：`kbdiag check` · 实战卡：[`check`]({{< relref "/docs/reference/check" >}})
- 说明：Bounded health check: fatal findings first, with explicit domain coverage [both]

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag check` | `--html` | — | write an offline static HTML report |
| `kbdiag check` | `--html-raw-sql` | `false` | include raw SQL in HTML report |

## 运行与并发 {#group-1}

### `session`（别名：`sessions`）

- 用法：`kbdiag session [pid]` · 实战卡：[`session`]({{< relref "/docs/reference/session" >}})
- 说明：List sessions or inspect one PID; wait summary [triage]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag session waits` | — | Summarize what sessions are waiting on right now |
| `kbdiag session progress` | — | How far running VACUUM, CREATE INDEX, CLUSTER / VACUUM FULL and CHECKPOINT have got |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag session` | `--all` | `false` | text-only: list every session, including idle ones and background processes |
| `kbdiag session` | `--app` | — | text-only: filter displayed sessions by exact application_name |
| `kbdiag session` | `--idle-in-txn-warn` | `300` | seconds idle in transaction before WARN |
| `kbdiag session` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag session` | `--lock-wait-warn` | `10` | seconds waiting for a lock before WARN |
| `kbdiag session` | `--min-xact-age` | `0` | text-only: filter displayed sessions with transaction age >= N seconds |
| `kbdiag session` | `--session-db` | — | text-only: filter displayed sessions by database name (summary/findings/JSON remain unfiltered) |
| `kbdiag session` | `--session-user` | — | text-only: filter displayed sessions by database user (summary/findings/JSON remain unfiltered) |
| `kbdiag session` | `--sort` | `xact` | text-only: sort displayed sessions by xact (transaction age) or query (current/last statement start age) |
| `kbdiag session` | `--sql-len` | `-1` | text-only: max SQL width (default auto-fits terminal width; 0 for unlimited, bounded by track_activity_query_size) |
| `kbdiag session` | `--state` | — | text-only: filter displayed sessions: active, idle, idle-in-txn, waiting (any non-idle wait event) |
| `kbdiag session` | `--wait-type` | — | text-only: filter displayed sessions by wait_event_type (e.g. Lock, IO, LWLock) |
| `kbdiag session` | `--wide` | `false` | text-only: show client:port, backend age, and queryid columns |

### `lock`（别名：`locks`）

- 用法：`kbdiag lock [pid]` · 实战卡：[`lock`]({{< relref "/docs/reference/lock" >}})
- 说明：List lock waits and their direct blockers [triage]

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag lock` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag lock` | `--lock-wait-warn` | `10` | seconds waiting for a lock before WARN |
| `kbdiag lock` | `--table` | — | filter locks by relation name |
| `kbdiag lock` | `--tree` | `false` | show blocking tree and queued predecessors |

### `txn`（别名：`trx`）

- 用法：`kbdiag txn` · 实战卡：[`txn`]({{< relref "/docs/reference/txn" >}})
- 说明：Transactions, 2PC, and XID horizon [triage]

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag txn` | `--gid` | — | drill down into one prepared (2PC) transaction by exact GID |
| `kbdiag txn` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag txn` | `--prepared-warn` | `900` | prepared transaction age in seconds before WARN |
| `kbdiag txn` | `--xact-warn` | `300` | transaction age in seconds before WARN |
| `kbdiag txn` | `--xid` | — | drill down into a transaction or horizon reference by positive uint64 XID |

## 工作负载 {#group-2}

### `sql`

- 用法：`kbdiag sql` · 实战卡：[`sql`]({{< relref "/docs/reference/sql" >}})
- 说明：Cumulative SQL statistics; defaults to top [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag sql top` | — | Cumulative top SQL from sys_stat_statements; says so when statements are not being collected |
| `kbdiag sql show [signed-int64]` | — | Inspect cumulative SQL profile by signed queryid |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag sql` | `--by` | `time` | order: time (total), mean, calls, io (blocks read), temp (temp blocks written) |
| `kbdiag sql` | `--limit` | `20` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag sql` | `--sql-db` | — | filter statement statistics by database name |
| `kbdiag sql` | `--sql-user` | — | filter statement statistics by user name |
| `kbdiag sql top` | `--by` | `time` | order: time (total), mean, calls, io (blocks read), temp (temp blocks written) |
| `kbdiag sql top` | `--limit` | `20` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag sql top` | `--sql-db` | — | filter statement statistics by database name |
| `kbdiag sql top` | `--sql-user` | — | filter statement statistics by user name |
| `kbdiag sql show` | `--id` | — | signed decimal int64 query ID (including 0) |
| `kbdiag sql show` | `--sql-db` | — | filter by statement database |
| `kbdiag sql show` | `--sql-user` | — | filter by statement user |

## 存储、对象与维护 {#group-3}

### `space`

- 用法：`kbdiag space` · 实战卡：[`space`]({{< relref "/docs/reference/space" >}})
- 说明：Show where the space goes: filesystems, WAL, databases, tablespaces [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag space db [name]` | — | Rank database sizes or inspect one database |
| `kbdiag space tablespace [name]` | — | Rank tablespace sizes and show storage paths |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag space db` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag space tablespace` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |

### `object`（别名：`obj`）

- 用法：`kbdiag object` · 实战卡：[`object`]({{< relref "/docs/reference/object" >}})
- 说明：Inventory and diagnose database objects [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag object summary` | — | Inventory object counts and sizes by schema |
| `kbdiag object table [name]` | `tables` | Rank tables or inspect a single table |
| `kbdiag object partition [name]` | `partitions, part` | Inspect partition topology, hierarchy and leaf capacity |
| `kbdiag object index [name]` | `indexes` | Rank indexes or inspect a single index |
| `kbdiag object seq [name]` | `sequence` | Check sequence capacity and exhaustion risk |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag object` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object` | `--exact` | `false` | compute exact bytes within bounded budget |
| `kbdiag object` | `--exact-budget` | `20` | maximum objects for exact sizes |
| `kbdiag object` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag object summary` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object summary` | `--exact` | `false` | compute exact sizes |
| `kbdiag object summary` | `--exact-budget` | `20` | exact-size budget |
| `kbdiag object summary` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag object table` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object table` | `--by` | `size` | order by size, rows, dead or seq_scan |
| `kbdiag object table` | `--catalog-only` | `false` | skip AccessShareLock size/indexdef probes on single-table lookup and use catalog estimates |
| `kbdiag object table` | `--exact` | `false` | compute exact sizes |
| `kbdiag object table` | `--exact-budget` | `20` | exact-size budget |
| `kbdiag object table` | `--limit` | `20` | rows to display |
| `kbdiag object table` | `--partitioned` | `false` | show partition parents and leaves |
| `kbdiag object table` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag object partition` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object partition` | `--bounds` | `false` | show lock-free partition bound expressions |
| `kbdiag object partition` | `--by` | `leaves` | order roots by leaves or size |
| `kbdiag object partition` | `--group-by` | — | group leaf capacity by schema |
| `kbdiag object partition` | `--limit` | `20` | rows to display |
| `kbdiag object partition` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag object partition` | `--tree` | `false` | show full partition hierarchy tree |
| `kbdiag object index` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object index` | `--by` | `size` | order by size or scans |
| `kbdiag object index` | `--exact` | `false` | compute exact sizes |
| `kbdiag object index` | `--exact-budget` | `20` | exact-size budget |
| `kbdiag object index` | `--invalid` | `false` | show invalid/not-ready indexes |
| `kbdiag object index` | `--limit` | `20` | rows to display |
| `kbdiag object index` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag object index` | `--unused` | `false` | show zero-scan indexes (review only) |
| `kbdiag object seq` | `--all-schemas` | `false` | include all schemas |
| `kbdiag object seq` | `--limit` | `20` | rows to display |
| `kbdiag object seq` | `--schema` | `[]` | include schema (repeatable) |

### `maint`

- 用法：`kbdiag maint` · 实战卡：[`maint`]({{< relref "/docs/reference/maint" >}})
- 说明：Vacuum, freeze, and maintenance health [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag maint summary` | — |  |
| `kbdiag maint vacuum` | — | Which tables have the most dead tuples, whether autovacuum will clean them, and what is vacuuming now |
| `kbdiag maint freeze` | — | How far each database is from transaction ID wraparound; the oldest tables of this one |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag maint` | `--all-schemas` | `false` | include all schemas |
| `kbdiag maint` | `--schema` | `[]` | include schema (repeatable) |
| `kbdiag maint summary` | `--all-schemas` | `false` | include all schemas |
| `kbdiag maint summary` | `--schema` | `[]` | filter table schemas (repeatable) |
| `kbdiag maint vacuum` | `--all-schemas` | `false` | include all schemas |
| `kbdiag maint vacuum` | `--limit` | `20` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag maint vacuum` | `--schema` | `[]` | filter table schemas (repeatable) |
| `kbdiag maint freeze` | `--all-schemas` | `false` | include all schemas |
| `kbdiag maint freeze` | `--limit` | `20` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag maint freeze` | `--schema` | `[]` | filter table schemas (repeatable) |

## 持久化与刷盘 {#group-4}

### `wal`

- 用法：`kbdiag wal` · 实战卡：[`wal`]({{< relref "/docs/reference/wal" >}})
- 说明：Where WAL is, how much sys_wal holds, and what keeps it: settings, slots, archiving [triage]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag wal archive` | — | Whether WAL archiving works: settings, last success and failure, WAL waiting to be archived |
| `kbdiag wal checkpoint` | — | The last checkpoint, timed vs requested checkpoints, who writes dirty buffers, and the settings |
| `kbdiag wal retention` | — | Compare slot restart positions, archive backlog and WAL retention settings |

## 复制与实例 {#group-5}

### `ha`

- 用法：`kbdiag ha` · 实战卡：[`ha`]({{< relref "/docs/reference/ha" >}})
- 说明：Replication and repmgr cluster [both]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag ha summary` | — |  |
| `kbdiag ha repl` | `replication` | Replication from this node's side: each standby's lag and the synchronous settings on a primary; receive and replay on a standby |
| `kbdiag ha slots [name]` | — | List replication slots or inspect one slot in detail; flag inactive or WAL-lost ones |
| `kbdiag ha cluster` | — | repmgr's view of the cluster (nodes, roles, upstreams, latest events), checked against this node; connects to database esrep unless -d is given |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag ha cluster` | `--events-limit` | `5` | maximum collected historical events to display (0 shows all collected events) |

### `server`

- 用法：`kbdiag server` · 实战卡：[`server`]({{< relref "/docs/reference/server" >}})
- 说明：Instance configuration and license [inventory]

| 路径 | 别名 | 说明 |
|---|---|---|
| `kbdiag server params` | — | Which parameters are not at their default and where they are set; flag changes waiting for a restart |
| `kbdiag server license` | — | Days the license has left and what it says; WARN within 30 days, FAIL once expired (the next start fails) |

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag server params` | `--name` | — | Exact parameter name, including defaults (effective in this diagnostic session) |
