---
title: "sql: cumulative workload and queryid profile"
linkTitle: "sql"
description: "Rank cumulative SQL workload and inspect a signed queryid profile."
weight: 70
aliases: ["/docs/reference/top/"]
---

## Purpose {#purpose}

`kbdiag sql` (defaulting to `kbdiag sql top`) ranks cumulative SQL execution statistics from `sys_stat_statements` across the instance, while `sql show` drills into one signed 64-bit `queryid` profile and matches it to live sessions when supported. It is a **cumulative counter** tool, not a slow-query log.

## Common commands {#commands}

```bash
# Default ranking (equivalent to sql top --by time --limit 20)
kbdiag sql --by time --limit 20 --sql-db test --sql-user system

# Rank by mean latency, call count, shared blocks read (`shared_blks_read`), or temp spill
kbdiag sql top --by mean --limit 10
kbdiag sql top --by calls --sql-db test --sql-user system
kbdiag sql top --by io
kbdiag sql top --by temp

# Inspect a positive, zero, or negative signed 64-bit queryid
kbdiag sql show --id=1480111386685905898 --sql-db test --sql-user system
kbdiag sql show --id=0
kbdiag sql show --id=-7940872052162490440
kbdiag sql show -- -7940872052162490440
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag sql` | `--by` | `time` | Sort metric: `time` (total), `mean`, `calls`, `io` (shared blocks read, `shared_blks_read`), or `temp` (temp spill blocks). |
| `kbdiag sql` | `--limit` | `20` | Maximum statements displayed (`0` = unlimited). |
| `kbdiag sql` | `--sql-db` | — | Filter cumulative statement statistics by database name. |
| `kbdiag sql` | `--sql-user` | — | Filter cumulative statement statistics by database user. |
| `kbdiag sql top` | `--by` | `time` | Sort metric: `time`, `mean`, `calls`, `io`, or `temp`. |
| `kbdiag sql top` | `--limit` | `20` | Maximum statements displayed (`0` = unlimited). |
| `kbdiag sql top` | `--sql-db` | — | Filter statement statistics by database name. |
| `kbdiag sql top` | `--sql-user` | — | Filter statement statistics by database user. |
| `kbdiag sql show` | `--id` | — | Signed decimal `int64` `queryid` (`0` allowed; negative values use `--id=-42` or positional `-- -42`; mutually exclusive with positional argument). |
| `kbdiag sql show` | `--sql-db` | — | Filter matching `queryid` entries by database name. |
| `kbdiag sql show` | `--sql-user` | — | Filter matching `queryid` entries by database user. |

## Real output and field guide {#output}

```text
sql top OK  primary  system@local  2026-09-27 21:20:09+08

STATEMENTS
  7 profiles by total execution time; cumulative since last reset (time unknown); read/temp in blocks
  scope: instance-wide across all databases (header shows connection db)
  track=none: retained profiles may predate disabled collection or reflect other settings.
  QUERYID                 TOTAL  SHARE  CALLS     MEAN      MAX    HIT%    BLKS/C  READ  TEMP  USER@DB
  1480111386685905898    1.75 s  59.4%      1   1.75 s   1.75 s  100.0%  2.03e+05     2   342  system@test
    rows=200000
    sql: insert into public.kbdiag_inj_top select g, md5(g::text) from generate_series($1,$2) g
  2032348613423320804    503 ms  17.0%      1   503 ms   503 ms  100.0%        33     0     0  system@test
    rows=1
    sql: select pg_sleep($1)
  -7940872052162490440  6.56 ms   0.2%      1  6.56 ms  6.56 ms  100.0%       344     0     0  system@test
    rows=0
    sql: drop table public.kbdiag_inj_top

NEXT
  kbdiag sql show --id=1480111386685905898 --sql-db='test' --sql-user='system'
```

- **Per-`(dbid, userid, queryid)` entries**: the same `queryid` executed by different users or in different databases appears as separate entries; pass `--sql-db` and `--sql-user` to isolate a single entry in `sql show`.
- **Negative `queryid`**: KingbaseES / PostgreSQL `queryid` is a signed 64-bit hash and is frequently negative; `0` is also valid. Pass negative IDs with `--id=-42` or positional `-- -42`.

## Verdict rules and thresholds {#rules}

- `sql` / `sql top` / `sql show` are **display-only** (`rule.Display`) and emit no fixed latency or call-count thresholds.
- Verdict degrades to **`UNKNOWN`** when:
  - `sys_stat_statements` is not preloaded in `shared_preload_libraries` or not installed in the connected database;
  - `sys_stat_statements.track = none` with zero visible rows;
  - non-`sys_monitor` privileges mask statements (`<insufficient privilege>` or NULL `queryid`); or
  - `sql show` cannot correlate live sessions on KES V8R6 (see below).

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] KES V8R6 active-session limitation and `sys_stat_statements` scope
> - **KES V8R6 `sql show` active-session correlation**: matching a `queryid` to live sessions (`sql.show.active`) requires `sys_stat_activity.queryid`, which exists on **V9** but is absent on **V8R6**. On V8R6, `sql.show.active` is `skipped` (`capability absent`), so `sql show` returns **`UNKNOWN`** even when cumulative `sql.show` statistics succeed.
> - **Required `queryid` on `sql show`**: passing neither `--id` nor a positional ID, or passing both `--id` and a positional ID together, fails with exit code `64`.
> - **Masked-row honesty**: `sql show` runs separate masked-count checks so low-privilege users never mistake 0 visible rows for "query does not exist".
> - **Cumulative window**: statistics span from the last `sys_stat_statements_reset()`; pair with `kbdiag status sample` when diagnosing sudden spikes.

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag sql`, `kbdiag sql top` | `top` |
| `kbdiag sql show <signed-int64>` | `sql.show` |

## Related playbooks {#scenarios}

- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
