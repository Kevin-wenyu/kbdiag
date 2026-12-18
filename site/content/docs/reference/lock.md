---
title: "lock: blocking chains and DDL queue predecessors"
linkTitle: "lock"
description: "Inspect lock waits, blocker trees, and DDL queue predecessors."
weight: 40
aliases: ["/docs/reference/locks/"]
---

Trace a blocked request to its root holder and any queued DDL blocking later requests.

## Common commands

```bash
kbdiag lock
kbdiag lock --tree
kbdiag lock 100
kbdiag lock --table public.orders
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/locks_pileup.txt.golden` · `--limit 3`

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
WARN  DDL queue pileup: PID 101 waiting AccessExclusiveLock on public.orders blocks 2 downstream sessions
UNKNOWN  wait_time: 1 waiting row masked (insufficient_privilege)
SUMMARY  5 waiting sessions  5 lock requests  2 root blockers  1 unprobed
```

## Key signals and next steps

- A wait of 10s triggers WARN even without a visible root. DDL or 2PC alerts require a downstream wait at that threshold. Check `gid=?` with `kbdiag txn`.
- Only a non-null V9R2 `waitstart` gives exact time. `(est.)` marks an upper bound from `state_change`, and `? (masked)` hides duration.
- Blocker lookups cover up to 50 waiting PIDs. `UNPROBED WAITERS` had no lookup. Incomplete evidence yields UNKNOWN unless WARN is confirmed.
- `blocks` counts distinct downstream PIDs. Inspect the root with `kbdiag session 100` in this example. Follow `NEXT` to resolve cross-database OIDs.
- PID and table filters intersect matching chains. Neither filters nor `--limit` narrow the verdict.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
