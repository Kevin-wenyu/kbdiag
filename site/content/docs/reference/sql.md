---
title: "sql: cumulative workload and queryid profile"
linkTitle: "sql"
description: "Rank cumulative SQL workload and inspect a signed queryid profile."
weight: 70
aliases: ["/docs/reference/top/"]
---

Rank cumulative statement costs and match a signed queryid to live sessions.

## Common commands

```bash
kbdiag sql
kbdiag sql top --by=calls --limit=20
kbdiag sql top --sql-db=app --sql-user=app
kbdiag sql show --id=-42
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/sql_show.txt.golden` · `sql show --id=-42`

```text
PROFILE
  queryid=-42; cumulative since statistics reset (reset time unknown)
  scope: instance-wide across all databases (header shows connection db)
  identity   : dbid=1 userid=8 queryid=-42
  scope      : database=app user=system
  execution  : calls=9 total=3.00 s mean=0.00 ms max=0.00 ms rows=0
  blocks     : shared hit=0 read=0 temp written=0
```

## Key signals and next steps

- Without filters, `sql top` covers all databases. The header shows the connection database. Identical query IDs stay separate by database and user.
- Counters accumulate since reset. With `track=none`, old rows can remain. Use `kbdiag status sample` for current activity.
- `--by io` ranks blocks read and `--by temp` ranks temporary blocks written. Check disk headroom with `kbdiag space`.
- For UNKNOWN, check `sys_stat_statements`, tracking and queryid visibility. V8R6 lacks `sys_stat_activity.queryid`, so active matches are unavailable. Inspect live sessions with `kbdiag session`.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
