---
title: "object: database objects, tables, indexes and sequences"
linkTitle: "object"
description: "Inventory database objects by schema and inspect tables, indexes, and sequences."
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

Survey the current database with `object` (`summary`), then inspect `object table [name]`, `object index [name]`, or `object seq [name]`. By default internal schemas (including `sys_hm` and `kdb_schedule`) are excluded while empty non-excluded schemas appear in summary totals; repeat `--schema` to target specific schemas, or `--all-schemas` to include system schemas. Read-only: never executes `VACUUM` or `DROP INDEX`.

## Usage

```bash
kbdiag object                                     # schema & type est. summary + totals
kbdiag object summary --schema app --exact        # bounded exact sizing
kbdiag object table --schema app --by=dead        # size | rows | dead | seq_scan
kbdiag object table app.orders                    # 6-clue single-table inspect
kbdiag object table app.orders --catalog-only     # catalog-only table inspection
kbdiag object partition --by=size                 # catalog-based partition root summary
kbdiag object partition app.trade --tree --bounds --group-by schema # 2-level tree, bounds & leaf schema breakdown
kbdiag object index app.idx_orders_created        # thin single-index profile (scan, def, parent table)
kbdiag object index --schema app --unused         # zero-scan index review list
kbdiag object seq --schema app                    # highest proportion used first
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `object` / `object summary` | Inventory object counts and estimated size by schema/kind, plus total and empty schema counts |
| `object table [name]` | Rank tables (`--by=size\|rows\|dead\|seq_scan`, `--limit N` default `20` / `0` unlimited, `--partitioned`) or inspect one table in 6 clues (`--catalog-only` skips `AccessShareLock` size/`pg_get_indexdef` probes and uses `relpages` estimates; list-only flags rejected with exit `64` when `[name]` is given) |
| `object partition [name]` | Catalog-based partition topology (`partitions`/`part` aliases): separates `root`/`branch`/`leaf` tiers, never double-counts parent/branch `relpages`, degrades to `UNKNOWN` when cross-schema leaves lie outside `--schema`; supports `--by=leaves\|size`, `--limit`, `--tree`, `--bounds` (`pg_get_expr(..., 0::oid)`), and `--group-by=schema` |
| `object index [name]` | Rank indexes (`--by=size\|scans`, `--limit N` default `20` / `0` unlimited, `--unused`, `--invalid`) or inspect one uniquely resolved index (`obj.index.detail`; `--unused`/`--invalid` cannot be combined with a target name, exit `64`) |
| `object seq [name]` | Check integer/range exhaustion risk across sequences (`--limit N` default `20` / `0` unlimited) |
| `--schema` / `--all-schemas` | Repeat `--schema` or choose all schemas. The two modes are mutually exclusive. |
| `--exact` / `--exact-budget=20` | Available on `object`, `object summary`, the table list and index list/detail. The budget must be positive. Named tables use size lookups by default or `--catalog-only`. Partition and sequence commands do not accept exact sizing flags. |

## Verdict & Reading Output

- **FAIL (2)** applies on the primary when a non-cycling sequence has no full step left (`seq.exhausted`). Existing sessions may still have cached values when `cache_size > 1`. Standbys do not judge exhaustion.
- **WARN (1)** covers invalid or unready indexes in lists. Named detail also checks whether the index is live. On a single table, `freeze.table_age` warns at max age and fails at the stop limit. On a primary with global collection and autovacuum enabled, `vacuum.table_disabled` warns when a disabled table exceeds its dead-tuple threshold.
- **`UNKNOWN` (`exit=3`)**: `--exact` exceeded budget or failed on lock, missing or ambiguous multi-schema index target (`obj.index_not_found`, `obj.index_ambiguous`, even with `--all-schemas`), `--unused` run on a standby (node-local scan counters), restricted sequences, or incomplete probes.

## Example (KES V9R2 Primary, excerpt)

```text
object table  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-06T12:20:44Z)

SCOPE
-----
  db=kbdiag_lab_shop, default system schemas excluded

TABLES
------
  rows : 9  (by=size)
  table                  partition  self est.  subtree est.  exact    rows    live   dead  seq scans
  ---------------------  ---------  ---------  ------------  -----  ------  ------  -----  ---------
  public.orders          none           31 MB         31 MB      -  150000  150000      0          9
  public.order_items     none           19 MB         19 MB      -  300000  300000      0       1705
  public.account_ledger  none         8360 kB       8360 kB      -   50000   50000  11194         10
  ... 6 more not shown (--limit 0 shows all)

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' object table '"public"."orders"'  # drill one table
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' object index  # inspect indexes
```

## Related Commands

- [`kbdiag maint vacuum`]({{< relref "/docs/reference/maint" >}}) — current-database dead tuples and autovacuum blockers
- [`kbdiag maint freeze`]({{< relref "/docs/reference/maint" >}}) — oldest XID/MXID relation ages and wraparound headroom
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — total database, WAL, and filesystem capacity
