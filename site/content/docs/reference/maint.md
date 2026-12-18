---
title: "maint: vacuum, freeze and maintenance health"
linkTitle: "maint"
description: "Inspect maintenance summary, dead-tuple autovacuum backlog, and XID/MXID freeze age."
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

Inspect database maintenance health in one command family: `maint` (default summary combining vacuum and freeze), `maint vacuum` (dead tuples, autovacuum thresholds, and active vacuum progress), and `maint freeze` (instance-wide database age and current-database table freeze age). Read-only: never executes `VACUUM` or changes `autovacuum` settings.

## Usage

```bash
kbdiag maint                                # combined maintenance summary
kbdiag maint vacuum                         # current database dead tuples & autovacuum
kbdiag maint vacuum --schema app            # narrow vacuum table check to schema app
kbdiag maint freeze                         # database-wide + table freeze age
kbdiag maint freeze --schema app            # narrow table freeze check (DB age stays instance-wide)
kbdiag maint --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `kbdiag maint` | Vacuum, freeze and checkpoint evidence plus `maint.scope`. Tables default to `public`. |
| `kbdiag maint vacuum` | Dead tuples vs autovacuum threshold, disabled autovacuum detection, and active vacuum progress |
| `kbdiag maint freeze` | All databases and, by default, all schemas in the connected database for table ages. |
| `--schema <name>` | Repeatable schema filter for table-level checks (database-level freeze remains instance-wide) |
| `--all-schemas` | Include system schemas (mutually exclusive with `--schema`, exit `64`) |
| `--limit <n>` | Only `maint vacuum` and `maint freeze`. Default 20 rows, 0 for all. |

## Verdict & Reading Output

- `freeze.database_age` checks databases. Reaching the applicable 32-bit XID or MXID stop line is **FAIL (2)**. A 64-bit XID kernel skips these stop lines. Table ages are evidence here. `object table <name>` evaluates `freeze.table_age`.
- **WARN (1)** when XID or MXID reaches its own `autovacuum_freeze_max_age` or `autovacuum_multixact_freeze_max_age`. On a primary, disabling autovacuum or track_counts warns globally. A table-level disable warns when dead tuples exceed its threshold.
- **OK (0)** can include tables waiting for normal autovacuum. Standby vacuum work is inapplicable and complete settings can yield OK.
- **UNKNOWN (3)** if required evidence is missing and no stronger finding applies.

`AUTO` shows `table-off`, `global-off`, `no-counts` or `on`. Compare manual and automatic vacuum counts. `MAX%` uses the higher age-to-limit ratio. `TO MAX` is its remaining margin (smaller margin breaks ties). `TO STOP` uses the smaller applicable stop margin. Margins stop at zero.

## Example output

Regression fixture `internal/scenario/testdata/freeze_warn.txt.golden`

```text
maint freeze WARN  standby  system@local  db=test  2026-09-27 21:20:09+08
WARN database test is 210000000 xids old, past autovacuum_freeze_max_age 200000000 (1936483647 xids left before new
  transaction IDs are refused): the anti-wraparound autovacuum is due or cannot finish

LIMITS
  freeze_max_age          : 200000000
  mxid_freeze_max_age     : 400000000
  vacuum_freeze_table_age : 150000000
  stop_limit              : 32-bit XID: 2146483647

DATABASES (2)  instance-wide
  DATABASE    XID AGE  MAX%     TO MAX  MXID AGE     TO STOP
  test      210000000  105%          0         0  1936483647
  esrep          5364    0%  199994636         0  2146478283

TABLES (1)  oldest first
  Current database, schemas=all (use --schema to narrow)
  RELATION       KIND     XID AGE  MXID AGE  HEAP (EST.)
  public.orders  table  210000000         0        62 MB

NEXT
  kbdiag txn  # if freezing cannot advance: inspect observed horizon candidates on the primary
  kbdiag ha slots  # a replication slot's xmin holds it back too
  kbdiag -d test maint freeze  # its oldest tables
  VACUUM (FREEZE, VERBOSE) <table>
    # on the primary, connected to database test, oldest tables first; requires table owner or superuser
```

Regression fixture excerpt `internal/scenario/testdata/vacuum_primary.txt.golden`

```text
maint vacuum WARN  primary  system@local  db=test  2026-09-27 21:20:09+08
WARN table public.kbdiag_inj_dead has 5000 dead tuples, past its autovacuum threshold 2050, but autovacuum is off for it
  (autovacuum_enabled=off): nothing will clean it
  Scope     : schemas=non-system (current database; pass --schema or --all-schemas)
  Settings  : autovacuum=on  track_counts=on  workers=3  naptime=1m 0s
  Threshold : 50 + 0.2 x reltuples
  No running vacuum operations observed

TABLES (99)  most dead tuples first
  Live is estimated. Zero does not prove an empty table. Analysis includes autoanalyze. never = no record.
  Table-level autovacuum disabled: 1 (entire selection)
  TABLE                             DEAD  LIVE  DEAD%  THRESHOLD  DUE  AUTO       LAST AUTO  LAST VAC  ANALYZE
  public.kbdiag_inj_dead            5000  5000  50.0%       2050  yes  table-off      never     never    never
```

## Next Steps

- High freeze age or persistent dead tuples: run `kbdiag txn` to identify the oldest XID/xmin holder and `kbdiag ha slots` to check replication slot `xmin`.
- Inspect one hot or bloated table: run `kbdiag object table <table>`.
