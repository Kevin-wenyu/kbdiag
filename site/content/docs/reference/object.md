---
title: "object: database objects, tables, indexes and sequences"
linkTitle: "object"
description: "Inventory database objects by schema and inspect tables, indexes, and sequences."
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

Use the inventory to find large objects, then inspect a table, index or sequence by name.

## Common commands

```bash
kbdiag object
kbdiag object table public.kbdiag_inj_tbl
kbdiag object partition --by=size
kbdiag object index --unused
kbdiag object seq
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/table_primary.txt.golden`

```text
object table OK  primary  system@local  db=test  2026-09-27 22:42:52+08

TABLE
  Relation : public.kbdiag_inj_tbl (table, permanent) oid=117580
  Estimate : rows=15000 pages=308
  Storage  : total=3472 kB heap=2488 kB indexes=976 kB TOAST=8192 bytes
```

## Key signals and next steps

- `--exact` applies to the summary, table list and index list or detail (default `--exact-budget=20`). Budget gaps or lock timeouts can yield UNKNOWN. Named tables measure size unless you pass `--catalog-only`.
- Missing partition leaves yield `UNKNOWN`. Check other schemas before using totals.
- Invalid or unready indexes warn. Named checks also test live status. Qualify ambiguous names and verify zero scans on the primary.
- For a named table, freeze age at max warns and at stop fails. Check `kbdiag maint vacuum` for disabled autovacuum above the dead tuple threshold.
- Sequences rank by proportion used. On the primary, a noncycling sequence with less than one increment left fails. Sessions may still hold cached values. Standbys skip exhaustion checks.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
