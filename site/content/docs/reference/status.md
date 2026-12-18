---
title: "status: instance overview and short-window sampling"
linkTitle: "status"
description: "Check instance version, role, replication, activity, license, connections, local disk, and bounded workload sampling (status sample)."
weight: 10
aliases: ["/docs/reference/profile/"]
---

## Purpose {#purpose}

`kbdiag status` is the first command to run on any KingbaseES instance: it verifies server identity, recovery role, connection headroom, replication status, license validity, and local disk space in one quick snapshot. `kbdiag status sample` samples database deltas, WAL rate, and wait distribution over a short bounded window (`1s`–`60s`).

## Common commands {#commands}

```bash
# Quick instance health snapshot
kbdiag status

# Short-window workload sampling (default 10s)
kbdiag status sample

# 30s sample window (raise --total-timeout to at least duration + 5s)
kbdiag --total-timeout 40s status sample --duration 30s

# Machine-readable JSON snapshot
kbdiag status --json
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag status` | — | — | Single-pass instance overview (`point` + `counter` facts). |
| `kbdiag status sample` | `--duration` | `10s` | Bounded sampling window in `1s`..`60s` (`1s` ticks). Validation requires `--total-timeout` strictly `> duration + 2s` (fractional seconds accepted, e.g. `--duration 60s` requires `> 62s`, such as `62.5s` or integer `63s`); error hints recommend `duration + 5s` (e.g. `65s`) as a safe margin. |

## Real output and field guide {#output}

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

- **`connections` vs `clients`**: `connections` is `sum(numbackends)` from `sys_stat_database` (**includes** `kbdiag`'s own diagnostic session); `clients` counts client backends from `sys_stat_activity` (**excludes** `kbdiag` itself).
- **`lock_wait`**: measured from `sys_locks.waitstart` on KES V9; marked `not_applicable` on V8R6.
- **`data_disk` / `wal_disk`**: computed from non-root capacity `used / (used + avail) * 100`. When `sys_wal` shares the same filesystem (`FSID`) as `data_directory`, `wal_disk` is `not_applicable`.
- **`databases`**: skipped if remaining `--total-timeout` budget is `<= --timeout`.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `inst.connections` | `FAIL` | `usable = max_connections - superuser_reserved_connections` (`usable > 0`) and `connections >= usable`. There is **no** fixed 80%/90% warning threshold. |
| `inst.disk` / `status.wal_disk` | `WARN` / `FAIL` | Filesystem usage `>= 90%` (`WARN`) or `>= 95%` (`FAIL`) using `used / (used + avail)`. |
| `inst.upstream` | `WARN` | Standby has no WAL receiver, `status != "streaming"`, or while streaming both `wal_receiver_timeout_s > 0` and `last_msg_age_s > wal_receiver_timeout_s` (both valid; when timeout is `0`, streaming can still be `OK`). |
| `status.oldest_xact` | `WARN` | Oldest visible client transaction `>= 300s` (`5m`). |
| Merged core rules | `WARN` / `FAIL` | Merges license (`license.expiring` / `license.expired`), replication (`repl.sync_short`, `repl.replay_paused`), inactive slots (`slot.inactive`), and archive (`archive.failing`, `archive.noop`). |
| `profile.deadlocks` (`status sample`) | `WARN` | Any valid database delta records `deadlocks > 0`. |
| `profile.temp_spill` (`status sample`) | `WARN` | Total temp spill `>= 64 MiB` or spill rate `>= 10 MiB/s` during the sample window. |
| `profile.lock_waits` (`status sample`) | `WARN` | At least 3 samples observe lock waits and `max_lock_wait_age >= 10s`. |

## Boundaries and edge cases {#boundaries}

> [!WARNING] Sampling consistency and connection boundaries
> - **Remote TCP / loopback**: `localhost`, `127.0.0.1`, and `::1` are TCP (`location: "remote"`). `data_disk` and `wal_disk` become `not_applicable` on remote connections.
> - **`status sample` `--duration 60s`**: default `--total-timeout` is `30s`. Hard validation requires `--total-timeout` strictly `> --duration + 2s` (`--total-timeout` accepts fractional seconds, so `--duration >= 28s` fails unless `--total-timeout` is raised, e.g. strictly `> 62s` such as `62.5s` or integer `63s` for `60s`); `duration + 5s` (e.g. `65s`) is the safe margin recommended in error messages, not the hard lower bound.
> - **`status sample` invalidation**: role switch (`InRecovery` change), `stats_reset` change, counter decrease, database create/drop, `track_counts=off`, `track_activities=off`, missed ticks, or masked waits degrade the window to `UNKNOWN` (unless a `WARN` is already confirmed).
> - **WAL rate direction**: `status sample` measures WAL **generation** on primary and WAL **replay** on standby.

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag status` | `status` |
| `kbdiag status sample` | `profile` |

## Related playbooks {#scenarios}

- [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})
- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
- [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}})
