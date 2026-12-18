---
title: "object: database objects, tables, indexes and sequences"
linkTitle: "object"
description: "Inventory database objects by schema and inspect tables, partitions, indexes, and sequences."
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

## Purpose {#purpose}

`kbdiag object` inventories and diagnoses objects inside the **current database** (`-d`) across six canonical routes: `object` / `object summary`, `object table [name]`, `object partition [name]`, `object index [name]`, and `object seq [name]`. All list views default to **low-lock catalog estimates** (`relpages * block_size`) rather than scanning relations with `AccessShareLock`. Visible aliases: `obj`, `tables`, `partitions`, `part`, `indexes`, `sequence`.

## Common commands {#commands}

```bash
# Schema-level inventory summary (default excludes built-in system schemas)
kbdiag object
kbdiag object summary --schema public --exact --exact-budget 20
kbdiag object --all-schemas

# List tables by size, rows, dead tuples, or seq scans; or inspect one table
kbdiag object table --by size --limit 20 --partitioned
kbdiag object table --schema public --exact --exact-budget 20
kbdiag object table public.orders --catalog-only

# Inspect partitioned hierarchies (tree view, partition bounds, schema grouping)
kbdiag object partition --by leaves --limit 20
kbdiag object partition public.events --tree --bounds
kbdiag object partition --group-by schema --all-schemas

# Find invalid or unused indexes (combined flags = intersection), or inspect one index
kbdiag object index --invalid --all-schemas
kbdiag object index --invalid --unused --by scans --limit 20
kbdiag object index public.orders_pkey --exact --exact-budget 20

# Check sequence headroom and exhaustion
kbdiag object seq --limit 20 --all-schemas
kbdiag object seq public.orders_id_seq
```

## Subcommands and local flags {#flags}

All 6 canonical routes and all 34 route-scoped local flags (by default, built-in system schemas such as `pg_catalog`, `sys_catalog`, `information_schema`, `pg_toast`, `sys`, `sysmac`, `sysaudit`, `dbms_sql`, `utl_file`, `sys_hm`, `kdb_schedule`, and `pg_temp*` are excluded; `--schema` and `--all-schemas` are mutually exclusive):

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag object` | `--all-schemas` | `false` | Include built-in system and temporary schemas (mutually exclusive with `--schema`). |
| `kbdiag object` | `--exact` | `false` | Opt in to bounded exact relation-size calls (`AccessShareLock` risk). |
| `kbdiag object` | `--exact-budget` | `20` | Maximum physical relations measured when `--exact` is enabled (`> 0`). |
| `kbdiag object` | `--schema` | — | Include specific schema(s) (repeatable; mutually exclusive with `--all-schemas`). |
| `kbdiag object summary` | `--all-schemas` | `false` | Include system schemas in object summary. |
| `kbdiag object summary` | `--exact` | `false` | Opt in to bounded exact relation-size measurement in summary. |
| `kbdiag object summary` | `--exact-budget` | `20` | Exact measurement budget (`> 0`). |
| `kbdiag object summary` | `--schema` | — | Filter summary to specified schema(s) (repeatable). |
| `kbdiag object table` | `--all-schemas` | `false` | Include system schemas in table listing. |
| `kbdiag object table` | `--by` | `size` | Sort table list by `size`, `rows`, `dead`, or `seq_scan` (list mode only). |
| `kbdiag object table` | `--catalog-only` | `false` | **Single-table mode only** (`object table <name>`): skip `AccessShareLock` size probes and `pg_get_indexdef`. |
| `kbdiag object table` | `--exact` | `false` | Opt in to bounded exact sizes in table list (rejected with `<name>`). |
| `kbdiag object table` | `--exact-budget` | `20` | Exact size budget for table list (`> 0`; rejected with `<name>`). |
| `kbdiag object table` | `--limit` | `20` | Maximum tables displayed (`0` = unlimited; rejected with `<name>`). |
| `kbdiag object table` | `--partitioned` | `false` | Restrict table list to partitioned parent tables and leaf partitions (rejected with `<name>`). |
| `kbdiag object table` | `--schema` | — | Filter table list to specified schema(s) (repeatable). |
| `kbdiag object partition` | `--all-schemas` | `false` | Include system schemas in partition analysis. |
| `kbdiag object partition` | `--bounds` | `false` | Decode partition bound expressions via `pg_get_expr(c.relpartbound, 0::oid)` for children within the `--limit` display window (does not accept `--exact`). |
| `kbdiag object partition` | `--by` | `leaves` | Rank partition trees by `leaves` or `size`. |
| `kbdiag object partition` | `--group-by` | — | Group partition summary by `schema` (or empty for flat ranking). |
| `kbdiag object partition` | `--limit` | `20` | Maximum partition trees/children displayed (`0` = unlimited). |
| `kbdiag object partition` | `--schema` | — | Filter partition hierarchies to specified schema(s) (repeatable). |
| `kbdiag object partition` | `--tree` | `false` | Render indented multi-level partition tree structure. |
| `kbdiag object index` | `--all-schemas` | `false` | Include system schemas in index analysis. |
| `kbdiag object index` | `--by` | `size` | Sort index list by `size` or `scans`. |
| `kbdiag object index` | `--exact` | `false` | Opt in to bounded exact index-size measurement (`AccessShareLock` risk). |
| `kbdiag object index` | `--exact-budget` | `20` | Exact index-size budget (`> 0`). |
| `kbdiag object index` | `--invalid` | `false` | Filter to invalid/not-ready indexes (rejected with `<name>`). |
| `kbdiag object index` | `--limit` | `20` | Maximum indexes displayed (`0` = unlimited). |
| `kbdiag object index` | `--schema` | — | Filter index list to specified schema(s) (repeatable). |
| `kbdiag object index` | `--unused` | `false` | Filter to indexes with zero scans; combining `--invalid --unused` is an **intersection** (rejected with `<name>`). |
| `kbdiag object seq` | `--all-schemas` | `false` | Include system schemas in sequence checks. |
| `kbdiag object seq` | `--limit` | `20` | Maximum sequences displayed (`0` = unlimited). |
| `kbdiag object seq` | `--schema` | — | Filter sequences to specified schema(s) (repeatable). |

## Real output and field guide {#output}

```text
object summary OK  primary  system@local  db=test  1970-01-01 00:00:00Z

