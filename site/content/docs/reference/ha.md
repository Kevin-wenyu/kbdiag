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

## Example output

Regression fixture `internal/scenario/testdata/ha_summary_primary.txt.golden`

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

Regression fixture `internal/scenario/testdata/repl_primary.txt.golden`

```text
ha repl OK  primary  system@local  2026-09-27 21:23:05+08

SYNC
  synchronous_standby_names : ANY 1( node2)  (any 1 of node2 must confirm)
  synchronous_commit        : remote_apply
  synchronous now           : 1 (node2)

DOWNSTREAMS
  NAME   ADDRESS         STATE      SYNC       SENT  FLUSHED  REPLAYED  REPLAY_LAG  LAST_REPLY
  node2  192.168.105.11  streaming  quorum  0 bytes  0 bytes   0 bytes           -      1s ago
    pid=1084078  sync_priority=1  write_lag=-  flush_lag=-
  1 downstream; lag columns are bytes/seconds behind this node's position
```

## Next Steps

- Inactive slot holding `xmin` or WAL: inspect `kbdiag wal retention` and `kbdiag txn --xid=<xmin>`.
- Standby replay paused or disconnected: check `kbdiag status` on the standby node.
