---
title: "txn: open transactions, 2PC and XID horizons"
linkTitle: "txn"
description: "Inspect open transactions, prepared 2PC transactions, and oldest xmin/xid vacuum horizon holders."
weight: 50
---

## Purpose {#purpose}

`kbdiag txn` identifies long-running open transactions, unfinished two-phase prepared transactions (2PC), and the oldest `xid`/`xmin` horizon holders preventing `VACUUM` from reclaiming dead tuples. Visible alias: `trx`.

## Common commands {#commands}

```bash
# Overview of long transactions, 2PC, and vacuum horizon holders
kbdiag txn

# Tune warning thresholds and display limit
kbdiag txn --xact-warn 60 --prepared-warn 300 --limit 100

# Drill into a specific transaction ID (positive uint64)
kbdiag txn --xid 6170

# Drill into a specific two-phase prepared transaction by GID
kbdiag txn --gid order_2pc_42
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag txn` | `--gid` | — | Inspect a single two-phase prepared transaction by exact GID (non-empty string; mutually exclusive with `--xid`). |
| `kbdiag txn` | `--xid` | — | Inspect a single transaction ID (positive `uint64`; mutually exclusive with `--gid`). |
| `kbdiag txn` | `--limit` | `50` | Maximum open transactions / 2PC rows displayed (`0` = unlimited). Never narrows rule evaluation. |
| `kbdiag txn` | `--prepared-warn` | `900` | Prepared 2PC age in seconds before triggering `WARN` (`>= 0`). |
| `kbdiag txn` | `--xact-warn` | `300` | Open transaction age in seconds before triggering `WARN` (`>= 0`). |

## Real output and field guide {#output}

```text
txn WARN  primary  system@local  2026-09-26 19:41:17+08
WARN  session 801150 has had a transaction open for 16s, now idle in transaction
WARN  session 801314 has had a transaction open for 14s, now active
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6170 user_table=6170 catalog=-
  xid=6170 owner PID 801150
  xid=6170 snapshot_reference PID 801314
  Candidates do not prove tuple retention.

OPEN TRANSACTIONS
  PID 801150  idle in transaction  xact=16s
    xid=6170 xmin=-  system@local/test app=kbdiag_inj_idle_txn
    sql : select txid_current() as kbdiag_last, pg_sleep(1);
  PID 801314  active  xact=14s
    xid=- xmin=6170  system@local/test app=kbdiag_inj_long_query
    sql : select pg_sleep(3600);

NEXT
  kbdiag session 801150
  kbdiag session 801314
```

- **Owner vs horizon reference**: `kbdiag txn` strictly separates an **owner** (`backend_xid` or `sys_prepared_xacts.transaction`/`gid`) from a **horizon reference** (`backend_xmin`, `slot.xmin`, `slot.catalog_xmin`, or `hot_standby_feedback` `txn.feedback.backend_xmin`). A `snapshot_reference` can pin the vacuum horizon even without owning an XID.
- **Partial horizon honesty**: if any horizon source (`prepared`, `slots`, `repl_feedback`, or `sessions`) was skipped or masked, `kbdiag` warns `(older horizon holder may exist)`.

## Verdict rules and thresholds {#rules}

### Overview mode (neither `--xid` nor `--gid`)

| Finding ID | Level | Trigger condition |
|---|---|---|
| `txn.long` | `WARN` | Open session transaction age `>= --xact-warn` (default `300s`). |
| `txn.prepared` | `WARN` | Prepared 2PC age `>= --prepared-warn` (default `900s`). |
| `slot.inactive` | `WARN` | Inactive replication slot on primary (often pins `xmin` / `catalog_xmin`). |

### Target drill mode (`--xid` or `--gid`)

- **`owner` match**: evaluates `txn.long`, `txn.prepared`, and definite lock waits (`lock.waiting`). When the target matches a prepared transaction, a waiting session's blocker set contains `0` (2PC), and multiple prepared transactions exist so it is impossible to determine which specific prepared transaction blocks that waiter, `kbdiag` emits `txn.prepared_blocker_ambiguous` and marks verdict `UNKNOWN` (unless `WARN` is confirmed).
- **`horizon_reference` match**: reports `txn.horizon_reference` (plus `slot.inactive` `WARN` if a matching slot is inactive) without falsely labeling the holder as the XID owner.
- **`none` match**: emits `txn.not_found` and sets verdict **`UNKNOWN`**.

## Boundaries and edge cases {#boundaries}

> [!WARNING] Primary vs standby 2PC, XID width, and horizon semantics
> - **2PC lives on the primary**: `sys_prepared_xacts` on a standby does not show prepared transactions created on the primary. Running `kbdiag txn --gid <gid>` on a standby emits `txn.gid_standby_na` with verdict **`UNKNOWN`** — verify 2PC on the primary.
> - **Standby horizon coverage**: `kbdiag txn` on a standby always marks horizon coverage **`UNKNOWN`** because primary `slots` and `repl_feedback` cannot be observed locally.
> - **32-bit vs 64-bit XID**: KES V8R6 uses 32-bit wraparound XID comparison; KES V9 uses 64-bit `uint64` XIDs (`parseXID` handles both transparently).
> - **`--xid` vs `--gid`**: mutually exclusive; empty values and `--xid=0` are rejected with exit code `64`.
> - **Non-`sys_monitor` visibility**: even when `query` is `<insufficient privilege>`, `backend_xid` and `backend_xmin` remain visible, while masked rows still degrade verdict to `UNKNOWN` when no `WARN` exists.

## JSON operation ID {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag txn` | `txn` |

## Related playbooks {#scenarios}

- [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})
- [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}})
