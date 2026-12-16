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
| `--tree` | Render blocking hierarchy and highlight `[DDL queue predecessor]` nodes |
| `--table <name>` | Filter displayed chains to one relation (resolved within current database) |
| `--lock-wait-warn <sec>` | Wait duration threshold for `WARN` (default `10`s) |
| `--limit <N>` | Cap rendered waiter rows (`0` unlimited); blocker edge lookup samples up to 50 global waiting PIDs |

## Verdict & Reading Output

- **`WARN` (`exit=1`)**: Waiting lock duration `>= --lock-wait-warn` (default `10`s), including waits blocked by an uncommitted prepared transaction (`2PC`).
- **`UNKNOWN` (`exit=3`)**: Non-monitoring users unable to read wait times see `UNKNOWN`; probe collection caps blocker edge lookups at 50 waiting PIDs globally (`--table` and `<pid>` filter display after collection without expanding the 50-PID global edge budget). In `lock --tree`, nodes beyond the edge budget (`BlockedBy == nil`) are labeled `[blocker unprobed]` (or `[root holder; blocker unprobed]` if they also block downstream waiters) rather than `[no visible blocker at snapshot]`.
- **V8R6 vs V9**: Versions lacking `sys_locks.waitstart` estimate upper-bound waits as `<=Ns (est.)` from `state_change`.

## Example (KES V9 Primary, `--tree`)

```text
lock  WARN  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-06T12:20:44Z)

OVERVIEW
--------
  waiting : 6 sessions, 6 lock requests

BLOCKING TREE
-------------
  PID 2PC [root holder]
    holds : transactionid xid=77390 ExclusiveLock gid=kbdiag_lab_2pc_shop
  +- PID 62630
      waits : ShareLock on transactionid xid=77390 (9m 28s)
      session : user=kbdiag_lab_settle app=settle-2pc
      sql : UPDATE account_ledger SET balance_cents = balance_cents +...
  PID 62620 [root holder]
    holds : public.orders AccessShareLock
    session : user=kbdiag_lab_bi app=bi-export
    sql : SELECT count(*) FROM orders WHERE id <= 100
  +- PID 62626 [DDL queue predecessor]
      holds : queued ahead for public.orders AccessExclusiveLock
      session : user=system app=flyway-migrate
      sql : ALTER TABLE orders ADD COLUMN IF NOT EXISTS kbdiag_lab_co...
    +- PID 62629,62631,62633,62634 (4 sessions)
        waits : AccessShareLock on public.orders (9m 28s)
        session : user=kbdiag_lab_order app=order-api
        sql : SELECT total_cents FROM orders WHERE id = 1

FINDINGS
--------
  [WARN] lock.waiting  session 62626 has waited 568s for AccessExclusiveLock on public.orders, blocked by 62620
  ...

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' session 62620  # inspect blocker (1 waiter)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' session 62626  # inspect blocker (4 waiters)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' txn  # inspect prepared blocker (2PC)
```

## Related Commands

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect the root holder PID's transaction state and full SQL
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — investigate `2PC` prepared transactions or long open blockers
- [`kbdiag progress`]({{< relref "/docs/reference/session" >}}) — check whether an index build or vacuum is waiting on snapshots
