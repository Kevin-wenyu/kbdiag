---
title: "Read the evidence"
description: "Terminal layout, verdicts, coverage markers, scope boundaries, and JSON structure."
weight: 10
---

## Output layout

Every command begins with a single header line identifying the command/operation ID, verdict, target identity, and timestamp. Depending on the command, it is followed by optional `COVERAGE` (`skipped`/`error`), `REDACTED` (masked fields), command-specific data sections (`TITLE` + `----` underline, colon-aligned `key : value` pairs, borderless `---`-underlined tables), `FINDINGS`, and executable `NEXT` commands.

```text
<command>  <VERDICT>  (<version>, <role>, <user>@<host>, endpoint=<target>, <collected_at>)
COVERAGE
--------
  <probe_id> : skipped|error (<reason>)

REDACTED
--------
  <probe_id>.<field> : <reason>

<SECTION>
---------
  <colon-aligned key : value or borderless table>

FINDINGS
--------
  [<LEVEL>] <finding_id>  <symptom>

NEXT
----
  <next command or operator action>
```

Long context headers wrap cleanly to 80 columns. Scripts should inspect `--json` fields (`command`, `verdict`, `context`, `findings`, `data`, `redacted`) rather than parsing terminal wording; legacy operation IDs (such as `inst.summary` on `server`) remain stable in JSON output.

## Verdict, scope and missing evidence

Always verify target identity, collection time, and coverage before interpreting rows.

- **`point`** is an instantaneous snapshot; **`counter`** accumulates since stats reset; **`delta`** compares samples; **`estimate`** uses catalog statistics (`relpages`) rather than locking tables.
- A current-database check (`object`, `vacuum`, `freeze` table list, lock table names) says nothing about tables in other databases.
- `redacted` / `REDACTED` records privilege masking (`sys_monitor`, `sys_read_all_settings`, etc.); `skipped` and `error` mark uncollected probes; `not_applicable` marks role/environment inapplicability rather than failure.
- `?` never means zero, and `-` never proves a healthy value; a higher-severity `FAIL`/`WARN` never hides coverage gaps.

## Example interpretation & safety

Reference pages show captured KES V9R2 terminal outputs illustrating healthy, alert, or restricted-privilege paths depending on the command. Where a card omits routine rows with `...` or lowers threshold flags to capture a warning sample, the example heading states it explicitly.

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
