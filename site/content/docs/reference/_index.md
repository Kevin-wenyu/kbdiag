---
title: "Command reference"
description: "12 commands organized into six operational groups."
weight: 10
---

`kbdiag` provides **18** top-level commands grouped by operational workflow (matching `kbdiag --help`). Legacy command paths remain supported as hidden aliases without changing JSON compatibility. See [CLI reference]({{< relref "/docs/cli-reference" >}}) for the auto-generated full flag list.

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

## Connection and exit codes

Use `-h`/`--host`, `-p`, `-d`, `-U`, `-W`/`--password` and `--sslmode` to specify the target instance (precedence: explicit CLI flag > `KINGBASE_*` > `PG*` > defaults; password via `-W`, `KINGBASE_PASSWORD`, `PGPASSWORD` or `~/.pgpass`); use `--help` for command usage. `--json` emits machine-readable output.

Exit codes: `0` OK, `1` WARN, `2` FAIL, `3` UNKNOWN, `64` usage error, `69` connection failure.
