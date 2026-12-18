---
title: "Command reference"
description: "All 12 canonical commands across 6 operational groups, scope rules, 21 legacy compatibility migrations, and 10 visible aliases."
weight: 40
aliases:
  - /docs/features/
---

Choose one of 12 canonical commands by question and scope. `kbdiag check` is a bounded ten-domain patrol, not a full table-by-table audit. For every global flag, subcommand, and local flag default, see the [CLI reference]({{< relref "/docs/cli-reference" >}}).

<!-- GENERATED:CLI-GROUPS-EN:START -->
## Start here {#group-0}

| Command | Routes and summary |
|---|---|
| [`status`]({{< relref "/docs/reference/status" >}}) | `status sample` — Show what this instance is and whether its basics hold: role, replication, connections, sizes, disk [both] |
| [`check`]({{< relref "/docs/reference/check" >}}) | Bounded health check: fatal findings first, with explicit domain coverage [both] |

## Runtime & Concurrency {#group-1}

| Command | Routes and summary |
|---|---|
| [`session`]({{< relref "/docs/reference/session" >}}) | `session waits`; `session progress` — List sessions or inspect one PID; wait summary [triage] |
| [`lock`]({{< relref "/docs/reference/lock" >}}) | List lock waits and their direct blockers [triage] |
| [`txn`]({{< relref "/docs/reference/txn" >}}) | Transactions, 2PC, and XID horizon [triage] |

## Workload {#group-2}

| Command | Routes and summary |
|---|---|
| [`sql`]({{< relref "/docs/reference/sql" >}}) | `sql top`; `sql show [signed-int64]` — Cumulative SQL statistics; defaults to top [both] |

## Storage, objects & maintenance {#group-3}

| Command | Routes and summary |
|---|---|
| [`space`]({{< relref "/docs/reference/space" >}}) | `space db [name]`; `space tablespace [name]` — Show where the space goes: filesystems, WAL, databases, tablespaces [both] |
| [`object`]({{< relref "/docs/reference/object" >}}) | `object summary`; `object table [name]`; `object partition [name]`; `object index [name]`; `object seq [name]` — Inventory and diagnose database objects [both] |
| [`maint`]({{< relref "/docs/reference/maint" >}}) | `maint summary`; `maint vacuum`; `maint freeze` — Vacuum, freeze, and maintenance health [both] |

## Durability & Flush {#group-4}

| Command | Routes and summary |
|---|---|
| [`wal`]({{< relref "/docs/reference/wal" >}}) | `wal archive`; `wal checkpoint`; `wal retention` — Where WAL is, how much sys_wal holds, and what keeps it: settings, slots, archiving [triage] |

## Replication & Server {#group-5}

| Command | Routes and summary |
|---|---|
| [`ha`]({{< relref "/docs/reference/ha" >}}) | `ha summary`; `ha repl`; `ha slots [name]`; `ha cluster` — Replication and repmgr cluster [both] |
| [`server`]({{< relref "/docs/reference/server" >}}) | `server params`; `server license` — Instance configuration and license [inventory] |
<!-- GENERATED:CLI-GROUPS-EN:END -->

## Scope and interpretation {#scope}

- **Instance-scoped**: `session`, `lock`, `txn`, `session progress`, `ha repl`, `ha slots`, `wal`, and `server` describe the connected instance. Lock relation names resolve only for the connected database or shared objects (other databases render `<datname>.<oid>`).
- **Current-database-scoped**: `object` and `maint vacuum` inspect the connected database (`-d`). `maint freeze` combines **instance-wide** database XID/MXID ages with **current-database** table ages.
- **Host-local Unix socket only**: `space`, `status` disk checks, `check` disk domain, and `ha cluster`'s `repmgr.conf` lookup require a local Unix socket (`-h /tmp` or another socket directory; `localhost`/`127.0.0.1`/`::1` are TCP and treated as remote).
- **repmgr metadata database**: `ha cluster` connects to `esrep` automatically unless `-d` is passed explicitly on the CLI.
- **Cumulative vs sampled workload**: `sql` ranks cumulative `sys_stat_statements` statistics per `(dbid, userid, queryid)` and is not a slow-query log; `status sample` samples instance-wide database deltas, WAL rate (generation on primary, replay on standby), and wait distribution over a short bounded window.

