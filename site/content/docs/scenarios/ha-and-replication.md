---
title: "HA, replication & slots"
description: "Diagnose standby replay lag, WAL receiver disconnects, stalled replication slots, and repmgr cluster events across primary and standby nodes."
weight: 40
---

Use this playbook when standby replay falls behind, streaming replication disconnects, a replication slot retains WAL or pins `xmin`, or `repmgr` reports topology anomalies.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: rising replication lag, WAL receiver not `streaming`, inactive replication slots, `active_primaries > 1` in HA summary / `cluster.primaries` (`WARN`) in `ha cluster`, or recent `repmgr` failover/switchover events.
- **Role awareness**: run `kbdiag ha` on **both** the primary and standby whenever possible—the primary exposes `sys_stat_replication` and slots, while the standby exposes `sys_stat_wal_receiver` (`status`, `last_msg_age_s`, `wal_receiver_timeout_s`) and replay LSN (`sys_last_wal_replay_lsn()`).
- **Important boundaries**:
  - `kbdiag` sets **no universal byte or second lag threshold**; evaluate reported send/flush/replay lag against your application RPO/RTO SLA.
  - On a standby, `streaming` timeout `WARN` triggers **only when both** `wal_receiver_timeout_s > 0` **and** `last_msg_age_s > wal_receiver_timeout_s` (both values valid; `wal_receiver_timeout = 0` disables timeout checks and can still return `OK`).
  - `kbdiag ha` and `kbdiag ha summary` query the currently connected database, while `kbdiag ha cluster` automatically defaults to the `esrep` database unless `-d` is passed explicitly on the CLI (`KINGBASE_DATABASE` / `PGDATABASE` does not override `esrep`).

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag ha (primary & standby)"] --> B{"Node role & stream state?"}
  B -- "Primary: sender lagging or missing" --> C["Step 2: kbdiag ha repl & kbdiag ha slots"]
  B -- "Standby: not streaming / timeout" --> D["Step 3: kbdiag ha repl & kbdiag wal archive"]
  C --> E["Step 4: kbdiag ha cluster --events-limit 20"]
  D --> E
  E --> F["Step 5: Verify directly on peer node before any HA action"]
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Check HA summary on primary and standby

Start with `kbdiag ha` (equivalent to `kbdiag ha summary`) to confirm node role, replication link status, and slot/cluster summary.

{{< tabs group="ha-node" default="primary" >}}
{{< tab label="On primary" value="primary" >}}
```bash
kbdiag ha
kbdiag ha repl
kbdiag ha repl --json
```
{{< /tab >}}
{{< tab label="On standby" value="standby" >}}
```bash
kbdiag -h <host> -p <port> ha
kbdiag -h <host> -p <port> ha repl
```
{{< /tab >}}
{{< /tabs >}}

- On the primary, the default `kbdiag ha repl` text table displays `state`, `sync_state`, and lag columns (`SENT` / `FLUSHED` / `REPLAYED`) to distinguish send/network lag (primary → standby) from apply/replay lag (standby replay conflict or I/O). To inspect raw LSN positions (`sent_lsn`, `write_lsn`, `flush_lsn`, `replay_lsn`), run `kbdiag ha repl --json`.
- On the standby, check `sys_stat_wal_receiver.status` (must be `streaming`), `last_msg_age_s`, and `wal_receiver_timeout_s`.

### Inspect replication slots and WAL retention

Check whether slots are active, keeping up, or retaining excessive WAL / `xmin` horizons.

```bash
kbdiag ha slots
kbdiag wal retention
```

- Inactive slots (`active = false`) can retain unbounded WAL until the disk fills; cross-reference with [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}}).
- Slots with old `xmin` / `catalog_xmin` or standbys with `hot_standby_feedback = on` can pin primary vacuum cleanup; confirm via `kbdiag txn` and [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}).
- Never sum retained bytes across multiple slots—their retained LSN ranges overlap.

### Inspect repmgr topology and recent events

Query `repmgr` metadata directly via `kbdiag ha cluster`.

```bash
kbdiag ha cluster
kbdiag ha cluster --events-limit 20
```

- `kbdiag ha cluster` connects to `esrep` by default unless you pass `-d <db>` explicitly on the CLI.
- Up to `20` recent events are collected (`--events-limit` defaults to `5`; pass `--events-limit 0` to display all collected events up to the 20-event cap).
- For multi-primary detection, distinguish the `active_primaries` count reported in `kbdiag ha` summary from the `cluster.primaries` (`WARN`) finding raised by `kbdiag ha cluster` when multiple active primaries appear in `repmgr` metadata; in either case, connect directly to every node and run `kbdiag status` to verify each node's actual role before allowing writes.
- A node marked `active = false` in `repmgr.nodes` does **not** by itself prove the database instance is down (it can be stale metadata or a paused `repmgrd`); verify the node directly with `kbdiag status`.

### Check WAL archiving and standby recovery continuity

If streaming dropped and the standby needs archived WAL to catch up, verify archive health on the primary (and `restore_command` settings).

```bash
kbdiag wal archive
kbdiag server params --name archive_mode
kbdiag server params --name hot_standby_feedback
```

- If you also need to verify WAL replay throughput on a standby or WAL generation throughput on a primary, run `kbdiag status sample --duration 10s` (WAL rate reflects generation on primary and replay on standby).

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — `kbdiag` never promotes or fails over nodes
> `kbdiag` never runs `repmgr standby promote`, switchover, fencing, or `pg_drop_replication_slot()`. Always confirm fencing and node roles directly against every node before manual HA operations.

| Finding | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| Standby replay lag increasing while `streaming` | Check standby waits (`kbdiag session waits`), replay rate (`kbdiag status sample --duration 10s`), and long read queries causing replay conflicts | Offload conflicting long standby reads, tune `max_standby_streaming_delay`, or check standby disk I/O |
| WAL receiver stopped / disconnected | Check primary reachability, `kbdiag wal archive`, and `kbdiag ha slots` | Repair network/auth/archive gap; if required WAL was already recycled on primary, rebuild standby (`repmgr standby clone` / `sys_basebackup`) |
| Multi-primary (`active_primaries > 1` in `ha` / `cluster.primaries` `WARN` in `ha cluster`) | Connect directly to every candidate node with `kbdiag status` and `kbdiag ha` to verify actual roles | Fence the stale primary immediately and reconcile split-brain manually per cluster DR runbook |
| Inactive slot filling disk | Confirm downstream consumer status via `kbdiag ha slots` and `kbdiag space` | Reconnect consumer or manually drop obsolete slot on primary after approving rebuild |

## Related command manuals {#related}

- [ha — Replication links, slots & repmgr cluster]({{< relref "/docs/reference/ha" >}})
- [wal — WAL archiving, checkpoints & retention]({{< relref "/docs/reference/wal" >}})
- [status — Node role, connections & WAL rate sampling]({{< relref "/docs/reference/status" >}})
- [txn — Horizon pins & standby feedback]({{< relref "/docs/reference/txn" >}})
- [server — Cluster parameters & per-node license check]({{< relref "/docs/reference/server" >}})
