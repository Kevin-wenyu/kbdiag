---
title: "Read results"
description: "Verdict precedence, exit codes, JSON schema, HTML privacy guarantees, --debug whitelist, NEXT actions, and all 34 JSON operation IDs."
weight: 10
---

Every `kbdiag` command emits a consistent evidence model in text, JSON (`--json`), and — for `check` — offline HTML (`--html`). Confirm the target identity and timestamp first, then read `verdict`, `findings`, and coverage gaps.

## Verdict precedence and exit codes {#verdict-exit}

Verdicts generally follow **`FAIL > WARN > UNKNOWN > OK`** for confirmed operational findings, and **automation scripts must always read top-level `verdict` and the process exit code** rather than inferring overall status from the highest `findings[].level`.

- Confirmed `FAIL` or `WARN` operational findings are **never** hidden by partial coverage gaps in the same report.
- Certain coverage-degradation scenarios intentionally attach an explanatory `WARN` finding while setting top-level `verdict` to `UNKNOWN` (for example, partial `--exact` measurement on `object` stays `UNKNOWN` unless another confirmed finding like `obj.index_invalid` elevates it, while `object index --unused` on a standby always sets top-level `verdict` to `UNKNOWN`).
- Any `skipped` or `error` probe, permission redaction, or budget truncation triggers `UNKNOWN` whenever no confirmed `FAIL`/`WARN` supersedes it.
- `not_applicable` means a probe does not apply to the node's role or transport (for example, `sys_stat_wal_receiver` on a primary) and does **not** by itself cause `UNKNOWN` — unless a domain still lacks required evidence (such as `disk` over remote TCP in `check`).

| Exit code | State | Trigger conditions |
|---|---|---|
| `0` | `OK` | Verdict is `OK`, or `--help` / `--version` ran successfully. |
| `1` | `WARN` | Top-level `verdict` is `WARN` (confirmed `WARN` without `FAIL`; note that some coverage-warning findings still yield top-level `UNKNOWN` -> exit `3`). |
| `2` | `FAIL` | Verdict is `FAIL` (at least one `FAIL` finding). |
| `3` | `UNKNOWN` | Verdict is `UNKNOWN`, `conn.Identify` failed, stdout write failed, `--html` file write failed, or password prompt was canceled / timed out. |
| `64` | Usage error | Unknown command or flag, out-of-range argument, invalid env port, invalid config, or `-W` without an interactive TTY. |
| `69` | Unavailable | Database connection or authentication failed (`conn.Open`), including `SCRAM-SM3`. |

## JSON contract (`--json`) {#json-contract}

```bash
kbdiag check --json
```

`kbdiag` writes 2-space-indented UTF-8 JSON with HTML escaping disabled (`SetEscapeHTML(false)`). Every JSON report contains **exactly six top-level keys**:

{{< fields label="Top-level Report fields" >}}
{{< field name="command" type="string" required=true >}}
Stable machine-readable operation ID (see the 34-row CLI-to-JSON table below).
{{< /field >}}
{{< field name="verdict" type="string" required=true >}}
One of `"OK"`, `"WARN"`, `"FAIL"`, or `"UNKNOWN"`.
{{< /field >}}
{{< field name="context" type="object" required=true >}}
Target metadata: `version`, `database_mode` (optional), `role` (`"primary"` | `"standby"`), `location` (`"local"` | `"remote"`), `user`, `database` (optional), `endpoint` (optional), and `collected_at` (RFC3339, second precision).
{{< /field >}}
{{< field name="data" type="map<string, Probe>" required=true >}}
Raw evidence keyed by `probe_id`. Each `Probe` contains `status` (`"ok"` | `"skipped"` | `"error"` | `"not_applicable"`), `reason` (`string | null`), `columns` (`string[]`, non-null), `rows` (`any[][]`, always `[]` when `status != "ok"`), `truncated` (`int`, rows omitted by `--limit`), and optional `meta` (`object`).
{{< /field >}}
{{< field name="findings" type="Finding[]" required=true >}}
Non-null array of evaluated rules. Each `Finding` has `id`, `level` (`"OK"` | `"WARN"` | `"FAIL"`), `symptom`, `evidence` (`{probe_id, fields}[]`), `cause` (`string | null`), and `next` (`{kind, command?, sql?, note}[]`).
{{< /field >}}
{{< field name="redacted" type="Redacted[]" required=true >}}
Non-null array recording permission-masked or tracking-disabled evidence (`probe_id`, `field`, `reason`, `rows_affected`). Distinct from HTML SQL redaction.
{{< /field >}}
{{< /fields >}}

## `NEXT` actions: manual fixes vs read-only verification {#next-actions}

