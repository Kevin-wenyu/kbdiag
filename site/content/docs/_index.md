---
title: "Documentation"
description: "Start, connect safely, diagnose incidents, and look up all 12 canonical commands on KES V8R6 + V9R2."
weight: 10
type: docs
menus:
  main:
    identifier: docs
    weight: 20
cascade:
  type: docs
---

`kbdiag` is a read-only CLI diagnostic and inventory tool for KingbaseES V8R6 and V9R2. Start with `kbdiag status` for an instant instance overview, then run `kbdiag check` for a bounded ten-domain health patrol.

## Reading path {#reading-path}

| Layer | Guide | Best for |
|---|---|---|
| **Start** | [Your first check]({{< relref "/docs/get-started" >}}) · [Read results]({{< relref "/docs/get-started/reading-results" >}}) | Installing `kbdiag`, running your first patrol, and reading JSON / HTML / exit codes. |
| **Connect** | [Connection & authentication]({{< relref "/docs/connection" >}}) | Unix socket vs TCP loopback, `KINGBASE_*`/`PG*` precedence, `.pgpass`, and read-only guardrails. |
| **Triage** | [Troubleshooting scenarios]({{< relref "/docs/scenarios" >}}) | 7 symptom-driven incident playbooks for locks, slow SQL, disk/WAL, HA, vacuum/freeze, connections, and patrol. |
| **Reference** | [Command reference]({{< relref "/docs/reference" >}}) · [CLI reference]({{< relref "/docs/cli-reference" >}}) · [Command matrix]({{< relref "/docs/command-matrix" >}}) | All 12 canonical commands, 36 routes, 84 scoped flags, compatibility migrations, and 175 verified matrix cases. |
| **Boundaries** | [About kbdiag]({{< relref "/docs/about" >}}) | Supported builds, evidence semantics, and safety red lines. |

## Jump by symptom {#symptoms}

| Symptom | Playbook | Starting command |
|---|---|---|
| Queries hanging or queued DDL | [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}}) | `kbdiag lock --tree` |
| Latency or CPU/buffer-read spikes | [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}}) | `kbdiag session waits` |
| Disk filling or `sys_wal` growing | [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}}) | `kbdiag space` |
| Standby lag, slot retention, or repmgr alerts | [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}}) | `kbdiag ha` |
| Dead tuples, autovacuum lag, or freeze age | [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}) | `kbdiag maint` |
| Connection saturation or `idle in transaction` | [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}}) | `kbdiag status` |
| Daily patrol, short sampling, or handover | [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}}) | `kbdiag check` |

> [!NOTE] Supported builds
> The 4-node primary/standby validation matrix covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`).
