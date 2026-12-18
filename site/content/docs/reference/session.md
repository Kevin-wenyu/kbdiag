---
title: "session: active sessions, PID detail and wait summary"
linkTitle: "session"
description: "List active and blocking sessions, inspect one PID's SQL and locks, or group current wait events."
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

## Purpose {#purpose}

`kbdiag session` lists active and in-transaction client sessions across the instance (or drills into a single PID's full SQL, locks, and blockers). `kbdiag session waits` groups current wait events across client backends, and `kbdiag session progress` reports active `VACUUM`, `CREATE INDEX`, `CLUSTER`/`VACUUM FULL`, and checkpoint progress. Visible alias: `sessions`.

## Common commands {#commands}

```bash
# Active & in-transaction sessions (default view)
kbdiag session

# Include idle sessions, widen output, and show full SQL text
kbdiag session --all --wide --sql-len 0

# Filter displayed text rows by state, app, database, user, wait type, or xact age
kbdiag session --state waiting --wait-type Lock --sort query --min-xact-age 5
kbdiag session --session-db test --session-user app_rw --app orders-api --limit 100

# Drill into a single PID with custom lock-wait threshold
kbdiag session <pid> --lock-wait-warn 5

# Group current wait events or inspect long-running maintenance progress
kbdiag session waits
kbdiag session progress
```

## Subcommands and local flags {#flags}

`kbdiag session` has **13 local flags**; note which apply to list mode vs single-PID mode (`session <pid>`) and which are text-display-only:

| Command route | Local flag | Default | Scope / mode | Description |
|---|---|---|---|---|
| `kbdiag session` | `--all` | `false` | List, text-only | Include `idle` sessions in text output (default shows active and in-transaction sessions). |
| `kbdiag session` | `--app` | — | List, text-only | Filter displayed rows by `application_name`. |
| `kbdiag session` | `--idle-in-txn-warn` | `300` | List & PID, rule | Seconds an `idle in transaction` session may sit before triggering `WARN` (`>= 0`). |
| `kbdiag session` | `--limit` | `50` | List, text & JSON | Maximum rows displayed/returned (`0` = unlimited). Never narrows rule evaluation. |
| `kbdiag session` | `--lock-wait-warn` | `10` | PID drill, rule | Seconds a lock wait may last before triggering `WARN` (`>= 0`). |
| `kbdiag session` | `--min-xact-age` | `0` | List, text-only | Show only sessions whose transaction age is `>= N` seconds (`>= 0`). |
| `kbdiag session` | `--session-db` | — | List, text-only | Filter displayed rows by database name; summary, findings, and JSON remain unfiltered (JSON still respects `--limit`). |
| `kbdiag session` | `--session-user` | — | List, text-only | Filter displayed rows by database user; summary, findings, and JSON remain unfiltered (JSON still respects `--limit`). |
| `kbdiag session` | `--sort` | `xact` | List, text-only | Sort displayed sessions by `xact` (transaction age) or `query` (current/last statement age). |
| `kbdiag session` | `--sql-len` | `auto` | List, text-only | Maximum SQL display width (`auto` fits terminal width; internal sentinel `-1` is rejected if passed explicitly; `0` imposes no CLI truncation, still bounded by `track_activity_query_size`). |
| `kbdiag session` | `--state` | — | List, text-only | Filter displayed rows by state: `active`, `idle`, `idle-in-txn`, or `waiting` (**all** non-idle wait states, not only `Lock`). |
| `kbdiag session` | `--wait-type` | — | List, text-only | Filter displayed rows by `wait_event_type` (for example `Lock`, `LWLock`, `IO`, `Client`). |
| `kbdiag session` | `--wide` | `false` | List, text-only | Widen table columns for long application/client/SQL fields. |
| `kbdiag session waits` | — | — | Instance | Group active/waiting client backends by wait event. |
| `kbdiag session progress` | — | — | Instance | Show live progress for `VACUUM`, `CREATE INDEX`, `CLUSTER`/`VACUUM FULL`, and checkpoints. |

## Real output and field guide {#output}

```text
session WARN  primary  system@local  2026-09-23 21:40:05+08
WARN  session 236201 has been idle in transaction for 1830s
clients      2 (excl self)  active=1  idle-in-txn=1  idle=0
active_wait  no_wait=1

ACTIVE & IN-TXN SESSIONS (2)
  PID     APP                  STATE        XACT     QUERY    STATE_AGE  WAIT               BLOCK
  236201  kbdiag_inj_idle_txn  idle in txn  30m 30s  30m 30s  30m 30s    Client:ClientRead  -
    system@local/test | select txid_current();
  236188  ksql                 active       0s       0s       0s         -                  -
    system@192.168.105.1/test | select * from orders where id = 42

TOP SOURCES (2 GROUPS)
  COUNT  ACT  TXN  USER    DB    APP                  CLIENT
  1      1    0    system  test  ksql                 192.168.105.1
  1      0    1    system  test  kbdiag_inj_idle_txn  local

NEXT
  kbdiag session 236201
```

- **`clients ... (excl self)`**: excludes `kbdiag`'s own backend.
- **`no_wait`**: no wait event observed at the sample instant; does not prove CPU saturation.
- **`TOP SOURCES`**: aggregates client sessions by `(user, db, app, client)` to expose connection leaks or bursts.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `session.idle_in_txn` | `WARN` | Session in `idle in transaction` or `idle in transaction (aborted)` with `state_age_s >= --idle-in-txn-warn` (default `300s`). |
| `lock.waiting` (`session <pid>`) | `WARN` | Target PID (or a session waiting on it) has an ungranted lock wait `>= --lock-wait-warn` (default `10s`). |
| `session waits` | Display-only | No threshold alerts; returns `UNKNOWN` if `track_activities=off`, client rows are masked, or the wait probe fails. |
| `session progress` | Display-only | No threshold alerts; verdict is driven by the two progress probes (`progress.list`, `progress.checkpoint`) and phase-field masking — succeeds as `OK` when both probes succeed without masking, even with 0 rows (not directly tied to `track_activities=off`). |

## Boundaries and edge cases {#boundaries}

> [!WARNING] `--json`, blocker budget, and privilege boundaries
> - **Text-only filters with `--json`**: passing text-only flags (`--all`, `--state`, `--app`, `--session-db`, `--session-user`, `--wait-type`, `--min-xact-age`, `--sort`, `--wide`, `--sql-len`) alongside `--json` prints a note to stderr and ignores them in JSON output. JSON row count is still bounded by `--limit` (pass `--limit 0` for all collected rows).
> - **`--state=waiting`**: matches **any** non-idle session that has a `wait_event_type` (including `LWLock`, `IO`, `IPC`, `Lock`, etc.), not exclusively lock waits.
> - **`--sql-len` boundary**: default is `auto` (internal `-1`); explicitly passing `--sql-len=-1` fails with exit code `64`. `--sql-len=0` disables CLI truncation, though KingbaseES still truncates queries at `track_activity_query_size`.
> - **Blocker lookup budget**: `sys_blocking_pids()` is capped at **50** distinct lock-waiting PIDs (`DefaultBlockerBudget`).
> - **Missing PID (`session <pid>`)**: if the PID is absent (or already exited), verdict is **`UNKNOWN`** with a stderr notice.
> - **Privileges & `track_activities`**: on `session`, `session <pid>`, and `session waits`, non-`sys_monitor` accounts see `<insufficient privilege>` for other users' SQL/state (`redacted[]`), and `track_activities=off` also creates a coverage gap; these gaps degrade top-level `verdict` to `UNKNOWN` only when no confirmed alert exists — if a confirmed `WARN` is already present (such as a visible `idle in transaction` breach or lock wait; `session <pid>` merges lock-wait evaluation), top-level `verdict` stays `WARN`. On `session progress`, `UNKNOWN` is driven instead by failure/skip of its two progress probes or masked phase fields (when probes succeed with no masking and 0 rows, `session progress` is `OK`).

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag session` | `sessions` |
| `kbdiag session <pid>` | `session` |
| `kbdiag session waits` | `waits` |
| `kbdiag session progress` | `progress` |

## Related playbooks {#scenarios}

- [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})
- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
- [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