> [!IMPORTANT] `kbdiag` never auto-executes `NEXT` actions
> Each `next` entry carries an explicit `kind`:
> - **`"verify"`**: read-only follow-up `kbdiag` command or read-only `SELECT` verification SQL.
> - **`"fix"`**: manual remediation SQL (such as `VACUUM`, `ALTER SYSTEM SET`, `ALTER SEQUENCE`, `SELECT sys_wal_replay_resume()`, or `SELECT sys_reload_license(...)`).
>
> In text output, `kbdiag` appends the current connection flags (`-h`/`-p`/`-U`/`-d`/`--sslmode`) to local-node `kbdiag` commands (omitted when the note directs you to another node). Review every `fix` statement and confirm the target node before running it manually.

## HTML offline report & privacy boundaries (`check --html`) {#html-report}

- **Zero-JS & strict CSP**: static single-file HTML with `default-src 'none'; style-src 'unsafe-inline'; img-src 'none'; script-src 'none'`.
- **Atomic `0600` write**: passing an empty `--html=""` on the CLI skips writing HTML; the underlying HTML writer rejects empty paths, existing symlinks, and directories (`lstat` before create and before rename), writes a temporary file in the target directory, applies `0600`, and atomically renames into place.
- **SQL redaction by default**: SQL columns (`query`, `sql`, `query_text`, `sql_text`, `query_string`, `sql_statement`, `statement`, `statement_text`) in probes and finding evidence are replaced with `<redacted>`.
- **`--html-raw-sql`**: includes SQL text in the HTML file while **still** redacting credentials, URI passwords, sensitive query params, `--password`/`secret`/`token`/`api_key` values, and private GUC values.
- **Standalone `--html-raw-sql` without `--html <file>`**: produces no HTML file (ignored).
- **`--json --html <file>` combined**: emits JSON to stdout and writes the HTML file from the same collected snapshot.
- **HTML write failure**: stdout report is printed first, then `kbdiag` writes the error to stderr and exits with code **`3`** (`UNKNOWN`).

## `--debug` metadata whitelist {#debug-output}

Passing `--debug` logs strictly whitelisted operational metadata to **stderr** — never passwords, DSNs, bind parameters, or query result rows:

- **Instance identify line**: `probe=identify`, `version`, `full_version`, `server_version_num`, `database_mode`, `xid_bytes`, `role`, and `endpoint`.
- **Per-probe lines**: `probe_id`, SQL `variant`, 12-hex SHA-256 `hash` of the normalized SQL template, `status`, `rows`, `elapsed` ms, remaining budget `rem` ms, `sqlstate` (or `reason=deadline_exceeded` / `reason=canceled`), and the SQL template itself.

## Special values and gap markers {#values-and-gaps}

| Value | Meaning |
|---|---|
| `0` | A measured zero in the current statistics window. Check resets and tracking. |
| `0 rows` | Check status and scope before concluding that nothing matched. |
| `never` | No timestamp recorded in these statistics. Earlier runs may predate a reset. |
| `?` | Unknown or unavailable. Check coverage and permissions. |
| `? (masked)` | Privileges hide the value. |
| `-` | No value, no observed relationship or not applicable, depending on the column. |
| `no_wait` | No wait was observed at this instant. CPU usage is unknown. |
| `<=Ns (est.)` | Upper bound from `state_change` when `sys_locks.waitstart` is unavailable (KES V8R6). |
| `clock skew` | Negative age. Check host clocks and sample timing. |
| `truncated` | Rows omitted from display by `--limit`. Display limits never narrow rule evaluation. |
| `not_applicable` | The role or environment makes this probe inapplicable. A domain may still lack required evidence. |
| `redacted[]` | Fields hidden by permissions or tracking restrictions. Separate from HTML SQL redaction. |

`status` computes disk usage as `used_bytes / (used_bytes + avail_bytes)`. `space` compares free bytes against one WAL segment (`wal_segment_bytes`).

## CLI to JSON operation IDs (34 visible IDs) {#cli-to-json}

Match the CLI path to JSON `command`. Passing a positional PID or table name can change the operation ID.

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

## Next steps {#next}

{{< cards >}}
{{< card title="Connection & authentication" link="/docs/connection/" icon="fa-solid fa-plug" >}}
Verify socket vs TCP rules, env var precedence, `.pgpass`, and read-only guardrails.
{{< /card >}}
{{< card title="Command reference" link="/docs/reference/" icon="fa-solid fa-terminal" >}}
Inspect rules, thresholds, and edge cases for all 12 canonical commands.
{{< /card >}}
{{< card title="CLI reference" link="/docs/cli-reference/" icon="fa-solid fa-list" >}}
Look up every global flag, subcommand, and local flag default.
{{< /card >}}
{{< /cards >}}
