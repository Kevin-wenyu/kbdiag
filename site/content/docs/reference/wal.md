---
title: "wal: WAL volume, retention, archiving and checkpoints"
linkTitle: "wal"
description: "Check WAL LSN position, sys_wal directory size, retention blockers (wal retention), archiver health (wal archive), and checkpoints (wal checkpoint)."
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

Inspects current WAL/replay position, `sys_wal` disk footprint, retention factors (replication slots, `wal_keep_segments`, pending `.ready` files), and archiver status (`kbdiag wal archive`). Read-only: never switches, deletes, or checkpoints WAL.

## Usage

```bash
kbdiag wal
kbdiag wal retention
kbdiag wal archive
kbdiag wal checkpoint
kbdiag wal --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `kbdiag wal` | Show WAL/replay LSN, `sys_wal` size, `max_wal_size`, `wal_keep_segments`, slots, and `.ready` count |
| `kbdiag wal retention` | Compare slot restart positions, archive backlog, and WAL retention settings |
| `kbdiag wal archive` | Show `archive_mode`, `archive_command`, archiver counts/timestamps, and `.ready`/`.done` queue |
| `kbdiag wal checkpoint` | Show checkpoint frequency, checkpointer/bgwriter/backend dirty-buffer writes, and checkpoint settings |
| `--json` | Emit structured JSON (`wal.position`, `space.wal`, `slot.list`, `archive.ready`, `archive.status`) |

## Verdict & Reading Output

- **`wal`**:
  - **`OK` (`exit=0`)**: All WAL probes collected cleanly; retention items with `NEXT` guide follow-up to `kbdiag ha slots` or `kbdiag wal archive`.
  - **`UNKNOWN` (`exit=3`)**: Non-monitoring roles (`kbdiag_ro`) skip `sys_ls_waldir()` and `sys_ls_archive_statusdir()`.
- **`wal archive`**:
  - **`WARN` (`exit=1`)**: `archive.failing` when `archive_mode` is active (primary, or standby with `always`), `archive_command` is non-empty, and `last_failed_time` is newer than `last_archived_time` (or never succeeded).
  - **`OK` (`exit=0`)**: Archiving healthy, intentionally disabled (`off` or standby `on`).
  - **`UNKNOWN` (`exit=3`)**: `archive.status` or `archive.ready` failed/skipped.

## Example (KES V9R2 Primary, `COLUMNS=80`)

```text
wal  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    2026-12-06T15:17:59Z)

POSITION
--------
  lsn  : 10/53013B68
  file : 000000010000001000000053

SYS_WAL
-------
  usage : 39 files, 608 MB

WHAT KEEPS WAL HERE
-------------------
  max_wal_size      : 1024 MB
  wal_keep_segments : 0 bytes  (0 x 16 MB)
  archiving         : 0 .ready files waiting
  slots (1):
    repmgr_slot_2: 5678 kB (inactive)

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' slots
    # inspect inactive replication slot retaining WAL
```

```text
wal archive  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    2026-12-06T15:17:59Z)

SETTINGS
--------
  archive_mode    : always
  archive_command : exit 0
  archive_timeout : 0 (off)

ARCHIVER  (COUNTING SINCE 2026-12-05T14:35:42Z)
-----------------------------------------------
  status    count  last_wal                      age
  --------  -----  ------------------------  -------
  archived     19  000000010000001000000052  50s ago
  failed        0  -                               -

WAITING
-------
  files : 0 .ready, 2 .done
```

## Related Commands

- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — inspect inactive replication slots and `xmin` / WAL retention
- [`kbdiag wal checkpoint`]({{< relref "/docs/reference/wal" >}}) — checkpoint vs bgwriter vs backend buffer writes
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — filesystem free space for `data_directory`, `sys_wal`, and tablespaces
