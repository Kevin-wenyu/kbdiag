---
title: "maint: vacuum, freeze and maintenance health"
linkTitle: "maint"
description: "Inspect maintenance summary, dead-tuple autovacuum backlog, and XID/MXID freeze age."
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

## Purpose {#purpose}

`kbdiag maint` (and `kbdiag maint summary`) combines autovacuum health, instance-wide + current-database freeze age, and checkpoint summary into one maintenance view. `kbdiag maint vacuum` focuses on dead-tuple accumulation and per-table autovacuum thresholds; `kbdiag maint freeze` checks XID and MultiXact ID wraparound headroom.

## Common commands {#commands}

```bash
# Maintenance summary (defaults to public schema for tables; DB-level freeze is always instance-wide)
kbdiag maint
kbdiag maint summary --schema public
kbdiag maint summary --all-schemas

# Dead-tuple & autovacuum backlog across non-system schemas or selected schemas
kbdiag maint vacuum --limit 20
kbdiag maint vacuum --schema app --limit 50
kbdiag maint vacuum --all-schemas

# XID / MXID freeze age (defaults to all schemas in current DB so pg_toast/pg_temp blockers stay visible)
kbdiag maint freeze --limit 20
kbdiag maint freeze --schema public
kbdiag maint freeze --all-schemas
```

## Subcommands and local flags {#flags}

All 4 canonical routes and all 10 route-scoped local flags (`--schema` and `--all-schemas` are mutually exclusive):

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag maint` | `--all-schemas` | `false` | Include all schemas in current-database table selection (default summary checks `public` only). |
| `kbdiag maint` | `--schema` | — | Restrict summary table selection to specified schema(s) (repeatable). |
| `kbdiag maint summary` | `--all-schemas` | `false` | Include all schemas in summary table selection. |
| `kbdiag maint summary` | `--schema` | — | Restrict summary table selection to specified schema(s) (repeatable). |
| `kbdiag maint vacuum` | `--all-schemas` | `false` | Include built-in system schemas in vacuum backlog check (default excludes system schemas). |
| `kbdiag maint vacuum` | `--limit` | `20` | Maximum tables displayed (`0` = unlimited). Never narrows rule evaluation. |
| `kbdiag maint vacuum` | `--schema` | — | Restrict vacuum backlog check to specified schema(s) (repeatable). |
| `kbdiag maint freeze` | `--all-schemas` | `false` | Include all schemas for table freeze age (already the default for `maint freeze`). |
| `kbdiag maint freeze` | `--limit` | `20` | Maximum tables displayed (`0` = unlimited). Never narrows rule evaluation. |
| `kbdiag maint freeze` | `--schema` | — | Restrict table-level freeze listing to specified schema(s); **database-level freeze age remains instance-wide**. |

## Real output and field guide {#output}

```text
maint WARN  primary  system@local  db=test  2026-09-27 22:50:00+08
WARN table public.orders has 300 dead tuples, past its autovacuum threshold 150, but autovacuum is off for it
  (autovacuum_enabled=off): nothing will clean it
WARN database archive is 210000000 xids old, past autovacuum_freeze_max_age 200000000 (1936483647 xids left before new
  transaction IDs are refused): the anti-wraparound autovacuum is due or cannot finish

VACUUM
  Scope     : db=test  schemas=public
  Settings  : autovacuum=on  workers=3  naptime=1m 0s  track_counts=on
  Running   : 0
  Selection : tables=2
  Queue     : due=1  table_disabled=1
  top_dead  : public.orders  dead=300

FREEZE
  db-level freeze is instance-wide
  freeze_max_age          : 200000000
  mxid_freeze_max_age     : 400000000
  vacuum_freeze_table_age : 150000000
  stop_limit              : 32-bit XID: 2146483647
  oldest_db               : archive  xid_age=210000000  mxid_age=0
  oldest_table            : public.events  xid_age=500  mxid_age=0

CHECKPOINT
  Last checkpoint : 2026-09-27T22:47:34+08:00 (2m 26s ago)  checkpoint_tli=3
  Since reset     : timed=1309  requested=0
  max_wal_size    : 1024 MB

NEXT
  kbdiag maint vacuum --schema 'public'
  kbdiag maint freeze --schema 'public'
  kbdiag wal checkpoint
  kbdiag -d archive maint freeze  # its oldest tables
  VACUUM (FREEZE, VERBOSE) <table>
    # connected to database archive, oldest tables first; requires table owner or superuser
  VACUUM public.orders
    # connected to database test; requires table owner or superuser; turn autovacuum back on with ALTER TABLE ... RESET
    # (autovacuum_enabled) unless it was turned off on purpose
  # More guidance in --json
```

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `freeze.database_age` | `FAIL` | On 32-bit XID kernels (KES V8R6): database `xid_age >= 2,146,483,647` (`2^31 - 1 - 1,000,000`) or `mxid_age >= 2,147,483,547` (`2^31 - 1 - 100`). Skipped on 64-bit XID kernels (V9) to prevent false `FAIL`. |
| `freeze.database_age` | `WARN` | Database `xid_age >= autovacuum_freeze_max_age` or `mxid_age >= autovacuum_multixact_freeze_max_age` (both V8R6 and V9). |
| `vacuum.disabled` | `WARN` | Primary has `autovacuum != on` or `track_counts != on`. |
| `vacuum.table_disabled` | `WARN` | Primary table has `autovacuum_enabled=off` and `n_dead_tup > threshold`, where `threshold = float32(base + scale_factor * max(0, reltuples))` (honoring per-table `reloptions`). |

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] Dead tuples vs physical bloat, DB-wide freeze scope, and standby behavior
> - **Dead tuples != physical bloat**: `maint vacuum` measures `n_dead_tup` backlog and autovacuum eligibility from stats — it does **not** scan heap pages to compute physical bloat percentage.
> - **Database-level freeze age never shrinks with `--schema`**: `freeze.databases` is always evaluated across **every database** on the instance (`sys_database`). When an older database is not your current `-d`, follow the `NEXT` command (`kbdiag -d <db> maint freeze`) to inspect its oldest tables. Non-connectable databases (`datallowconn=false`, e.g. `template0`) omit `VACUUM` fix SQL.
> - **Standbys do not run autovacuum**: `vacuum.disabled` and `vacuum.table_disabled` are evaluated on the **primary** only (on standbys, only missing `vacuum.settings` degrades to `UNKNOWN`).
> - **Default schema differences**: `maint` / `maint summary` defaults to `public`; `maint vacuum` defaults to all non-system schemas; `maint freeze` defaults to **all schemas** so `pg_toast` / `pg_temp` / `pg_catalog` freeze blockers are never hidden.

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag maint`, `kbdiag maint summary` | `maint.summary` |
| `kbdiag maint vacuum` | `vacuum` |
| `kbdiag maint freeze` | `freeze` |

## Related playbooks {#scenarios}

- [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [`txn` reference]({{< relref "/docs/reference/txn" >}}) — find long transactions, 2PC, or inactive slots holding back the vacuum horizon
- [`wal` reference]({{< relref "/docs/reference/wal" >}}) — inspect checkpoint timing and WAL pressure
