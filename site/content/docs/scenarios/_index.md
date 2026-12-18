---
title: "Troubleshooting scenarios"
description: "Symptom-driven diagnostic playbooks for KingbaseES V8R6 and V9R2: locks, slow SQL, disk/WAL growth, HA lag, vacuum/freeze, connection pressure, and routine patrol."
weight: 30
---

Start every incident by checking target identity, node role, and evidence coverage with `kbdiag status` or `kbdiag check`, then jump straight to the matching playbook below. Every playbook is strictly read-only (`default_transaction_read_only = on`, `lock_timeout = 500ms`) and separates diagnostic verification from manual DBA remediation.

## Symptom routing {#symptom-routing}

| Observed symptom | Playbook | Starting command |
|---|---|---|
| Queries hanging on locks, blocked DDL, or `Lock` wait spikes | [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}}) | `kbdiag lock --tree` |
| High latency, CPU/IO spikes, or hot queries | [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}}) | `kbdiag session waits` |
| Filesystem filling up, `sys_wal` growing, or archive backlog | [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}}) | `kbdiag space` |
| Standby lag, WAL receiver disconnect, or repmgr failover alerts | [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}}) | `kbdiag ha` |
| Dead-tuple backlog, stuck autovacuum, or rising XID/MXID age | [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}) | `kbdiag maint` |
| Connection exhaustion, `idle in transaction` pile-up, or long transactions | [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}}) | `kbdiag status` |
| Daily health patrol, short baseline sampling, or unfamiliar-DB inventory | [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}}) | `kbdiag check` |

> [!IMPORTANT] Read top-level verdict and exit code
> In scripts and runbooks, always check the top-level `verdict` (`OK` / `WARN` / `FAIL` / `UNKNOWN`) and exit code (`0` / `1` / `2` / `3` / `64` / `69`), not the highest `findings[].level`. Confirmed operational findings follow `FAIL > WARN > UNKNOWN > OK`, while specific coverage gaps (such as `object index --unused` on a standby) intentionally keep top-level `verdict = UNKNOWN`. See [Read results]({{< relref "/docs/get-started/reading-results" >}}).
