---
title: "wal: WAL volume, retention, archiving and checkpoints"
linkTitle: "wal"
description: "Check WAL LSN position, sys_wal directory size, retention blockers (wal retention), archiver health (wal archive), and checkpoints (wal checkpoint)."
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

Inspects current WAL/replay position, `sys_wal` disk footprint, retention factors (replication slots, `wal_keep`, pending `.ready` files), and archiver status (`kbdiag wal archive`). Read-only: never switches, deletes, or checkpoints WAL.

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
| `kbdiag wal` | Show WAL/replay LSN, `sys_wal` size, `max_wal_size`, `wal_keep`, slots, and `.ready` count |
| `kbdiag wal retention` | Compare slot restart positions, archive backlog, and WAL retention settings |
| `kbdiag wal archive` | Show `archive_mode`, `archive_command`, archiver counts/timestamps, and `.ready`/`.done` queue |
| `kbdiag wal checkpoint` | Show checkpoint frequency, checkpointer/bgwriter/backend dirty-buffer writes, and checkpoint settings |
| `--json` | Emit structured JSON (`wal.position`, `space.wal`, `slot.list`, `archive.ready`, `archive.status`) |

## Verdict & Reading Output

- **`wal`**:
  - **OK (0)** means the retention evidence was collected. Overlapping slot spans must not be added.
  - **UNKNOWN (3)** when required input is missing. Execution rights on `sys_ls_waldir()` and `sys_ls_archive_statusdir()` determine directory coverage.
- **`wal archive`**:
  - **`WARN` (`exit=1`)**: `archive.failing` when `archive_mode` is active (primary, or standby with `always`), `archive_command` is non-empty, and `last_failed_time` is newer than `last_archived_time` (or never succeeded).
  - Explicit no-ops such as `true`, `:` and `exit 0` trigger `archive.noop` (WARN). An empty command skips failure evaluation and may yield OK. Neither OK nor a successful exit proves recoverability.
  - **UNKNOWN (3)** for missing required evidence without a confirmed alert.

`wal_keep` is the version-neutral retention setting. `.ready` counts pending files and `.done` counts completion markers. `wal checkpoint` shows `checkpoint_lsn` and `checkpoint_warning=0` means warnings are off. On standby interpret checkpoints as restartpoints.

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
