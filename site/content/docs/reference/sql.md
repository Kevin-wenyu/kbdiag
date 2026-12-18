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

## Example (KES V9R2 Primary)

```text
sql show  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-06T12:21:09Z)

PROFILE
-------
  queryid=827240334874048532; cumulative since statistics reset (reset time unknown)
  identity  : dbid=33215 userid=33211 queryid=827240334874048532
  scope     : database=kbdiag_lab_shop user=kbdiag_lab_order
  execution : calls=46491 total=1h 30m mean=117 ms max=29m 59s rows=46491
  blocks    : shared hit=5025937 read=6 temp written=0
  sql       : UPDATE audit_log SET body = $2 || extract($3 from clock_timestamp())::text WHERE id = $1
  track=none: retained profiles may predate disabled collection

ACTIVE
------
  current active sessions; separate from cumulative counters
  no matching active sessions visible in this snapshot
```

## Related Commands

- [`kbdiag status sample`]({{< relref "/docs/reference/status" >}}) — sample real-time WAL, database deltas, and wait events over a short window
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect live PID details (`sql` activity, waits, locks)
- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — check whether top execution time comes from lock contention
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — inspect temp file / disk headroom when `temp` or `io` leads
