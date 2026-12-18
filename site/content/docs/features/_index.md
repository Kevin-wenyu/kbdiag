---
title: "Capabilities"
description: "Choose among 12 canonical commands by question and scope."
weight: 20
---

Start with the question and scope. `check` is a bounded ten-domain patrol, not a full table-by-table audit.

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

## Scope and interpretation

`session`, `lock`, `txn`, `session progress`, `ha repl`, `ha slots` and `server` describe the connected instance. Lock object names resolve only for the connected database or shared objects. `object` and `maint vacuum` describe the current database. `maint freeze` combines instance database ages with current-database tables. `space` includes local-only filesystem facts (Unix socket only). `ha cluster` queries the repmgr metadata database (`esrep` by default).

`sql` ranks cumulative `sys_stat_statements` statistics per `(dbid, userid, queryid)`; it is not a slow-query log. `status sample` samples instance-wide database deltas, WAL rate, and wait distribution over a short window.
