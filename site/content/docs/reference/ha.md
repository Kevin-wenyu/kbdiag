---
title: "ha: replication, slots and repmgr cluster"
linkTitle: "ha"
description: "Inspect high-availability summary, streaming replication lag, replication slots, and repmgr cluster topology."
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

When replication falls behind or roles change, compare live replication with the repmgr topology.

## Common commands

```bash
kbdiag ha
kbdiag ha repl
kbdiag ha slots
kbdiag ha slots repmgr_slot_2
kbdiag ha cluster -d esrep --events-limit 5
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/ha_summary_primary.txt.golden`

```text
ha OK  primary  system@local  db=esrep  2026-09-27 21:23:05+08

CLUSTER
  nodes=2  active_primaries=1  local=node1 (primary)

REPLICATION
  synchronous_standby_names=ANY 1( node2)  synchronous_commit=remote_apply
  downstreams=1  synchronous_now=1  max_replay_lag_bytes=0 bytes
```

## Key signals and next steps

- For a named slot, `wal_status=lost` fails and `unreserved` warns. Check the consumer and restart position. A missing slot yields `UNKNOWN`.
- Inactive or detached nodes, inactive slots and paused replay warn. Role conflicts or an unexpected active primary count trigger WARN. Verify on each node.
- Sync configuration mismatches or too few synchronous candidates warn. Missing cluster metadata can yield UNKNOWN.
- Lag has no universal alarm threshold. Even with `OK`, compare individual downstreams because peak byte and time lag may come from different standbys.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
