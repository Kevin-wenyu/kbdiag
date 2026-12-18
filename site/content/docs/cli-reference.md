---
title: "CLI reference"
linkTitle: "CLI reference"
description: "Auto-generated command, subcommand, and flag reference for all 12 canonical kbdiag commands."
weight: 45
---

> Auto-generated from `cli-manifest.json` covering all **12** canonical top-level commands (6 groups), visible subcommands, and flags. Do not edit manually.

## Global flags

All commands inherit these connection and budget flags (precedence: explicit CLI flag > `KINGBASE_*` > `PG*` > default; `--help` is available on all commands, while `--version` is root-only via `kbdiag --version`):

| Flag | Short | Default | Description |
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

## Start here {#group-0}

### `status`

- Usage: `kbdiag status` · Field guide: [`status`]({{< relref "/docs/reference/status" >}})
- Summary: Show what this instance is and whether its basics hold: role, replication, connections, sizes, disk [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag status sample` | — | Sample bounded 1s deltas of database counters, WAL rate, and wait events |

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag status sample` | `--duration` | `10s` | sampling window length between 1s and 60s |

### `check`

- Usage: `kbdiag check` · Field guide: [`check`]({{< relref "/docs/reference/check" >}})
- Summary: Bounded health check: fatal findings first, with explicit domain coverage [both]

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag check` | `--html` | — | write an offline static HTML report |
| `kbdiag check` | `--html-raw-sql` | `false` | include raw SQL in HTML report |

## Runtime & Concurrency {#group-1}

### `session` (aliases: `sessions`)

- Usage: `kbdiag session [pid]` · Field guide: [`session`]({{< relref "/docs/reference/session" >}})
- Summary: List sessions or inspect one PID; wait summary [triage]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag session waits` | — | Summarize what sessions are waiting on right now |
| `kbdiag session progress` | — | How far running VACUUM, CREATE INDEX, CLUSTER / VACUUM FULL and CHECKPOINT have got |

| Command path | Local flag | Default | Description |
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
| `kbdiag session` | `--sql-len` | `auto` | text-only: max SQL width (default `auto` fits terminal width; internal sentinel `-1` — explicit `--sql-len=-1` is rejected, `--sql-len=0` does not actively cap width, bounded by `track_activity_query_size`) |
| `kbdiag session` | `--state` | — | text-only: filter displayed sessions: active, idle, idle-in-txn, waiting (any non-idle wait event) |
| `kbdiag session` | `--wait-type` | — | text-only: filter displayed sessions by wait_event_type (e.g. Lock, IO, LWLock) |
| `kbdiag session` | `--wide` | `false` | text-only: show client:port, backend age, and queryid columns |

### `lock` (aliases: `locks`)

- Usage: `kbdiag lock [pid]` · Field guide: [`lock`]({{< relref "/docs/reference/lock" >}})
- Summary: List lock waits and their direct blockers [triage]

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag lock` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag lock` | `--lock-wait-warn` | `10` | seconds waiting for a lock before WARN |
| `kbdiag lock` | `--table` | — | filter locks by relation name |
| `kbdiag lock` | `--tree` | `false` | show blocking tree and queued predecessors |

### `txn` (aliases: `trx`)

- Usage: `kbdiag txn` · Field guide: [`txn`]({{< relref "/docs/reference/txn" >}})
- Summary: Transactions, 2PC, and XID horizon [triage]

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag txn` | `--gid` | — | drill down into one prepared (2PC) transaction by exact GID |
| `kbdiag txn` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag txn` | `--prepared-warn` | `900` | prepared transaction age in seconds before WARN |
| `kbdiag txn` | `--xact-warn` | `300` | transaction age in seconds before WARN |
| `kbdiag txn` | `--xid` | — | drill down into a transaction or horizon reference by positive uint64 XID |

## Workload {#group-2}

### `sql`

- Usage: `kbdiag sql` · Field guide: [`sql`]({{< relref "/docs/reference/sql" >}})
- Summary: Cumulative SQL statistics; defaults to top [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag sql top` | — | Cumulative top SQL from sys_stat_statements; says so when statements are not being collected |
| `kbdiag sql show [signed-int64]` | — | Inspect cumulative SQL profile by signed queryid |

| Command path | Local flag | Default | Description |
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

## Storage, objects & maintenance {#group-3}

### `space`

- Usage: `kbdiag space` · Field guide: [`space`]({{< relref "/docs/reference/space" >}})
- Summary: Show where the space goes: filesystems, WAL, databases, tablespaces [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag space db [name]` | — | Rank database sizes or inspect one database |
| `kbdiag space tablespace [name]` | — | Rank tablespace sizes and show storage paths |

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag space db` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |
| `kbdiag space tablespace` | `--limit` | `50` | max rows to show, 0 for all (findings still cover every row) |

### `object` (aliases: `obj`)

- Usage: `kbdiag object` · Field guide: [`object`]({{< relref "/docs/reference/object" >}})
- Summary: Inventory and diagnose database objects [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag object summary` | — | Inventory object counts and sizes by schema |
| `kbdiag object table [name]` | `tables` | Rank tables or inspect a single table |
| `kbdiag object partition [name]` | `partitions, part` | Inspect partition topology, hierarchy and leaf capacity |
| `kbdiag object index [name]` | `indexes` | Rank indexes or inspect a single index |
| `kbdiag object seq [name]` | `sequence` | Check sequence capacity and exhaustion risk |

| Command path | Local flag | Default | Description |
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
| `kbdiag object partition` | `--bounds` | `false` | show partition bound expressions from system catalogs (no per-relation size locks; subject to catalog locks and timeouts) |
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

- Usage: `kbdiag maint` · Field guide: [`maint`]({{< relref "/docs/reference/maint" >}})
- Summary: Vacuum, freeze, and maintenance health [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag maint summary` | — |  |
| `kbdiag maint vacuum` | — | Which tables have the most dead tuples, whether autovacuum will clean them, and what is vacuuming now |
| `kbdiag maint freeze` | — | How far each database is from transaction ID wraparound; the oldest tables of this one |

| Command path | Local flag | Default | Description |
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

## Durability & Flush {#group-4}

### `wal`

- Usage: `kbdiag wal` · Field guide: [`wal`]({{< relref "/docs/reference/wal" >}})
- Summary: Where WAL is, how much sys_wal holds, and what keeps it: settings, slots, archiving [triage]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag wal archive` | — | Whether WAL archiving works: settings, last success and failure, WAL waiting to be archived |
| `kbdiag wal checkpoint` | — | The last checkpoint, timed vs requested checkpoints, who writes dirty buffers, and the settings |
| `kbdiag wal retention` | — | Compare slot restart positions, archive backlog and WAL retention settings |

## Replication & Server {#group-5}

### `ha`

- Usage: `kbdiag ha` · Field guide: [`ha`]({{< relref "/docs/reference/ha" >}})
- Summary: Replication and repmgr cluster [both]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag ha summary` | — |  |
| `kbdiag ha repl` | `replication` | Replication from this node's side: each standby's lag and the synchronous settings on a primary; receive and replay on a standby |
| `kbdiag ha slots [name]` | — | List replication slots or inspect one slot in detail; flag inactive or WAL-lost ones |
| `kbdiag ha cluster` | — | repmgr's view of the cluster (nodes, roles, upstreams, latest events), checked against this node; connects to database esrep unless -d is given |

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag ha cluster` | `--events-limit` | `5` | maximum collected historical events to display (0 shows all collected events) |

### `server`

- Usage: `kbdiag server` · Field guide: [`server`]({{< relref "/docs/reference/server" >}})
- Summary: Instance configuration and license [inventory]

| Route | Aliases | Summary |
|---|---|---|
| `kbdiag server params` | — | Which parameters are not at their default and where they are set; flag changes waiting for a restart |
| `kbdiag server license` | — | Days the license has left and what it says; WARN within 30 days, FAIL once expired (the next start fails) |

| Command path | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag server params` | `--name` | — | Exact parameter name, including defaults (effective in this diagnostic session) |
