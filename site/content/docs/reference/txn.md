---
title: "txn: open transactions, 2PC and XID horizons"
linkTitle: "txn"
description: "Inspect open transactions, prepared 2PC transactions, and oldest xmin/xid vacuum horizon holders."
weight: 50
---

Identify long-running transactions, unfinished two-phase commits (`2PC`), and the session, `2PC`, or replication slot holding back the vacuum horizon. Read-only: never commits, rolls back, or cancels transactions.

## Usage

```bash
kbdiag txn                              # open txns, 2PCs, and oldest horizon holder
kbdiag txn --xid=9007199254740993       # drill down one XID (owner vs horizon_reference)
kbdiag txn --gid='app_tx_01'            # drill down one prepared 2PC by exact raw GID
kbdiag txn --xact-warn 600 --prepared-warn 600
kbdiag txn --limit 20                   # display cap (0 for all; rules judge all)
kbdiag txn --json                       # raw 64-bit XID strings (txn.target) and raw 2PC GIDs
```

## Key Options

| Option | Effect |
|---|---|
| `--xid <uint64>` | Drill down into one positive uint64 transaction ID, separating actual owners (`backend_xid`, `2PC`) from snapshot/slot horizon references |
| `--gid <string>` | Drill down into one prepared (`2PC`) transaction by exact untrimmed GID |
| `--xact-warn <sec>` | WARN age threshold for open transactions (default `300`s) |
| `--prepared-warn <sec>` | WARN age threshold for prepared `2PC` transactions (default `900`s) |
| `--limit <N>` | Max open-transaction rows rendered (`0` unlimited; prepared `2PC` rows remain unlimited and verdict evaluates all rows) |
| `txn --json` | `session.activity`, `txn.prepared`, `slot.list`, `txn.feedback`, `txn.horizon`, `txn.horizon_holders` |
| `txn --xid` / `txn --gid` (`--json`) | `txn.target`, `txn.long`, `session.activity`, `txn.prepared`, `lock.list`, `slot.list`. XIDs are strings. GIDs retain whitespace. |

## Verdict & Reading Output

- **WARN (1)** covers `txn.long`, `txn.prepared` and confirmed long waits involving the target. For an ownerless horizon reference, `slot.inactive` warns when an inactive slot holds the target XID in `xmin` or `catalog_xmin`, regardless of duration.
- **`UNKNOWN` (`exit=3`)**: `session.activity` unavailable/masked, missing probes, target not found (`txn.not_found`), `--gid` run on a standby (`txn.prepared = not_applicable`), or `blocked_by=[0]` ambiguity when multiple concurrent `2PC`s are active (never blindly misattributed). On standbys, the `HORIZON` sub-summary (`txn.horizon`) is `UNKNOWN` (`primary_cleanup` blind spots) without overriding the normal `txn` top-level local verdict.
- **Usage error (`exit=64`)**: `--xid` and `--gid` together, `--xid <= 0`/non-decimal, or empty `--gid=""`.
- **Owner vs horizon isolation & `txn.feedback` topology limit**: Sessions or slots holding only `backend_xmin` / `slot.xmin` / `catalog_xmin` are separated from actual XID owners (`backend_xid`, `2PC`) and `catalog_candidate_xid` is isolated from `user_table_candidate_xid`. Under `repmgr` slotted topologies (`primary_slot_name`), standby `hot_standby_feedback` is recorded in the physical slot's `xmin` (`slot_retainer`) while `sys_stat_replication.backend_xmin` remains `NULL`. Non-null `backend_xmin` (`feedback_retainer`) only occurs for slotless physical standbys (verified on a temporary slotless KES V8 standby; the KES V9R2 non-null `backend_xmin` branch is unit-test verified only). On standbys, check `2PC` and full horizon coverage on the primary and never commit/roll back without consulting the coordinator.

For `--xid` or `--gid`, compare sessions, locks and prepared transactions. `prepared_database` identifies the database and `prepared_age` formats `prepared_age_s`.

## 2PC fixture with lowered thresholds (`--xact-warn 1 --prepared-warn 1`)

The header lists alerts and gaps in horizon coverage. A missing source can hide an older holder. Open transactions show `user@client/db`, the application and SQL when visible. For 2PC, start with `lock` and inspect the quoted GID. NEXT omits the GID command for non-ASCII or control characters.

```text
txn WARN  primary  system@local  2026-09-26 19:42:53+08
WARN  two-phase transaction kbdiag_inj_2pc prepared 2s ago and not finished, holding back the vacuum horizon
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6175 user_table=6175 catalog=-
  xid=6175 owner 2PC kbdiag_inj_2pc
  Candidates do not prove tuple retention.

PREPARED TRANSACTIONS
  Check the 2PC coordinator before commit/rollback.
  xid=6175 age=2s gid=kbdiag_inj_2pc system/test

NEXT
  kbdiag lock
  kbdiag txn --gid 'kbdiag_inj_2pc'
```

## Related Commands

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect a long transaction PID's current SQL and held locks
- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — inspect replication slots retaining `xmin` or `catalog_xmin`
- [`kbdiag maint vacuum`]({{< relref "/docs/reference/maint" >}}) / [`kbdiag maint freeze`]({{< relref "/docs/reference/maint" >}}) — measure dead-tuple accumulation and XID age impact
