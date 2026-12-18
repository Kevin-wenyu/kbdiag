---
title: "space: filesystems, WAL size, databases and tablespaces"
linkTitle: "space"
description: "Check data/WAL/tablespace filesystem usage, WAL retention settings, database sizes, and tablespace capacities."
weight: 80
---

Inspects host filesystems for `data_directory`, `sys_wal`, and external tablespaces (local Unix socket only), plus WAL directory volume/limits, database sizes, and tablespaces. Read-only: never removes WAL segments or inspects table contents.

## Usage

```bash
kbdiag space
kbdiag space db
kbdiag space tablespace
kbdiag space --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `kbdiag space` | Overview of local mounts, WAL size, databases, and tablespaces |
| `kbdiag space db [name]` | Rank databases by size or inspect one database (`--limit`) |
| `kbdiag space tablespace [name]` | Rank tablespaces by size and show storage paths (`--limit`) |
| `--json` | Emit JSON probes (`space.disk`, `space.wal`, `inst.databases`, `space.tablespaces`) |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: `space.disk_full` when free space on a `data_directory` or `wal` filesystem drops below one WAL segment (`wal_segment_size`).
- **`OK` (`exit=0`)**: All probes collected cleanly with no redacted sizes and at least one WAL segment free on `data_directory` and `wal` filesystems.
- **`UNKNOWN` (`exit=3`)**: Remote connection (`space.disk: not_applicable`), missing `sys_wal` or `tablespace` `statfs` permission (`partial: skipped`), denied `sys_ls_waldir()` (`kbdiag_ro`), or missing segment size. Surviving mounts remain visible under `DISK` even on partial skips.

The disk rules above apply to `space`. `space db [name]` and `space tablespace [name]` check visibility within their own scope only. A masked size prints `?` and NULL prints `-`. A missing named target leaves incomplete evidence (UNKNOWN).

## Example output

Regression fixture `internal/scenario/testdata/space_primary.txt.golden`

```text
space OK  primary  system@local  2026-09-27 21:20:09+08

DISK
  MOUNT  PATHS                                                         USED    SIZE    FREE  USE
  ?      data_directory /home/kingbase/cluster/install/kingbase/data  14 GB  199 GB  185 GB   7%
  ?      wal /home/kingbase/cluster/install/kingbase/data/sys_wal
    Instance lower bound: 3068 MB

WAL
  sys_wal : 2656 MB  (177 files)
  limits  : max_wal_size=1024 MB  wal_keep=8192 MB (512 x 16 MB)

DATABASES  count=5  visible total=382 MB
  DATABASE    SIZE
  test      325 MB
  esrep      15 MB
  mydb       14 MB
  kingbase   14 MB
  security   14 MB

TABLESPACES  count=3
  NAME         LOCATION               SIZE
  sys_default  (in data_directory)  411 MB
  sys_global   (in data_directory)  735 kB
  sysaudit     (in data_directory)   24 kB
  Databases and tablespaces overlap. Do not add totals.

NEXT
  kbdiag object table
```

## Related Commands

- [`kbdiag wal`]({{< relref "/docs/reference/wal" >}}) — inspect current LSN position, replication slots, and `archive_ready` backlog
- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — check inactive replication slots retaining WAL
- [`kbdiag object`]({{< relref "/docs/reference/object" >}}) — find the largest tables and indexes inside a database
