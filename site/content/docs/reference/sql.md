---
title: "sql: cumulative workload and queryid profile"
linkTitle: "sql"
description: "Rank cumulative SQL workload and inspect a signed queryid profile."
weight: 70
aliases: ["/docs/reference/top/"]
---

Find top cumulative statements from `sys_stat_statements` (`sql` / `sql top`), then inspect one signed 64-bit `queryid` profile and its matching active sessions (`sql show`). Read-only: never runs online `EXPLAIN`.

## Usage

```bash
kbdiag sql                                 # default: top by total time
kbdiag sql top --by=calls --limit=20       # time | mean | calls | io | temp
kbdiag sql top --sql-db=app --sql-user=app # filter stats + pass to NEXT
kbdiag sql show --id=-8006383000735440858  # signed int64 profile + active
kbdiag sql show -- -8006383000735440858    # negative positional ID after --
```

## Subcommands & Options

| Option | Effect |
|---|---|
| `sql` / `sql top` | Rank cumulative statements (`--by=time\|mean\|calls\|io\|temp`, `--limit N` with default `20`; `--limit=0` removes display cap while judgment still covers all rows) |
| `sql show --id=<int64>` | Show one statement's cumulative metrics plus live sessions sharing `queryid` |
| `--sql-db`, `--sql-user` | Filter statement rows without changing the connection's `-d` / `-U` |
| `--json` | Emit structured JSON (`sql.top`, `sql.show`, `sql.show.active`) |

## Verdict & Reading Output

- **`OK` (`exit=0`)**: Collected requested cumulative metrics and active match status cleanly; equal `queryid` entries across different `(dbid, userid)` pairs stay separate, never summed. When `--sql-db` and `--sql-user` are both omitted on `sql top`, `STATEMENTS` prints an explicit `scope: instance-wide across all databases` line while keeping the header's `db=` as the connection database.
- **`UNKNOWN` (`exit=3`)**: `sys_stat_statements` missing/`track=none` with no rows, hidden `queryid` for non-monitoring accounts, or missing `sys_stat_activity.queryid` capability (e.g. KES V8R6, where `sql show` explicitly marks active matching unavailable).
- **Cumulative window caveat**: Counters accumulate since the last statistics reset (or retain older rows when `sys_stat_statements.track=none`).
- `--by io` ranks blocks read and `--by temp` ranks temporary blocks written. These are block counts, not elapsed times.

## Example output

Regression fixture `internal/scenario/testdata/sql_show.txt.golden`

```text
sql show OK  primary  system@local  2026-09-27 21:20:09+08

PROFILE
  queryid=-42; cumulative since statistics reset (reset time unknown)
  scope: instance-wide across all databases (header shows connection db)
  identity   : dbid=1 userid=8 queryid=-42
  scope      : database=app user=system
  execution  : calls=9 total=3.00 s mean=0.00 ms max=0.00 ms rows=0
  blocks     : shared hit=0 read=0 temp written=0
  efficiency : hit_ratio=- rows/call=0 blks/call=0
  sql        : select * from orders where id = $1

ACTIVE
  PID  DBID  USERID  QUERYID  AGE  WAIT
  101  1     8       -42       3s  no_wait

NEXT
  kbdiag session 101
```

## Related Commands

- [`kbdiag status sample`]({{< relref "/docs/reference/status" >}}) — sample real-time WAL, database deltas, and wait events over a short window
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect live PID details (`sql` activity, waits, locks)
- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — check whether top execution time comes from lock contention
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — inspect temp file / disk headroom when `temp` or `io` leads
