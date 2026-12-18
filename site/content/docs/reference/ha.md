---
title: "ha: replication, slots and repmgr cluster"
linkTitle: "ha"
description: "Inspect high-availability summary, streaming replication lag, replication slots, and repmgr cluster topology."
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

Inspect high availability and replication under one root: `ha` (default summary), `ha repl` (native kernel streaming replication, sync state, and byte/time lag), `ha slots [name]` (replication slot WAL retention, `xmin`/`catalog_xmin`, and consumer status), and `ha cluster` (external `repmgr` topology and events, defaulting to database `esrep`). Read-only: never drops slots, pauses replay, or modifies `repmgr`.

## Usage

```bash
kbdiag ha                                   # cluster, replication, slots, WAL, archive
kbdiag ha repl                              # streaming replication downstreams/upstream & lag
kbdiag ha slots                             # list all replication slots & WAL retention
kbdiag ha slots repmgr_slot_2               # drill into one replication slot
kbdiag ha cluster -d esrep                  # repmgr cluster nodes, events & sync config
kbdiag ha --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `kbdiag ha` | Combine cluster topology, replication, slots, WAL and archive evidence. |
| `kbdiag ha repl` | Primary downstream list (`sys_stat_replication`) or standby upstream/replay status (`sys_stat_wal_receiver`) |
| `kbdiag ha slots [name]` | Slot WAL retention (`restart_lsn`), `xmin`/`catalog_xmin`, active state, and V9R2 `wal_status` (V8 notes version capability) |
| `kbdiag ha cluster` | `repmgr` node topology, recent events (`--events-limit`, default `5`), and local `repmgr.conf` sync check (default `-d esrep`) |
| `--json` | Summary evidence includes `cluster.*`, `repl.*`, `slot.list`, WAL and archive probes. Named slots use `slot.detail`. |

## Verdict & Reading Output

- **FAIL (2)** on `ha slots <name>` when `wal_status=lost`. The same detail check reports WARN for `unreserved`.
- **WARN (1)** for inactive slots, inactive or detached nodes, an unexpected number of active primaries, role or sync configuration mismatches, too few synchronous candidates or paused replay. Verify a suspected split-brain on the nodes.
- **OK (0)** means no rule fired within covered scope. Lag alone has no universal alert threshold.
- **UNKNOWN (3)** when required evidence is missing, for example a named slot was not found or cluster metadata is inaccessible.

On the primary, `max_replay_lag_bytes` and `max_replay_lag_time` may come from different standbys. `ha repl` shows sender PID, sync priority and write/flush lag. Slot detail floors negative retained bytes at zero. A visible `.ready` queue is reported even if archive status is unavailable.

## Next Steps

- Inactive slot holding `xmin` or WAL: inspect `kbdiag wal retention` and `kbdiag txn --xid=<xmin>`.
- Standby replay paused or disconnected: check `kbdiag status` on the standby node.
