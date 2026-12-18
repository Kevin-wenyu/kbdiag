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

## Example (KES V9R2 Primary, `COLUMNS=80`)

```text
space  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    2026-12-06T15:17:56Z)

DISK
----
  filesystems : 1
  holds                 used    size   free  use
  -------------------  -----  ------  -----  ---
  data_directory, wal  30 GB  128 GB  97 GB  24%

WAL
---
  files        : 39 files
  total_size   : 608 MB
  max_wal_size : 1024 MB
  wal_keep     : 0 bytes  (0 x 16 MB)

DATABASES
---------
  count : 5
  total : 26 GB
  database     size
  ----------  -----
  oneta_demo  26 GB
  test        17 MB
  esrep       17 MB
  kingbase    16 MB
  security    16 MB

TABLESPACES
-----------
  count : 3
  name         location               size
  -----------  -------------------  ------
  sys_default  (in data_directory)   26 GB
```

## Related Commands

- [`kbdiag wal`]({{< relref "/docs/reference/wal" >}}) — inspect current LSN position, replication slots, and `archive_ready` backlog
- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — check inactive replication slots retaining WAL
- [`kbdiag object`]({{< relref "/docs/reference/object" >}}) — find the largest tables and indexes inside a database
