---
title: "wal: WAL volume, retention, archiving and checkpoints"
linkTitle: "wal"
description: "Check WAL LSN position, sys_wal directory size, retention blockers (wal retention), archiver health (wal archive), and checkpoints (wal checkpoint)."
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

## Purpose {#purpose}

`kbdiag wal` inspects current WAL LSN/timeline position, `sys_wal` directory volume, retention settings, replication slot spans, and archive `.ready` backlog. Subcommands focus on `wal archive`, `wal checkpoint`, and `wal retention`.

## Common commands {#commands}

```bash
# WAL position, sys_wal volume, limits, and retention overview
kbdiag wal

# Diagnose WAL retention blockers (largest slot span and oldest .ready archive file)
kbdiag wal retention

# Check archive_mode, archive_command (credential-redacted), and archiver failures
kbdiag wal archive

# Inspect last checkpoint / restartpoint and cumulative checkpoint statistics
kbdiag wal checkpoint
```

## Subcommands and local flags {#flags}

None of the four `wal` routes take local flags (use global flags such as `--json`, `--timeout`, `--total-timeout`):

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag wal` | — | — | WAL LSN position, `sys_wal` file count/size, limits, slot spans, and archive queue overview. |
| `kbdiag wal retention` | — | — | Same underlying probe set as `kbdiag wal`, formatted to highlight largest slot retention span and oldest `.ready` file. |
| `kbdiag wal archive` | — | — | Archiver settings, last archived/failed WAL file, failure count, and `.ready`/`.done` queue counts. |
| `kbdiag wal checkpoint` | — | — | Last checkpoint (`LAST RESTARTPOINT` on standby), timed vs requested counts, sync/write timings, and `max_wal_size`/`checkpoint_timeout`. |

## Real output and field guide {#output}

```text
wal OK  primary  system@local  2026-09-27 21:20:09+08

POSITION
  lsn  : 0/A9128C08
  file : 0000000300000000000000A9  current_tli=3

SYS_WAL
  usage        : 179 files, 2688 MB
  max_wal_size : 1024 MB
  wal_keep     : 8192 MB  (512 x 16 MB)

RETENTION
  Slot spans and pending archives can overlap; do not sum them or add them to disk usage.
  archiving : 1 .ready file waiting, 174 .done
  slots (1):
    SLOT           STATE   RETAINED  RESTART_LSN
    repmgr_slot_2  active   0 bytes  0/A9128C08

NEXT
  kbdiag wal archive
```

- **Shared probe collection between `wal` and `wal retention`**: both commands collect the exact same underlying probes (`wal.position`, `space.wal`, `slot.list`, `archive.ready`); `wal retention` adds focused retention-blocker callouts (largest slot span + oldest `.ready` file).
- **Do not sum slot spans**: multiple replication slots (and pending `.ready` archive files) can retain overlapping WAL ranges — summing their retained bytes overcounts actual `sys_wal` disk usage.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `archive.noop` (`wal archive`) | `WARN` | Archiving is active (`archive_mode != off`, and `always` on standby) and normalized `archive_command` is a no-op (`exit 0`, `true`, `:`, `/bin/true`, `/usr/bin/true`). |
| `archive.failing` (`wal archive`) | `WARN` | Archiving is active and `last_failed_time` is non-null and later than `last_archived_time` (or archiving has never succeeded). |
| `wal` / `wal retention` / `wal checkpoint` | Display-only | No threshold alerts (`rule.Display`); degrades to **`UNKNOWN`** if directory-listing functions or control-data views fail or lack privileges. |

## Boundaries and edge cases {#boundaries}

> [!WARNING] Directory permissions, standby archiving, and checkpoint observation limits
> - **`sys_ls_waldir()` / `sys_ls_archive_statusdir()` privileges**: non-privileged roles without directory-listing grants receive `42501` (`insufficient_privilege`) on `space.wal` or `archive.ready`, which degrades `wal` / `wal retention` / `wal archive` to **`UNKNOWN`** whenever no confirmed `WARN` finding supersedes it.
> - **Standby WAL position**: on standbys, `kbdiag` automatically queries `sys_last_wal_replay_lsn()` instead of `sys_current_wal_lsn()` (which fails during recovery).
> - **Standby `wal archive`**: archiving rules (`archive.noop` / `archive.failing`) evaluate on a standby only when `archive_mode = always`; when `archive_mode = on`, archiving rules do not fire, but a failed `archive.ready` probe (`sys_ls_archive_statusdir()`) can still degrade `wal archive` to **`UNKNOWN`**.
> - **`archive_command` privacy**: credentials embedded in `archive_command` (passwords, tokens, URIs) are redacted automatically before output.
> - **`wal checkpoint` observation boundary**: reports cumulative counters since last bgwriter/checkpointer stats reset and the last recorded control-file checkpoint/restartpoint — it does not stream live write rates (pair with `kbdiag session progress` during an active checkpoint).

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag wal` | `wal` |
| `kbdiag wal archive` | `archive` |
| `kbdiag wal checkpoint` | `checkpoint` |
| `kbdiag wal retention` | `wal.retention` |

## Related playbooks {#scenarios}

- [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [Vacuum, bloat & freeze horizon]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [`space` reference]({{< relref "/docs/reference/space" >}}) — check whether the WAL filesystem is approaching `< 1 WAL segment`
- [`ha` reference]({{< relref "/docs/reference/ha" >}}) — drill into inactive replication slots pinning WAL
