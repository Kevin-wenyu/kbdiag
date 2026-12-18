---
title: "ha: replication, slots and repmgr cluster"
linkTitle: "ha"
description: "Inspect high-availability summary, streaming replication lag, replication slots, and repmgr cluster topology."
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

## Purpose {#purpose}

`kbdiag ha` (and `kbdiag ha summary`) consolidates streaming replication, replication slots, WAL/archive status, and `repmgr` metadata (when available in the connected database) into a single HA summary. Subcommands drill into `ha repl` (alias `replication`), `ha slots [name]`, and `ha cluster`.

## Common commands {#commands}

```bash
# HA overview in the currently connected database
kbdiag ha
kbdiag ha summary

# Kernel streaming replication status (primary downstreams / standby upstream & replay)
kbdiag ha repl

# List replication slots or inspect one named slot
kbdiag ha slots
kbdiag ha slots repmgr_slot_2

# Inspect repmgr cluster topology & events (auto-selects esrep unless -d is passed)
kbdiag ha cluster
kbdiag ha cluster --events-limit 10
kbdiag ha cluster -d esrep --events-limit 0
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag ha` | — | — | Combined HA overview in the currently connected database (`-d`). |
| `kbdiag ha summary` | — | — | Explicit summary route identical to `kbdiag ha` (`ha.summary`). |
| `kbdiag ha repl` | — | — | Native streaming replication state, synchronous standby counts, and replay pause status (alias: `replication`). |
| `kbdiag ha slots` | — | — | List all replication slots, or drill into one named slot (`kbdiag ha slots <name>`). |
| `kbdiag ha cluster` | `--events-limit` | `5` | Maximum `repmgr.events` rows displayed (`>= 0`, `0` shows all up to the 20-event collection cap). |

## Real output and field guide {#output}

```text
ha OK  primary  system@local  db=esrep  2026-09-27 21:23:05+08

CLUSTER
  nodes=2  active_primaries=1  local=node1 (primary)

REPLICATION
  synchronous_standby_names=ANY 1( node2)  synchronous_commit=remote_apply
  downstreams=1  synchronous_now=1  max_replay_lag_bytes=0 bytes

SLOTS
  count=1  inactive=0  largest_slot_span=0 bytes

WAL & ARCHIVE
  lsn=0/A9128C08  file=0000000300000000000000A9  current_tli=3
  sys_wal=179 files, 2688 MB  max_wal_size=1024 MB  wal_keep=8192 MB
  archive_mode=off  .ready=0

NEXT
  kbdiag ha cluster
  kbdiag ha repl
  kbdiag ha slots
  kbdiag wal
  kbdiag wal archive
```

- **Database selection difference**: `kbdiag ha` / `kbdiag ha summary` queries **only** the currently connected database (`-d`, default `test`), whereas `kbdiag ha cluster` automatically tries **`esrep`** unless `-d`/`--dbname` is passed on the CLI (`KINGBASE_DATABASE`/`PGDATABASE` does not override `esrep`).

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `inst.upstream` (`ha repl`) | `WARN` | Standby has no WAL receiver, `status != "streaming"`, or while streaming both `wal_receiver_timeout_s > 0` and `last_msg_age_s > wal_receiver_timeout_s` (both valid; when timeout is `0`, streaming can still be `OK`). |
| `repl.replay_paused` (`ha repl`) | `WARN` | Standby `sys_is_wal_replay_paused()` is `true`. |
| `repl.sync_short` (`ha repl`) | `WARN` | Primary `synchronous_commit` in (`on`, `remote_write`, `remote_apply`) and `synchronous_standby_names` requires `N > 0`, but fewer than `N` connected walsenders are `sync`/`quorum`. |
| `slot.inactive` (`ha slots`) | `WARN` | Any replication slot has `active = false` (reports retained WAL, `xmin`, `catalog_xmin`). |
| `slot.wal_lost` (`ha slots <name>`) | `WARN` / `FAIL` | Named slot reports `wal_status = "unreserved"` (`WARN`) or `"lost"` (`FAIL`). |
| `cluster.primaries` (`ha cluster`) | `WARN` | More than **1** active primary listed in `repmgr.nodes` (metadata split-brain signal). |
| `cluster.inactive` (`ha cluster`) | `WARN` | Any node in `repmgr.nodes` has `active = false`. |
| `cluster.role_mismatch` (`ha cluster`) | `WARN` | Local node's `repmgr.nodes.type` disagrees with actual database recovery role. |
| `cluster.detached` (`ha cluster`) | `WARN` | Active standby listed in `repmgr.nodes` has no matching `application_name` walsender on primary. |
| `cluster.sync_degraded` (`ha cluster`) | `WARN` | Local `repmgr.conf` specifies `synchronous` in (`sync`, `quorum`, `all`) but `synchronous_standby_names` is empty. |

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] Lag thresholds, repmgr semantics, and event collection cap
> - **No universal byte/second lag alert threshold**: `ha repl` reports exact replay/write/flush lag bytes and durations for operator judgment rather than hardcoding an arbitrary byte or second threshold that varies wildly by workload.
> - **`repmgr` `active=false` does not prove a node is down**: `repmgr.nodes` is cluster metadata; `cluster.inactive` flags metadata state, and live reachability/role must be confirmed on each node directly.
> - **20-event collection ceiling**: `ha cluster` always collects at most **`20`** recent rows from `repmgr.events`; `--events-limit` (default `5`, `0` = all `20`) only bounds display.
> - **`esrep` fallback behavior**: when `esrep` does not exist (`3D000`), `ha cluster` falls back cleanly (`not_applicable`); when `esrep` denies permissions, it reports `StatusSkipped` (`UNKNOWN`) instead of exit `69`.
> - **Local `repmgr.conf` lookup**: `cluster.sync_degraded` reads `$sys_bindir/../etc/repmgr.conf` (max 1 MiB) only on a local Unix socket on the primary; remote TCP marks `cluster_sync` `UNKNOWN`.
> - **Missing slot (`ha slots <name>`)**: emits `slot.not_found` with verdict **`UNKNOWN`**.

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag ha`, `kbdiag ha summary` | `ha.summary` |
| `kbdiag ha repl` | `repl` |
| `kbdiag ha slots` | `slots` |
| `kbdiag ha cluster` | `cluster` |

## Related playbooks {#scenarios}

- [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [`wal` reference]({{< relref "/docs/reference/wal" >}}) — correlate slot retention and `sys_wal` growth
- [`txn` reference]({{< relref "/docs/reference/txn" >}}) — check whether inactive slots or `hot_standby_feedback` pin the vacuum horizon
