---
title: "Read results"
description: "Interpret missing values and map commands to JSON IDs."
weight: 10
---

Confirm the target and timestamp, then read the verdict and check for missing evidence.

```bash
kbdiag check --json
```

Read `verdict` in priority order `FAIL > WARN > UNKNOWN > OK`. A confirmed alert can coexist with skipped probes or errors. Follow `findings` and check `data` by probe ID.

## Values and gaps

| Value | Meaning |
|---|---|
| `0` | A measured zero in the current statistics window. Check resets and tracking. |
| `0 rows` | Check status and scope before concluding that nothing matched. |
| `never` | No timestamp recorded in these statistics. Earlier runs may predate a reset. |
| `?` | Unknown or unavailable. Check coverage and permissions. |
| `? (masked)` | Privileges hide the value. |
| `-` | No value, no observed relationship or not applicable, depending on the column. |
| `no_wait` | No wait was observed at this instant. CPU usage is unknown. |
| `<=Ns (est.)` | Upper bound from state_change when waitstart is unavailable. |
| `clock skew` | Negative age. Check clocks and sample timing. |
| `truncated` | Rows omitted from the result. A display limit does not narrow rule evaluation. |
| `not_applicable` | The role or environment makes this probe inapplicable. A domain may still lack required evidence. |
| `redacted[]` | Fields hidden by permissions or tracking restrictions. HTML SQL filtering is separate. |

`status` uses `used_bytes / (used_bytes + avail_bytes)` for disk usage. `space` compares free bytes with one WAL segment.

## CLI to JSON

Match the CLI path to `command`. The presence of a PID or table name can change the ID.

| CLI | JSON `command` |
|---|---|
| `status` | `status` |
| `status sample` | `profile` |
| `check` | `check` |
| `session` | `sessions` |
| `session <pid>` | `session` |
| `session waits` | `waits` |
| `session progress` | `progress` |
| `lock` | `locks` |
| `txn` | `txn` |
| `sql`, `sql top` | `top` |
| `sql show` | `sql.show` |
| `space` | `space` |
| `space db` | `space.db` |
| `space tablespace` | `space.tablespace` |
| `object`, `object summary` | `obj.summary` |
| `object table` | `obj.tables` |
| `object table <name>` | `table` |
| `object partition` | `obj.partition` |
| `object index` | `obj.indexes` |
| `object seq` | `seq` |
| `maint`, `maint summary` | `maint.summary` |
| `maint vacuum` | `vacuum` |
| `maint freeze` | `freeze` |
| `wal` | `wal` |
| `wal archive` | `archive` |
| `wal checkpoint` | `checkpoint` |
| `wal retention` | `wal.retention` |
| `ha`, `ha summary` | `ha.summary` |
| `ha repl` | `repl` |
| `ha slots` | `slots` |
| `ha cluster` | `cluster` |
| `server` | `inst.summary` |
| `server params` | `params` |
| `server license` | `license` |

[Quick start]({{< relref "/docs/get-started" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [Security](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)
