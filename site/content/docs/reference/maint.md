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

## Next Steps

- High freeze age or persistent dead tuples: run `kbdiag txn` to identify the oldest XID/xmin holder and `kbdiag ha slots` to check replication slot `xmin`.
- Inspect one hot or bloated table: run `kbdiag object table <table>`.
