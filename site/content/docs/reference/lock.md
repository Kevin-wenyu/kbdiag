---
title: "lock: blocking chains and DDL queue predecessors"
linkTitle: "lock"
description: "Inspect lock waits, blocker trees, and DDL queue predecessors."
weight: 40
aliases: ["/docs/reference/locks/"]
---

## Purpose {#purpose}

`kbdiag lock` traces active lock waits back to their root holders and highlights queued DDL statements (such as `ALTER TABLE` or `LOCK TABLE`) blocking downstream readers and writers. Visible alias: `locks`.

## Common commands {#commands}

```bash
# List root blockers and waiting sessions
kbdiag lock

# Expand full multi-level blocking trees
kbdiag lock --tree

# Focus on a single table or a single waiting/blocking PID
kbdiag lock --table public.orders --limit 100
kbdiag lock <pid> --lock-wait-warn 5
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag lock` | `--limit` | `50` | Maximum waiting rows displayed (`0` = unlimited). Does not narrow rule evaluation or root-blocker detection. |
| `kbdiag lock` | `--lock-wait-warn` | `10` | Lock wait duration in seconds before triggering `WARN` (`>= 0`). |
| `kbdiag lock` | `--table` | — | Filter displayed lock waits to a specific relation (e.g. `public.orders`). |
| `kbdiag lock` | `--tree` | `false` | Render full multi-level blocking chains instead of only direct blocker summary. |

Optional positional argument: `[pid]` (positive `int32`) prioritizes that PID and its directly connected blockers/waiters ahead of other lock rows.

## Real output and field guide {#output}

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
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

  ... 2 more waiters (--limit 0)

NEXT
  kbdiag session 100
  kbdiag txn
  kbdiag lock --tree
```

- **`[DDL queue predecessor]`**: identifies a queued DDL waiter (e.g. `PID 101` waiting for `AccessExclusiveLock`) that is simultaneously blocking downstream `AccessShareLock` queries behind it — killing downstream readers will not clear the pileup.
- **`PID 2PC`**: `sys_blocking_pids()` returned `0`, indicating an unfinished two-phase prepared transaction holds the lock; inspect it with `kbdiag txn`.
- **`<=Ns (est.)`**: on KES V8R6 (`sys_locks.waitstart` absent), wait time is upper-bounded from `sys_stat_activity.state_change`.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `lock.waiting` | `WARN` | Any ungranted lock wait with `wait_s >= --lock-wait-warn` (default `10s`). |
| Budget overflow / masking | `UNKNOWN` | Triggered when lock rows exceed `5000`, waiting PIDs exceed `50`, wait times are masked, or query fails (never masks an already-confirmed `WARN`). |

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] Dual collection budgets, cross-database OIDs, and V8R6 wait times
> - **Dual collection budgets**: `kbdiag lock` enforces a **`5000` lock-row budget** (using a `LIMIT 5001` sentinel) and a **`50` waiting-PID budget** for `sys_blocking_pids()` (`LIMIT 51` sentinel). Exceeding either cap marks coverage partial (`StatusSkipped` / `EdgesPartial`) and degrades verdict to `UNKNOWN` rather than pretending the chain is complete.
> - **Cross-database relation OIDs**: `sys_locks` is instance-wide, but `kbdiag` joins `sys_class` **only** when `l.database = 0` (shared object) or `l.database = current_database()`. Locks in other databases render as `<datname>.<oid>` and are never misresolved to a same-OID table in the current database.
> - **KES V8R6 vs V9**: V9 reads exact `sys_locks.waitstart`; V8R6 falls back to `state_change` (`<=Ns (est.)`).
> - **Non-`sys_monitor` masking**: waiters whose `state_change`/`query` is hidden appear as `? (masked)` and trigger `UNKNOWN` if no `WARN` is confirmed.

## JSON operation ID {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag lock` | `locks` |

## Related playbooks {#scenarios}

- [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})
- [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}})
