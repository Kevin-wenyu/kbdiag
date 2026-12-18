---
title: "Disk growth & WAL buildup"
description: "Isolate whether disk exhaustion is driven by WAL retention, archive backlog, replication slots, or database relation growth."
weight: 30
---

Use this playbook when filesystem usage crosses 90%, `sys_wal` grows unexpectedly, or `kbdiag status` / `kbdiag check` raises a disk or WAL alert.

## Symptoms & prerequisites {#symptoms}

- **Typical symptoms**: host filesystem alerts (`>= 90%` WARN / `>= 95%` FAIL in `status`), `space.disk_full` (`FAIL` on the `data_directory` or `wal` filesystem when WAL segment size is collected and free space drops below 1 WAL segment), rapidly growing `sys_wal/`, or shrinking tablespace headroom.
- **Local socket prerequisite**: run `kbdiag space` locally on the database host over Unix socket (`/tmp/.s.KINGBASE.<port>`). Connecting over TCP (including `localhost`, `127.0.0.1`, or `::1`) is treated as `remote`: local `statfs` probes become `not_applicable` and `kbdiag space` returns `UNKNOWN` (exit `3`).
- **Directory & standby boundaries**:
  - `wal archive` and `wal retention` inspect `sys_wal/` and `sys_wal/archive_status/` via database directory functions; insufficient permissions degrade affected probes to `UNKNOWN`.
  - On standbys with `archive_mode = on` (not `always`), archiving rules are skipped, but a failed `archive.ready` directory read (`sys_ls_archive_statusdir()`) can still degrade `wal archive` to `UNKNOWN`.

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag space (local Unix socket)"] --> B{"Main space consumer?"}
  B -- "sys_wal growing" --> C["Step 2: kbdiag wal archive & kbdiag wal checkpoint"]
  C --> D["Step 3: kbdiag wal retention & kbdiag ha slots"]
  B -- "Data / tablespace growing" --> E["Step 4: kbdiag space db & kbdiag space tablespace"]
  E --> F["Step 5: kbdiag -d appdb object table --by size"]
```

## Step-by-step diagnosis {#steps}

{{% steps %}}

### Measure filesystem headroom locally

Start on the database host via Unix socket so `kbdiag` can inspect mountpoint free space alongside database/tablespace totals.

```bash
kbdiag space
kbdiag space db --limit 20
kbdiag space tablespace --limit 20
```

- `kbdiag space` triggers `space.disk_full` (`FAIL`, exit `2`) **only** for the `data_directory` and `wal` filesystems when WAL segment size collection succeeds and remaining free space drops below 1 WAL segment. Separate custom tablespace filesystems do **not** directly trigger `space.disk_full` `FAIL`—verify their mountpoint capacity manually.
- `kbdiag status` warns at `>= 90%` and fails at `>= 95%` filesystem usage on local Unix socket runs.
- Note whether the pressure sits on the `sys_wal` mountpoint, the `data_directory` mountpoint, or a separate custom tablespace mountpoint.

### Check WAL archiving and checkpoint pressure

If `sys_wal` is expanding, check whether WAL segments are stuck waiting to archive or piling up between checkpoints.

```bash
kbdiag wal archive
kbdiag wal checkpoint
```

- `kbdiag wal archive` inspects `sys_stat_archiver` (`failed_count`, `last_failed_wal`, `last_failed_time`) and pending `.ready` files in `sys_wal/archive_status/`.
- `kbdiag wal checkpoint` checks checkpoint cadence, requested vs timed checkpoints, and sync/write timing.

### Check WAL retention and replication slots

Compare overall WAL retention with active and inactive replication slots.

```bash
kbdiag wal retention
kbdiag ha slots
```

- `kbdiag wal` and `kbdiag wal retention` share the same underlying WAL retention probe logic.
- **Do not sum retained bytes across slots and `.ready` files**: different replication slots and the archiver often retain overlapping WAL LSN ranges, so adding them double-counts disk usage.
- Look for `active = false` slots with large `retained` spans (abandoned standbys, stopped CDC consumers, or misconfigured logical slots).

### Narrow down database and table growth

If `base/` or a custom tablespace drives disk usage rather than `sys_wal/`, identify the top database from `kbdiag space db`, then reconnect explicitly with `-d <db>` to inspect its largest tables.

```bash
kbdiag -d <db> object table --by size --limit 20 --all-schemas
kbdiag -d <db> object table --by dead --limit 20 --all-schemas
```

- By default, `kbdiag object table` uses low-lock catalog estimates (`relpages` / stats) so it does not take `AccessShareLock` across the whole database.
- Only add `--exact` (bounded by `--exact-budget`, default `20`) when you need exact relation sizes for the top candidates; if `--exact` cannot finish within budget or `lock_timeout`, verdict degrades to `UNKNOWN` unless a confirmed `WARN`/`FAIL` exists.
- If a table shows high dead tuples rather than genuine live data growth, follow [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}).

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — NEVER delete files under `sys_wal/`
> Manually deleting files in `sys_wal/` or `sys_wal/archive_status/` can corrupt the instance and prevent crash recovery. `kbdiag` never deletes WAL files, drops replication slots, or runs `VACUUM FULL` / `TRUNCATE`.

| Confirmed cause | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| `archive_command` failing and `.ready` piling up | Re-run `kbdiag wal archive` and verify `archive_command` with `kbdiag server params --name archive_command` | Fix the archive target (network, storage, permissions), confirm `.ready` drains cleanly without deleting WAL files manually |
| Inactive replication slot retaining WAL | Confirm consumer status via `kbdiag ha slots` and `kbdiag ha` | Restore the standby/CDC consumer, or after confirming rebuild plan, drop the obsolete slot manually on the primary (`pg_drop_replication_slot`) |
| Excessive WAL churn from checkpoints / temp writes | Check `kbdiag wal checkpoint` and `kbdiag sql top --by=temp` | Tune batch sizes, checkpoint settings (`max_wal_size`, `checkpoint_timeout`), or runaway temp-spilling queries manually |
| Single table / partition bloat or unpurged history | Confirm size & partition layout via `kbdiag -d <db> object partition --bounds` | Archive/drop obsolete partitions or schedule low-impact bloat cleanup manually during a maintenance window |

## Related command manuals {#related}

- [space — Disk, database & tablespace usage]({{< relref "/docs/reference/space" >}})
- [wal — WAL archiving, checkpoints & retention]({{< relref "/docs/reference/wal" >}})
- [ha — Replication status, slots & repmgr cluster]({{< relref "/docs/reference/ha" >}})
- [object — Table, partition & index inventory]({{< relref "/docs/reference/object" >}})
- [check — Bounded ten-domain patrol]({{< relref "/docs/reference/check" >}})
