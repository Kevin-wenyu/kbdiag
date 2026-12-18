---
title: "Vacuum, bloat & freeze horizon"
description: "Track dead-tuple backlog, XID/MXID freeze age, active vacuum progress, and horizon holders blocking tuple reclamation."
weight: 50
---

Use this playbook when dead tuples accumulate, autovacuum lags behind write workload, or `kbdiag check` / `kbdiag maint` warns about table/database freeze age.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: growing dead-tuple ratio, degrading sequential/index scan latency, rising `datfrozenxid` / `datminmxid` age, or long-running autovacuum workers.
- **Role & scope boundaries**:
  - **Run on primary**: standbys do not execute autovacuum; run `kbdiag maint` on the primary for vacuum and freeze planning.
  - **Default schema scopes differ by subcommand**: `kbdiag maint` / `maint summary` defaults to `public`; `kbdiag maint vacuum` defaults to non-system schemas; `kbdiag maint freeze` defaults to all schemas. Add `--all-schemas` when you want full-database table visibility (mutually exclusive with `--schema`).
  - **Database-level freeze age is always instance-wide**: passing `--schema` narrows only the per-table list, never database `datfrozenxid` / `datminmxid` assessment.
- **Version & semantic boundaries**:
  - **Dead tuples ≠ physical bloat**: `maint vacuum` reports dead-tuple backlog and autovacuum lag from `sys_stat_user_tables`, not actual on-disk free-space fragmentation.
  - **V8R6 vs V9R2 XID width**: KES V8R6 uses 32-bit XIDs and can hit 32-bit wraparound stop limits (`FAIL`); KES V9R2 uses 64-bit XIDs (parsed as `uint64`), so V9R2 does not emit the 32-bit wraparound stop `FAIL`, while multixact age and dead-tuple bloat still require attention.

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag maint"] --> B["Step 2: kbdiag maint vacuum --all-schemas & maint freeze"]
  B --> C["Step 3: kbdiag session progress"]
  C --> D["Step 4: kbdiag txn (find horizon pins)"]
  D --> E{"Horizon pinned by txn / 2PC / slot?"}
  E -- "Yes" --> F["Resolve horizon holder first, then vacuum"]
  E -- "No" --> G["Step 5: kbdiag object table --by dead & tune autovacuum"]
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Get the maintenance overview

Start with `kbdiag maint` (or explicit `kbdiag maint summary`) and then expand across schemas so tables outside `public` are never missed.

```bash
kbdiag maint
kbdiag maint vacuum --all-schemas --limit 20
kbdiag maint freeze --limit 20
```

- Check both **table-level** dead-tuple backlog / freeze age and **database-level** `datfrozenxid` / `datminmxid` age.
- On V8R6, treat database or table freeze age nearing wraparound limits as an immediate priority.

### Check whether vacuum is already running

Before assuming autovacuum is broken, verify active vacuum and index-build progress with `kbdiag session progress`.

```bash
kbdiag session progress
```

- `kbdiag session progress` checks live progress for `VACUUM`, `CREATE INDEX`, `CLUSTER`/`VACUUM FULL`, and checkpoints via its two progress probes (`progress.list` and `progress.checkpoint`).
- Its verdict depends on probe success and phase-field privilege masking: when both progress probes succeed without masking and return zero rows, `kbdiag session progress` returns `OK` (nothing is currently running—not an error).
- If a vacuum worker is running for hours on one huge table, inspect its PID with `kbdiag session <pid>` to see whether it is I/O-throttled (`VacuumDelay`) or blocked on a lock.

### Find what is pinning the cleanup horizon

Autovacuum cannot reclaim dead tuples newer than the oldest global `xmin` horizon. Always run `kbdiag txn` and `kbdiag ha slots` before launching manual `VACUUM`—running `VACUUM` while a horizon pin remains wastes I/O without freeing space.

```bash
kbdiag txn
kbdiag ha slots
```

- Inspect `HORIZON` / `HOLDERS` in `kbdiag txn` for:
  1. Long-running active or `idle in transaction` sessions holding `backend_xmin`.
  2. Orphaned `2PC` prepared transactions (visible on primary only).
  3. Inactive or lagging replication slots with old `xmin` / `catalog_xmin`, or standbys holding back `xmin` via `hot_standby_feedback = on`.

### Cross-check dead tuples against object size

Compare dead-tuple leaders with overall table size in the target database (`-d <db>`).

```bash
kbdiag object table --by dead --all-schemas --limit 20
kbdiag object table --by size --all-schemas --limit 20
```

- Catalog estimates stay low-lock by default; only inspect individual suspect tables or pass `--exact` (within `--exact-budget`) when needed.
- Inspect autovacuum parameters if cleanup consistently falls behind write rate:

```bash
kbdiag server params --name autovacuum
```

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — prefer non-blocking `VACUUM` over `VACUUM FULL`
> `kbdiag` never executes `VACUUM`, `VACUUM (FREEZE)`, `VACUUM FULL`, or `REINDEX`. During business hours, **avoid `VACUUM FULL`** because it takes an `AccessExclusiveLock` and rewrites the entire table.

| Confirmed bottleneck | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| Old `xmin` / `2PC` / slot blocking cleanup | Confirm holder via `kbdiag txn` and `kbdiag ha slots` | Clear the root holder first (commit/rollback/terminate with owner approval, or address lagging slot), then let autovacuum catch up |
| High freeze age on V8R6 (or multixact pressure) | Re-check `kbdiag maint freeze` and `kbdiag session progress` | Run manual `VACUUM (FREEZE, VERBOSE) <table>` (non-exclusive lock) during low load; raise `autovacuum_freeze_max_age` / cost limit only after careful review |
| Autovacuum too slow on high-churn hot tables | Check `kbdiag maint vacuum --all-schemas` and `kbdiag server params --name autovacuum` | Tune per-table `autovacuum_vacuum_scale_factor` / `autovacuum_vacuum_cost_limit` manually on the primary |
| Severe physical bloat needing space return to OS | Confirm table & index footprint via `kbdiag object table --by size` and `kbdiag space` | Plan a maintenance-window online rewrite tool or controlled `VACUUM FULL` / partition drop after validating free disk space |

## Related command manuals {#related}

- [maint — Autovacuum lag & freeze horizon]({{< relref "/docs/reference/maint" >}})
- [txn — Horizon holders, long transactions & 2PC]({{< relref "/docs/reference/txn" >}})
- [session — Active workers & vacuum progress]({{< relref "/docs/reference/session" >}})
- [object — Dead-tuple & size ranking]({{< relref "/docs/reference/object" >}})
- [wal — WAL generation & checkpoint impact]({{< relref "/docs/reference/wal" >}})
