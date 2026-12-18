---
title: "Connections & session pressure"
description: "Triage connection saturation, idle-in-transaction pile-ups, long transactions, and session pool bottlenecks safely."
weight: 60
---

Use this playbook when applications hit `too many clients already`, connection count approaches capacity, or `idle in transaction` and long-running sessions accumulate.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: client connection errors, `inst.connections` (`FAIL`) in `kbdiag status`, surging `idle in transaction` or waiting sessions, or degraded pool throughput.
- **Exhaustion formula**: `kbdiag status` triggers `inst.connections` (`FAIL`, exit `2`) only when usable non-superuser capacity `max_connections - superuser_reserved_connections > 0` and `connections >= max_connections - superuser_reserved_connections`—there is **no** fixed 80% or 90% threshold. Note `connections` counts the `kbdiag` session itself, whereas `clients` excludes it.
- **Reserved-slot tip**: if application users are already locked out because non-superuser slots are full, connect locally as a superuser via Unix socket (`/tmp/.s.KINGBASE.<port>`) to use reserved slots (`superuser_reserved_connections`).
- **Privilege & filter boundaries**:
  - Plain `kbdiag session` list mode evaluates `idle in transaction` `WARN` rules, **not** lock-wait `WARN` rules (flags such as `--state=waiting` and `--wait-type` filter displayed rows only; single-PID drill-down `kbdiag session <pid>` merges lock-wait evaluation).
  - Privilege masking (`redacted[]`) or `track_activities = off` creates a coverage gap that degrades top-level verdict to `UNKNOWN` **only when no confirmed `WARN` exists**; if a visible `idle in transaction` breach (or lock wait on `session <pid>`) triggers `WARN`, top-level verdict stays `WARN`.
  - Text-only filters on `kbdiag session` (`--all`, `--state`, `--session-user`, `--session-db`, `--app`, `--wait-type`, `--min-xact-age`) filter text output rows only; summary counters, findings, and `--json` rows ignore those text filters (while `--json` still respects `--limit`).

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag status"] --> B["Step 2: kbdiag session & session waits"]
  B --> C{"Dominant session pattern?"}
  C -- "idle in transaction" --> D["Step 3a: kbdiag session --state=idle-in-txn & kbdiag txn"]
  C -- "Waiting on locks/IO" --> E["Step 3b: kbdiag session --state=waiting & kbdiag lock --tree"]
  C -- "High idle pool fan-out" --> F["Step 3c: kbdiag server params --name max_connections"]
  D --> G["Step 4: Coordinate with app owner before manual action"]
  E --> G
  F --> G
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Check connection headroom and role

Run `kbdiag status` first to compare `connections` (includes `kbdiag` itself) and `clients` (excludes `kbdiag`) against `max_connections` and `superuser_reserved_connections`.

```bash
kbdiag status
kbdiag session waits
```

- Approaching `max_connections - superuser_reserved_connections` indicates connection-exhaustion risk; `inst.connections` (`FAIL`, exit `2`) triggers and ordinary non-superuser application accounts are rejected only once `connections` reaches or exceeds `max_connections - superuser_reserved_connections` (with usable capacity `> 0`), even while superuser reserved slots remain available.

### Slice sessions by state, owner, and duration

Use `kbdiag session` to inspect `TOP SOURCES` and separate active queries, `idle in transaction` leaks, waiting backends, and idle connection pools.

```bash
kbdiag session --limit 30
kbdiag session --all --session-user=app_rw --limit 30
kbdiag session --state=idle-in-txn --min-xact-age 10
kbdiag session --state=waiting --limit 30
kbdiag session --app=order-api --sql-len 120
```

- Plain `kbdiag session` hides `idle` rows by default while still aggregating all client connections in `TOP SOURCES`; add `--all` together with `--session-user`, `--session-db`, or `--app` when you need to inspect individual `idle` rows during a connection storm.
- Plain `kbdiag session` list mode does **not** raise lock-wait `WARN` findings; `--state=waiting` matches **all** non-idle wait states (`Lock`, `LWLock`, `IO`, `Client`, etc.) for row filtering only.
- `--sql-len` defaults to `auto` (internal sentinel `-1`; passing `--sql-len=-1` explicitly is rejected with exit `64`, while `--sql-len=0` disables width truncation).
- If you see lock waits dominating, jump to [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}}).
- Drill into any suspicious backend PID with `kbdiag session <pid>` (single-PID drill-down merges lock-wait `WARN` evaluation).

### Cross-check long transactions and horizon impact

Open transactions not only hold connection slots—they can also hold locks and pin vacuum `xmin`. Check `kbdiag txn` to see age, prepared transactions, and horizon holders.

```bash
kbdiag txn
kbdiag txn --xact-warn 300 --prepared-warn 60
```

- On standbys, `sys_prepared_xacts` is not populated; verify `2PC` on the primary.

### Inspect connection and timeout configuration

Check effective running values, parameter sources, and `pending_restart` status from `sys_settings`.

```bash
kbdiag server params --name max_connections
kbdiag server params --name superuser_reserved_connections
kbdiag server params --name idle_in_transaction_session_timeout
```

- `kbdiag server params --name <name>` reads `sys_settings` (effective running value, source, and `pending_restart`); it does not directly read config-file target values from `sys_file_settings`. When `pending_restart` is true, follow the `NEXT` hint as a privileged DBA to inspect `sys_file_settings` and verify the target value configured on disk.
- Restricted parameters are readable by superuser or roles granted `sys_read_all_settings` / `pg_read_all_settings`; an invisible `--name` lookup may return `skipped`.

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — `kbdiag` never terminates sessions or runs `ALTER SYSTEM`
> `kbdiag` never calls `pg_terminate_backend()`, `pg_cancel_backend()`, or `ALTER SYSTEM`. Coordinate with application owners before terminating `idle in transaction` sessions or restarting to change `max_connections`.

| Pattern found | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| `idle in transaction` leak from one app/user | Confirm `application_name`, duration, and `LAST SQL` via `kbdiag session <pid>` and `kbdiag txn` | Fix missing commit/rollback in app code; set a sane `idle_in_transaction_session_timeout` per role; terminate leaked sessions only after owner confirmation |
| Connection storm from unpooled or oversized app pools | Check `TOP SOURCES` in `kbdiag session` first, then run `kbdiag session --all` with `--session-user`, `--session-db`, and `--app` to inspect rows including `idle` connections | Right-size application connection pools or introduce connection pooling (e.g., PgBouncer) rather than blindly raising `max_connections` |
| Backends piling up behind lock/IO stalls | Pivot to `kbdiag lock --tree` or `kbdiag session waits` | Clear the underlying lock/SQL bottleneck first—raising `max_connections` while queries pile up only worsens contention |
| Need higher `max_connections` after capacity review | Verify current value and pending restarts via `kbdiag server params --name max_connections` | Schedule a planned restart window (`max_connections` is postmaster-context) and validate memory headroom (`work_mem` × concurrency) |

## Related command manuals {#related}

- [status — Connection exhaustion & instant overview]({{< relref "/docs/reference/status" >}})
- [session — Filtered session list, waits & PID drill-down]({{< relref "/docs/reference/session" >}})
- [txn — Long transactions, 2PC & xmin horizon]({{< relref "/docs/reference/txn" >}})
- [lock — Blocking chains & lock waits]({{< relref "/docs/reference/lock" >}})
- [server — Instance parameters & pending restarts]({{< relref "/docs/reference/server" >}})
