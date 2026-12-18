---
title: "Read the evidence"
description: "Terminal layout, verdicts, coverage markers, scope boundaries, and JSON structure."
weight: 10
---

## Output layout

Read the command, verdict, target and collection time first. Check alerts and evidence coverage next. Here a disk permission gap and a lock query timeout leave 8/10 domains covered. Zero failures and warnings still yield UNKNOWN. Terminal wrapping depends on width. Use `--json` for automation.

Regression fixture `internal/scenario/testdata/check_partial_unknown.txt.golden`

```text
check UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  disk: insufficient_privilege
UNKNOWN  locks: 57014: statement timeout
  Access: ask the DBA to verify sys_monitor membership and probe permissions.

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 8/10 covered, 2 missing

DOMAIN MATRIX
  DOMAIN       STATUS   VERDICT  DRILLDOWN
  connections  ok       OK       kbdiag session
  license      ok       OK       kbdiag server license
  disk         skipped  UNKNOWN  kbdiag space
    incomplete evidence; missing: space.disk=skipped
  replication  ok       OK       kbdiag ha repl
  slots        ok       OK       kbdiag ha slots
  archive      ok       OK       kbdiag wal archive
    archive.ready=0
  freeze       ok       OK       kbdiag maint freeze
  locks        error    UNKNOWN  kbdiag lock
    incomplete evidence; missing: lock.list=error
  txn          ok       OK       kbdiag txn
  indexes      ok       OK       kbdiag object index --invalid --all-schemas

NEXT
  kbdiag lock
```

## Verdict, scope and missing evidence

Always verify target identity, collection time, and coverage before interpreting rows.

- **`point`** is an instantaneous snapshot; **`counter`** accumulates since stats reset; **`delta`** compares samples; **`estimate`** uses catalog statistics (`relpages`) rather than locking tables.
- A current-database check (`object`, `maint vacuum`, `maint freeze` table list, lock table names) says nothing about tables in other databases.
- `redacted[]` records privilege masking (`sys_monitor`, `sys_read_all_settings`, etc.); `skipped` and `error` mark uncollected probes; `not_applicable` marks role/environment inapplicability rather than failure.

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

`status` computes disk usage as `used_bytes / (used_bytes + avail_bytes)`. At 90% it warns and at 95% it fails. `space` compares free bytes with one WAL segment instead. Verdict priority is FAIL > WARN > UNKNOWN > OK.

## Example interpretation & safety

Each example identifies its source. Fixture timestamps, values and compatibility modes illustrate rendering only. Review SQL, literals and environment details before sharing.

## JSON and follow-up actions

Run `kbdiag check --json` or `kbdiag session <pid> --json` for structured JSON containing top-level `command`, `verdict`, `context`, `findings`, `data` (map keyed by `probe_id`), and `redacted`. Follow-up suggestions include read-only verification commands (`kbdiag ...`) and, where human intervention is needed, proposed SQL or DBA actions shown strictly for review—never executed by `kbdiag`.

### Public commands and operation IDs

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
| `sql` | `top` |
| `sql top` | `top` |
| `sql show` | `sql.show` |
| `space` | `space` |
| `space db` | `space.db` |
| `space tablespace` | `space.tablespace` |
| `object` | `obj.summary` |
| `object summary` | `obj.summary` |
| `object table` | `obj.tables` |
| `object table <name>` | `table` |
| `object partition` | `obj.partition` |
| `object index` | `obj.indexes` |
| `object seq` | `seq` |
| `maint` | `maint.summary` |
| `maint summary` | `maint.summary` |
| `maint vacuum` | `vacuum` |
| `maint freeze` | `freeze` |
| `wal` | `wal` |
| `wal archive` | `archive` |
| `wal checkpoint` | `checkpoint` |
| `wal retention` | `wal.retention` |
| `ha` | `ha.summary` |
| `ha summary` | `ha.summary` |
| `ha repl` | `repl` |
| `ha slots` | `slots` |
| `ha cluster` | `cluster` |
| `server` | `inst.summary` |
| `server params` | `params` |
| `server license` | `license` |

[Return to quick start]({{< relref "/docs/get-started" >}})
