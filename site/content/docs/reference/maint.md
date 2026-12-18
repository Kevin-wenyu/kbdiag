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
| `kbdiag maint` | Combined maintenance summary (`vacuum.*` + `freeze.*` probes) |
| `kbdiag maint vacuum` | Dead tuples vs autovacuum threshold, disabled autovacuum detection, and active vacuum progress |
| `kbdiag maint freeze` | Instance-wide database XID/MXID age and current-database table age against `autovacuum_freeze_max_age` |
| `--schema <name>` | Repeatable schema filter for table-level checks (database-level freeze remains instance-wide) |
| `--all-schemas` | Include system schemas (mutually exclusive with `--schema`, exit `64`) |
| `--limit <n>` | Only `maint vacuum` and `maint freeze`. Default 20 rows, 0 for all. |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: Table or database XID/MXID age approaching wraparound stop limit (32-bit XID on KES V8; 64-bit XID on KES V9R2 skips PG12 32-bit stop-line false alarms).
- **`WARN` (`exit=1`)**: `vacuum.disabled` (instance autovacuum/track_counts off), `vacuum.table_disabled` (table past dead-tuple threshold with `autovacuum_enabled=off`), or `freeze.table_age` / `freeze.db_age` past `autovacuum_freeze_max_age`.
- **`OK` (`exit=0`)**: Autovacuum active and all checked tables/databases within freeze and dead-tuple thresholds.
- **`UNKNOWN` (`exit=3`)**: Missing settings/stats probes or standby `vacuum.tables` (`not_applicable` on standby; run `maint vacuum` on primary).

## Next Steps

- High freeze age or persistent dead tuples: run `kbdiag txn` to identify the oldest XID/xmin holder and `kbdiag ha slots` to check replication slot `xmin`.
- Inspect one hot or bloated table: run `kbdiag object table <table>`.
