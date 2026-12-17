---
title: "lock: blocking chains and DDL queue predecessors"
linkTitle: "lock"
description: "Inspect lock waits, blocker trees, and DDL queue predecessors."
weight: 40
aliases: ["/docs/reference/locks/"]
---

Find who holds locks, who is waiting in the queue, and whether a blocked DDL request is stalling downstream reads or writes. Read-only: never terminates holders or drops locks.

## Usage

```bash
kbdiag lock                       # active blockers and waiters summary
kbdiag lock --tree                # blocking hierarchy + DDL predecessors
kbdiag lock 91815                 # focus display on chains touching PID 91815
kbdiag lock --table public.orders # focus display on chains for one table
kbdiag lock --tree --limit 100    # raise waiter display cap (0 for all)
```

## Key Options

| Option | Effect |
|---|---|
| `--tree` | Expand waiter identities and visible SQL within the chain |
| `--table <name>` | Filter displayed chains to one relation (resolved within current database) |
| `--lock-wait-warn <sec>` | Wait duration threshold for `WARN` (default `10`s) |
| `--limit <N>` | Cap rendered waiting PIDs (`0` unlimited); blocker edge lookup samples up to 50 global waiting PIDs |

## Verdict and output

A clean snapshot shows the instance header and `No lock waits observed.` Otherwise, read the alerts and `SUMMARY`, then inspect the state, transaction age, application and SQL under `ROOT BLOCKERS`. The `blocks` count includes each downstream session once.

- A wait at or above the threshold yields WARN (1). DDL queue and 2PC notices do not change the threshold. If the GID is unavailable, check `gid=?` with `kbdiag txn`.
- Only a non-null V9 `waitstart` gives an exact duration. V8R6 and V9 rows without a start use `state_change`. Read `<=2m (est.)` as an estimated upper bound. Hidden durations appear as `? (masked)`. Masked transaction ages and SQL are omitted.
- `UNPROBED WAITERS` groups PIDs whose blockers were never queried. A completed lookup with no visible blocker has a separate label. Incomplete evidence yields UNKNOWN (3) unless a warning is confirmed.
- A shared waiter expands once under the parent affecting the most sessions. Cycles stop at `[cycle -> PID …]`. PID and table filters intersect connected components. The verdict covers all collected requests. For a remote database name followed by an OID, use `NEXT` to resolve the relation in that database.

## Example (test fixture, `--limit 0`)

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
WARN  2PC prepared transaction (gid=?) holds ShareLock on public.长表名, blocking 1 session
WARN  DDL queue pileup: PID 101 waiting AccessExclusiveLock on public.orders blocks 2 downstream sessions
UNKNOWN  wait_time: 1 waiting row masked (insufficient_privilege)
SUMMARY  5 waiting sessions  5 lock requests  2 root blockers  1 unprobed

ROOT BLOCKERS
  PID 100  state=idle in transaction  xact=3m3s  alice@10.0.0.8  app=订单服务  blocks=3
    holds  public.orders (AccessExclusiveLock)
    sql    LOCK TABLE public.orders IN ACCESS EXCLUSIVE MODE
    +- PID 101 [DDL queue predecessor]  AccessExclusiveLock on public.orders  waited 2m
    +- PID 102  AccessShareLock on public.orders  waited <=30s (est.) (also blocked by PID 101)
    +- PID 103  AccessShareLock on public.orders  waited ? (masked) (also blocked by PID 101)
  PID 2PC  blocks=1
    holds  public.长表名 (ShareLock)
    +- PID 104  ExclusiveLock on public.长表名  waited <=0s (est.)

UNPROBED WAITERS (1)
  +- PID 105 [blocker unprobed]  ShareLock on transactionid (row/txn lock wait)  waited <=5s (est.)

NEXT
  kbdiag session 100
  kbdiag txn
  kbdiag lock --tree
```

## Related Commands

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect the root holder PID's transaction state and full SQL
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — investigate `2PC` prepared transactions or long open blockers
- [`kbdiag progress`]({{< relref "/docs/reference/session" >}}) — check whether an index build or vacuum is waiting on snapshots
