---
title: "Lock waits & blocking chains"
description: "Trace blocking roots, queued DDL predecessors, active sessions, and 2PC holders without running intrusive writes."
weight: 10
---

Use this playbook when application queries stall on relation or row locks, DDL queues up behind open transactions, `kbdiag status` surfaces lock-wait pressure or coverage gaps, or `kbdiag check` raises a lock-wait alert.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: rising `Lock` waits in `kbdiag session waits`, client timeouts, queued `ALTER TABLE` / `TRUNCATE` / `CREATE INDEX` statements blocking subsequent conflicting requests.
- **Read-only guardrails**: every diagnostic session sets `default_transaction_read_only = on`, `lock_timeout = 500ms`, `--timeout` (default `10s`), and `--total-timeout` (default `30s`).
- **Privilege & version boundaries**:
  - Without `sys_monitor` (or superuser), other users' SQL text is masked (`<insufficient privilege>`). On kernels without `sys_locks.waitstart` (KES V8R6), wait duration is estimated from `state_change` and also masked when `query` is redacted or `track_activities=off`, degrading top-level verdict to `UNKNOWN` only when no confirmed `WARN`/`FAIL` exists. On KES V9R2, `sys_locks.waitstart` remains readable so wait duration can still be computed even when SQL text is masked.
  - Prepared transactions (`2PC`) exist in `sys_prepared_xacts` **only on the primary**; if a blocker shows `PID 2PC` (`0`), verify it on the primary.

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag lock --tree"] --> B{"Root blocker type?"}
  B -- "Regular PID" --> C["Step 2: kbdiag session 12345"]
  B -- "PID 2PC (0)" --> D["Step 3: kbdiag txn (on primary)"]
  C --> E{"idle in transaction or active SQL?"}
  E -- "Long open txn / horizon pin" --> D
  E -- "Active query or queued DDL" --> F["Step 4: Confirm owner & manual remediation"]
  D --> F
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Build the blocking tree

Run `kbdiag lock --tree` first to see the full wait hierarchy instead of chasing an intermediate waiter. A queued DDL request (such as `AccessExclusiveLock`) can sit ahead in the lock queue and block subsequent conflicting requests behind it even before acquiring its own lock.

```bash
kbdiag lock --tree
kbdiag lock <pid>
kbdiag lock --table public.orders
```

- `kbdiag lock <pid>` and `kbdiag lock --table public.orders` narrow the **displayed** chain only; `GLOBAL FINDINGS` still evaluates the full collected lock snapshot.
- `kbdiag lock` enforces a dual collection budget: `5000` lock rows and `50` waiting PIDs for blocker-edge traversal. If either cap overflows, the verdict degrades to `UNKNOWN` unless a confirmed `WARN` already exists.
- Cross-database OIDs in cluster-wide `sys_locks` are never resolved against same-named tables in the current database.

### Inspect the root holder session

Drill into the root blocker PID with `kbdiag session <pid>`. Snapshots can shift between commands, so re-check state, transaction age, and wait events together.

```bash
kbdiag session <pid>
```

- For `idle in transaction` sessions, `kbdiag session <pid>` labels the last executed query as `LAST SQL`. Note that being `idle in transaction` only proves the transaction is open—confirm via the lock tree that it is actually holding the conflicting lock.
- Look for `wait_event`, `xact_age`, held vs waiting lock modes, and application name (`application_name`) to identify the owning service.
- If `kbdiag session <pid>` hits privilege masking (`redacted[]`) or `track_activities=off`, verdict degrades to `UNKNOWN` only when no confirmed `WARN` (such as an observable long `idle in transaction` or lock wait) is present.

### Verify 2PC & transaction horizon holders

If the blocking tree reports `PID 2PC` (`0`), or if the root holder is an old transaction pinning cleanup, inspect transactions and prepared transactions with `kbdiag txn`.

```bash
kbdiag txn
kbdiag txn --xid 12345
kbdiag txn --gid prep_order_01
```

- `--xid` (positive `uint64`) and `--gid` (non-empty string) are mutually exclusive.
- Run `kbdiag txn` on the **primary** when investigating `2PC`: running `kbdiag txn --gid <gid>` on a standby returns `UNKNOWN` because `sys_prepared_xacts` is empty on standbys.
- If `txn.prepared_blocker_ambiguous` appears, it means the target matched a prepared transaction, a waiter's blocker set contains `0` (`2PC`), and multiple prepared transactions exist so `kbdiag` cannot prove which specific GID is holding that waiter.

### Re-verify before acting

Before escalating or intervening, run `kbdiag lock --tree` one more time to confirm the blocker has not already cleared or shifted to a new root PID.

```bash
kbdiag lock --tree --lock-wait-warn 5
```

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — `kbdiag` never kills sessions
> `kbdiag` never runs `pg_cancel_backend()`, `pg_terminate_backend()`, or `ROLLBACK PREPARED`.
> - For regular sessions (`pg_cancel_backend` / `pg_terminate_backend`), always execute manually **on the same node where that session was observed**, after re-verifying its PID, user, current SQL, and transaction identity—**never** take a standby PID and execute it on the primary.
> - Only `2PC` resolution (`COMMIT PREPARED` / `ROLLBACK PREPARED`) must be verified and executed on the **primary**.

| Situation | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| Root holder is an active runaway query | Re-run `kbdiag session <pid>` on the same node to confirm PID, user, progress, and SQL text | Coordinate with owner, then on the **same node** prefer query cancel (`pg_cancel_backend`) before session terminate (`pg_terminate_backend`) |
| Root holder is `idle in transaction` | Confirm open duration, owner, and held locks on the same node with `kbdiag session <pid>` and `kbdiag txn` | Have application commit/rollback cleanly; if orphaned, re-verify PID/user/transaction on the **same node** and terminate only after checking rollback impact |
| Queued DDL acting as key predecessor | Confirm in `kbdiag lock --tree` that the queued DDL is a key predecessor in the conflicting lock queue | Coordinate with the DDL owner before canceling it on the **same node**; after canceling, re-run `kbdiag lock --tree` to confirm whether other blockers remain, then reschedule DDL with an explicit `lock_timeout` |
| Orphaned `2PC` (`PID 2PC`) | Confirm GID, age, and owner on the **primary** via `kbdiag txn` | Verify transaction manager (XA/DTM) state before manually executing `COMMIT PREPARED` or `ROLLBACK PREPARED` on the **primary** |

## Related command manuals {#related}

- [lock — Blocking chains & lock waits]({{< relref "/docs/reference/lock" >}})
- [session — Active sessions, waits & PID drill-down]({{< relref "/docs/reference/session" >}})
- [txn — Long transactions, 2PC & xmin horizon]({{< relref "/docs/reference/txn" >}})
- [status — Instant instance overview]({{< relref "/docs/reference/status" >}})
