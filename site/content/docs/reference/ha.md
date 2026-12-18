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
kbdiag ha                                   # HA summary (replication, slots, WAL, archive)
kbdiag ha repl                              # streaming replication downstreams/upstream & lag
kbdiag ha slots                             # list all replication slots & WAL retention
kbdiag ha slots repmgr_slot_2               # drill into one replication slot
kbdiag ha cluster -d esrep                  # repmgr cluster nodes, events & sync config
kbdiag ha --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `kbdiag ha` | High-availability overview combining replication, slots, WAL, and archive status |
| `kbdiag ha repl` | Primary downstream list (`sys_stat_replication`) or standby upstream/replay status (`sys_stat_wal_receiver`) |
| `kbdiag ha slots [name]` | Slot WAL retention (`restart_lsn`), `xmin`/`catalog_xmin`, active state, and V9R2 `wal_status` (V8 notes version capability) |
| `kbdiag ha cluster` | `repmgr` node topology, recent events (`--events-limit`, default `20`), and local `repmgr.conf` sync check (default `-d esrep`) |
| `--json` | Structured JSON (`repl.*`, `slot.list`, `slot.detail`, `cluster.*`) |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: Detached or split-brain cluster nodes, invalidated replication slot, or critical sync replication outage.
- **`WARN` (`exit=1`)**: `slot.inactive` (inactive slot retaining WAL or holding `xmin`), replication lag/paused replay, or `repmgr` sync mismatch.
- **`OK` (`exit=0`)**: Streaming replication active with healthy slots and consistent cluster topology.
- **`UNKNOWN` (`exit=3`)**: Missing `esrep`/`repmgr` metadata on `ha cluster`, remote `repmgr.conf` skipped (`not_applicable` on standby), or missing slot name on `ha slots <name>`.

## Next Steps

- Inactive slot holding `xmin` or WAL: inspect `kbdiag wal retention` and `kbdiag txn --xid=<xmin>`.
- Standby replay paused or disconnected: check `kbdiag status` on the standby node.
