---
title: "Slow SQL & workload analysis"
description: "Separate live wait pressure from cumulative sys_stat_statements hotspots and drill safely into query identity and target tables."
weight: 20
---

Use this playbook when response latency spikes, CPU or buffer read pressure climbs, or you need to tell whether a hot query is running right now versus dominating cumulative counters since the last stats reset.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: slow API endpoints, sustained CPU/IO utilization, rising temporary file spills, or high wait counts in `kbdiag status`.
- **Read-only guardrails**: `kbdiag` forces `default_transaction_read_only = on` and `lock_timeout = 500ms`. It **never** executes `EXPLAIN ANALYZE`, creates indexes, or modifies parameters.
- **Extension, privilege & version boundaries**:
  - `kbdiag sql` / `sql top` / `sql show` depend on `sys_stat_statements`. If the extension is absent or `track = none` with no retained rows, `kbdiag` reports `UNKNOWN` / `skipped` (retained historical rows under `track = none` can still return `OK` with a note).
  - On KES V9R2, `sql show` correlates cumulative stats with live PIDs via `sys_stat_activity.queryid`. On KES V8R6 (`sys_stat_activity.queryid` absent), `sql show` marks live correlation `unavailable` and returns `UNKNOWN` (exit `3`) even when cumulative stats succeed—it never fuzzy-matches SQL text or falsely claims zero active sessions.
  - Without `sys_monitor`, other users' SQL text in `session` and `sql` is redacted (`<insufficient privilege>`).

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag status & kbdiag session waits"] --> B{"Dominant live wait?"}
  B -- "Lock wait" --> C["Switch to Lock waits playbook"]
  B -- "Maintenance phase" --> D["Check kbdiag session progress"]
  B -- "CPU / IO / IPC / none" --> E["Step 2: kbdiag sql top --by=time"]
  E --> F["Step 3: kbdiag sql show --id=-42"]
  F --> G["Step 4: kbdiag object table public.orders --catalog-only"]
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Capture live pressure before looking at totals

Check instance health and current wait distribution first. `kbdiag session waits` shows **right now**; `kbdiag sql top` shows **cumulative totals since statistics reset**.

```bash
kbdiag status
kbdiag session waits
kbdiag session --min-xact-age 5
```

- If `Lock` waits dominate, pivot directly to [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}}).
- If long-running `VACUUM` or index builds appear, inspect `kbdiag session progress` or pivot to [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}).
- Remember that `--min-xact-age` filters text output rows only; summary counts, findings, and `--json` rows ignore text-only filters (while `--json` still respects `--limit`).

### Rank cumulative hotspots across dimensions

Sort `sys_stat_statements` across total time, mean latency, call frequency, shared block reads, or temp spill so a single high-total historical query does not hide a current latency regression.

```bash
kbdiag sql top --by=time
kbdiag sql top --by=mean --limit 20
kbdiag sql top --by=io --sql-db=test --sql-user=system
kbdiag sql top --by=temp
```

- `--by=io` ranks by **shared block reads (`shared_blks_read`)**, which reflects buffers missed in shared buffers and read from the OS cache or storage—do not equate it one-to-one with physical disk I/O.
- `--sql-db` and `--sql-user` filter statement attribution inside `sys_stat_statements`; they are independent of the connection flags `-d` and `-U`.
- Always read `calls`, `mean`, `max`, and `total` together: high `total` with tiny `mean` points to call amplification, while high `mean` with low `calls` points to plan/index/bloat issues.

### Drill into exact query identity

Inspect a specific `queryid` with `sql show`. `queryid` is a signed 64-bit integer (`0` is allowed, and negative IDs are common).

```bash
kbdiag sql show --id=<signed-int64> --sql-db=test --sql-user=system
kbdiag sql show -- -42
```

- Pass negative IDs via `--id=-42` or `-- -42` so the CLI parser does not treat `-42` as a flag.
- Identical `queryid` values under different `(dbid, userid)` pairs are kept separate and never merged.
- If live correlation is unavailable on V8R6, use `kbdiag session <pid>` on currently active slow PIDs from Step 1 to confirm the live SQL text.

### Inspect target table structure safely

When a slow query points to a specific table, inspect its estimated row count, dead tuples, and indexes.

```bash
kbdiag -d <db> object table public.orders --catalog-only
kbdiag -d <db> object index --invalid --all-schemas --limit 0
```

- Pass `-d <db>` to target the business database, and add `--limit 0` whenever you want the complete invalid-index list (the default `--limit=20` truncates both text and JSON output); always check whether any collection coverage gaps (`redacted[]` / `UNKNOWN`) were reported.

> [!WARNING] Lock boundary on named object inspection
> By default, `kbdiag object table public.orders` (without `--catalog-only`) runs exact relation-size and index-definition queries that acquire `AccessShareLock` (bounded by `lock_timeout = 500ms`). During heavy DDL contention, add `--catalog-only` first to skip those target-table `AccessShareLock` probes and rely on catalog estimates (still subject to catalog access and `lock_timeout = 500ms`, not a promise of zero locks of any kind).

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — no automatic `EXPLAIN ANALYZE` or DDL
> `kbdiag` never runs `EXPLAIN ANALYZE`, never creates/drops indexes, and never changes `work_mem` or planner GUCs. Verify execution plans manually in a safe environment or read-only session before changing schemas or parameters.

| Root cause indicator | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| High `mean` / `shared_blks_read` on a table | Check table stats and indexes via `kbdiag object table <name> --catalog-only` and `kbdiag maint vacuum` | Run read-only `EXPLAIN` (not `ANALYZE` on writes) in `ksql`, refresh stale stats (`ANALYZE`), or schedule `CREATE INDEX CONCURRENTLY` |
| High `temp` spill in `sql top --by=temp` | Check disk headroom with `kbdiag space` and `work_mem` via `kbdiag server params --name work_mem` | Optimize sort/hash queries first; tune `work_mem` cautiously per role/session (multiplies per concurrent sort/hash node) |
| High `calls` with low `mean` | Confirm caller distribution via `kbdiag session` (`application_name`, `user`) | Fix N+1 loops, add batching or application caching instead of micro-tuning SQL |
| Invalid index discovered | Confirm full list in the target database via `kbdiag -d <db> object index --invalid --all-schemas --limit 0` (default `--limit=20` truncates text and JSON) and verify no coverage gaps | Rebuild or drop invalid indexes manually during an approved window |

## Related command manuals {#related}

- [sql — Cumulative workload & queryid drill-down]({{< relref "/docs/reference/sql" >}})
- [session — Active sessions, waits & PID drill-down]({{< relref "/docs/reference/session" >}})
- [status — Instant overview & baseline sampling]({{< relref "/docs/reference/status" >}})
- [object — Tables, indexes, partitions & sequences]({{< relref "/docs/reference/object" >}})
- [space — Disk & tablespace pressure]({{< relref "/docs/reference/space" >}})