OBJECTS
  db=test, default system schemas excluded
  SCHEMA  TYPE   PARTITION  OBJECTS  ESTIMATED  EXACT
  public  table  none             4      16 MB      -
  public  index  none             6    4096 kB      -
  total: 2 schemas (1 empty), 10 objects, est=20 MB
  empty schemas: audit_empty

NEXT
  kbdiag object table
  kbdiag object index
```

- **Catalog estimate vs `--exact`**: `ESTIMATED` reads `relpages * block_size` without locking relations. `EXACT` is populated only when `--exact` is passed, charging only physical relations (not `relkind='p'` parents or `'S'` sequences) up to `--exact-budget`.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `obj.index_invalid` | `WARN` | Index has `!indisvalid || !indisready` (or `!indislive` in single-index drill). |
| `seq.exhausted` | `FAIL` | Non-cycling sequence has `left <= 0` (primary only; evaluated with exact `math/big` `int64` arithmetic). |
| `freeze.table_age` / `vacuum.disabled` / `vacuum.table_disabled` | `WARN` / `FAIL` | Evaluated in single-table drill (`object table <name>`). |
| `obj.exact.partial` / `obj.subtree.incomplete` | `WARN` finding (top-level `UNKNOWN` unless elevated) | `--exact-budget` exceeded, a size probe failed/timed out, or partitioned descendants lie outside the selected schemas; emits an explanatory `WARN` finding while keeping top-level `verdict` at `UNKNOWN` unless another confirmed finding (such as `obj.index_invalid`) elevates it to `WARN`. |
| `obj.indexes.unused_standby` | `WARN` finding (top-level `UNKNOWN`) | Running `object index --unused` on a standby (`idx_scan` is unreliable on standbys); always emits this explanatory `WARN` finding with top-level `verdict` = `UNKNOWN` (exit code `3`). |

## Boundaries and edge cases {#boundaries}

> [!WARNING] Lock risks, standby limits, and mode-specific flags
> - **`--catalog-only` is single-table only**: `kbdiag object table <name>` calls `table.size` and `pg_get_indexdef` (requiring `AccessShareLock`) by default; pass `--catalog-only` on locked tables to stay purely on catalogs. Passing `--catalog-only` without `<name>`, or passing list flags (`--exact`/`--exact-budget`/`--limit`/`--by`/`--partitioned`) with `<name>`, exits `64`.
> - **Named index `pg_get_indexdef` / `--exact` partial failures**: `kbdiag object index <name>` invokes `pg_get_indexdef(c.oid)`, which can block behind an `AccessExclusiveLock` (bounded by `lock_timeout = 500ms`). Definition failure emits an independent `obj.index_definition_unavailable` finding and `--exact` size failure emits `obj.index_exact_partial` while preserving catalog metadata; coverage gaps and any confirmed findings (such as `obj.index_invalid`) jointly determine the final `verdict`.
> - **`object index --invalid --unused` intersection**: passing both flags returns only indexes that are **both** invalid/not-ready **and** unused; passing either flag with `<name>` exits `64`.
> - **Standby `--unused` verdict**: standby `idx_scan` counters are NULL/unreliable, so running `object index --unused` on a standby **always** emits the explanatory `obj.indexes.unused_standby` `WARN` finding with top-level `verdict` = `UNKNOWN` (exit code `3`); invalid-index elevation to `WARN` applies to other partial gaps such as `--exact`, not to standby `--unused`.
> - **`object partition --bounds` window**: decodes bounds with `pg_get_expr(c.relpartbound, 0::oid)` (avoiding per-table lock) only for child nodes inside the `--limit` display window; `object partition` does not accept `--exact`.
> - **Sequence permissions & standby**: `sys_monitor` does **not** grant `SELECT` on sequences. Privilege masking is determined by `has_sequence_privilege(..., 'SELECT, USAGE')` (`Readable`), not merely by `last_value IS NULL`: a readable but never-called sequence can be `OK`; an unreadable sequence with no other anomaly yields `UNKNOWN`; an unreadable sequence alongside a confirmed exhausted sequence yields `FAIL`. Sequence exhaustion is not judged on standbys (WAL logs up to 32 values ahead).

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag object`, `kbdiag object summary` | `obj.summary` |
| `kbdiag object table` | `obj.tables` |
| `kbdiag object table <name>` | `table` |
| `kbdiag object partition` | `obj.partition` |
| `kbdiag object index` | `obj.indexes` |
| `kbdiag object seq` | `seq` |

## Related playbooks {#scenarios}

- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
- [`space` reference]({{< relref "/docs/reference/space" >}}) — locate which database consumes disk before switching `-d`
- [`maint` reference]({{< relref "/docs/reference/maint" >}}) — check dead-tuple vacuum backlog and table freeze ages
