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

## Example output

Regression fixture `internal/scenario/testdata/wal_primary.txt.golden`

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

Regression fixture `internal/scenario/testdata/archive_primary.txt.golden`

```text
wal archive WARN  primary  system@local  2026-09-27 21:22:49+08
WARN archiving is failing: the last attempt failed (0000000300000000000000A3, 43s ago) and the last success was 11d 7h
  ago (0000000300000000000000A2); 17961 failures since the statistics reset. WAL that is not archived stays in sys_wal
  and is missing from the backups

SETTINGS
  archive_mode    : always
  archive_command : export TZ=Asia/Shanghai;/home/kingbase/cluster/install/kingbase/bin/sys_rman --config
    /rman/kbbr_repo/sys_rman.conf --stanza=kingbase archive-push %p
  archive_timeout : 0 (off)
  last reported success: 2026-09-16T13:49:51+08:00
  last reported failure: 2026-09-27T21:22:07+08:00
  Recoverability unverified: verify archived WAL and restore tests.

ARCHIVER  (counting since 2026-09-15T23:12:34+08:00)
  STATUS    COUNT  LAST_WAL                         AGE
  archived     35  0000000300000000000000A2  11d 7h ago
  failed    17961  0000000300000000000000A3     43s ago

QUEUE
  .ready : 1
  .done  : 174

NEXT
  kbdiag space  # how big sys_wal has grown; why archive_command fails is in the server log (log_directory)
```

## Related Commands

- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — inspect inactive replication slots and `xmin` / WAL retention
- [`kbdiag wal checkpoint`]({{< relref "/docs/reference/wal" >}}) — checkpoint vs bgwriter vs backend buffer writes
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — filesystem free space for `data_directory`, `sys_wal`, and tablespaces
