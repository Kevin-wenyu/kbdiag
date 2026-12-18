---
title: "maint: vacuum, freeze and maintenance health"
linkTitle: "maint"
description: "Inspect maintenance summary, dead-tuple autovacuum backlog, and XID/MXID freeze age."
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

Check for stalled cleanup when dead tuples accumulate or transaction IDs approach their limits.

## Common commands

```bash
kbdiag maint
kbdiag maint vacuum
kbdiag maint freeze
kbdiag maint freeze --schema app
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/freeze_warn.txt.golden`

```text
maint freeze WARN  standby  system@local  db=test  2026-09-27 21:20:09+08
WARN database test is 210000000 xids old, past autovacuum_freeze_max_age 200000000 (1936483647 xids left before new
  transaction IDs are refused): the anti-wraparound autovacuum is due or cannot finish

LIMITS
  freeze_max_age          : 200000000
  mxid_freeze_max_age     : 400000000
  vacuum_freeze_table_age : 150000000
  stop_limit              : 32-bit XID: 2146483647
```

## Key signals and next steps

- The summary defaults to `public`, standalone `freeze` to all schemas. Schema filters never narrow database ages. Only `vacuum` and `freeze` take `--limit` (default 20).
- Database XID or MXID age at its maximum warns. Applicable 32-bit stop limits trigger `FAIL`. For a table verdict use `kbdiag object table schema.table`.
- `MAX%` shows the higher age ratio. `TO MAX` gives its margin (smaller on ties). `TO STOP` shows the smallest applicable margin.
- On the primary, `global-off` and `no-counts` warn for disabled autovacuum and tracking respectively. `table-off` warns only above the dead tuple threshold.
- A queue can coexist with `OK`. Standbys do no autovacuum. If cleanup stalls, run `kbdiag txn` on the primary.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