See [Connection & authentication]({{< relref "/docs/connection" >}}) and [Read results]({{< relref "/docs/get-started/reading-results" >}}) for connection flags, precedence, and exit codes (`0` OK, `1` WARN, `2` FAIL, `3` UNKNOWN, `64` usage error, `69` connection failure).

## Compatibility migration table (21 hidden paths) {#compatibility-migrations}

Legacy flat routes from earlier versions remain hidden in `--help` for backward script compatibility. Prefer the canonical commands below in new scripts and runbooks.

| # | Hidden legacy path | Canonical command | Notes / behavioral differences |
|---|---|---|---|
| 1 | `server summary` | `kbdiag server` | Same operation ID (`inst.summary`). |
| 2 | `profile` | `kbdiag status sample` | Same operation ID (`profile`) and `--duration` flag. |
| 3 | `progress` | `kbdiag session progress` | Same operation ID (`progress`). |
| 4 | `vacuum` | `kbdiag maint vacuum` | Same operation ID (`vacuum`) and flags (`--schema`, `--all-schemas`, `--limit`). |
| 5 | `freeze` | `kbdiag maint freeze` | Same operation ID (`freeze`) and flags (`--schema`, `--all-schemas`, `--limit`). |
| 6 | `checkpoint` | `kbdiag wal checkpoint` | Same operation ID (`checkpoint`). |
| 7 | `repl` | `kbdiag ha repl` | Same operation ID (`repl`). |
| 8 | `slots [name]` | `kbdiag ha slots` | Same operation ID (`slots`) and optional slot name. |
| 9 | `cluster` | `kbdiag ha cluster` | Same operation ID (`cluster`) and `--events-limit` flag. |
| 10 | `inst` | `kbdiag server` | Same operation ID (`inst.summary`). |
| 11 | `inst summary` | `kbdiag server` | Same operation ID (`inst.summary`). |
| 12 | `inst params` | `kbdiag server params` | Same operation ID (`params`) and `--name` flag. |
| 13 | `inst license` | `kbdiag server license` | Same operation ID (`license`). |
| 14 | `params` | `kbdiag server params` | Same operation ID (`params`) and `--name` flag. |
| 15 | `license` | `kbdiag server license` | Same operation ID (`license`). |
| 16 | `top` | `kbdiag sql top` | Same operation ID (`top`) and flags (`--by`, `--limit`, `--sql-db`, `--sql-user`). |
| 17 | `top-objects` | `kbdiag object` / `kbdiag object table` / `kbdiag object index` | **Not strictly equivalent**: retains its own operation ID (`top-objects`), has no `--schema` / `--all-schemas` / `--exact-budget`, and with `--exact` measures at most **50** estimated candidates per list (taking `AccessShareLock`). |
| 18 | `seq` | `kbdiag object seq` | **Narrower interface**: accepts no `[name]`, `--schema`, or `--all-schemas` (only `--limit`); same operation ID (`seq`). |
| 19 | `archive` | `kbdiag wal archive` | Same operation ID (`archive`). |
| 20 | `waits` | `kbdiag session waits` | Same operation ID (`waits`). |
| 21 | `table <name>` | `kbdiag object table <name>` | **Narrower interface**: requires a positional `<name>` and only accepts `--catalog-only` (no list mode or schema filters); same operation ID (`table`). |

## Visible aliases (10 aliases) {#visible-aliases}

The following 10 short aliases are visible and supported directly on canonical routes:

| Alias | Canonical path |
|---|---|
| `sessions` | `kbdiag session` |
| `locks` | `kbdiag lock` |
| `trx` | `kbdiag txn` |
| `obj` | `kbdiag object` |
| `tables` | `kbdiag object table` |
| `partitions` | `kbdiag object partition` |
| `part` | `kbdiag object partition` |
| `indexes` | `kbdiag object index` |
| `sequence` | `kbdiag object seq` |
| `replication` | `kbdiag ha repl` |
