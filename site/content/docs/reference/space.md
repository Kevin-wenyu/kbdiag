---
title: "space: filesystems, WAL size, databases and tablespaces"
linkTitle: "space"
description: "Check data/WAL/tablespace filesystem usage, WAL retention settings, database sizes, and tablespace capacities."
weight: 80
---

## Purpose {#purpose}

`kbdiag space` identifies which filesystem holds `data_directory`, `sys_wal`, and tablespaces, shows `sys_wal` size and retention caps, and ranks databases and tablespaces by size. `kbdiag space db` and `kbdiag space tablespace` drill into database or tablespace lists (or a single named target).

## Common commands {#commands}

```bash
# Full space overview: local filesystems, sys_wal, databases, and tablespaces
kbdiag space

# Rank databases or inspect a single database
kbdiag space db --limit 50
kbdiag space db test

# Rank tablespaces or inspect a single tablespace
kbdiag space tablespace --limit 50
kbdiag space tablespace sys_default

# After spotting a large database, switch -d to inspect its objects
kbdiag -d test object table --limit 20
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag space` | — | — | Filesystem usage (local Unix socket only), `sys_wal` size/limits, databases, and tablespaces. |
| `kbdiag space db` | `--limit` | `50` | Maximum databases displayed (`0` = unlimited). Optional positional `[name]` filters to one database. |
| `kbdiag space tablespace` | `--limit` | `50` | Maximum tablespaces displayed (`0` = unlimited). Optional positional `[name]` filters to one tablespace. |

## Real output and field guide {#output}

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

- **Do not sum databases and tablespaces**: every database's objects live inside one or more tablespaces, so totals overlap.
- **Follow up on a large database**: `space` is instance-wide, whereas `object` inspects only the connected database — always pass `-d <db>` before running `kbdiag object table` or `kbdiag object index`.

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `space.disk_full` | `FAIL` | Filesystem holding `data_directory` or `sys_wal` has `avail_bytes < wal_segment_bytes` (less than one WAL segment). Tablespace-only mounts are displayed only and not judged by this rule. |
| `space db` / `space tablespace` | Display-only | Sorted descending by `size_bytes` (`NULL` last). Missing or invisible named target sets `StatusSkipped` -> **`UNKNOWN`**. |

## Boundaries and edge cases {#boundaries}

> [!WARNING] Local Unix socket requirement and directory permissions
> - **Remote TCP / loopback (`localhost`/`127.0.0.1`/`::1`)**: `space.disk` requires local `statfs` over a Unix socket (`-h /tmp` or socket dir). Over TCP, `space.disk` is `not_applicable`, causing `kbdiag space` to return **`UNKNOWN`**.
> - **`sys_ls_waldir()` permissions**: non-privileged accounts (without `sys_monitor` / directory-listing grants) cannot list `sys_wal`, so `space.wal` fails with `42501` (`insufficient_privilege`) and `kbdiag space` returns **`UNKNOWN`**.
> - **Tablespace / database size permissions**: databases or tablespaces where `pg_database_size` / `pg_tablespace_size` is denied are counted as masked (`redacted[]` -> `UNKNOWN`).

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag space` | `space` |
| `kbdiag space db` | `space.db` |
| `kbdiag space tablespace` | `space.tablespace` |

## Related playbooks {#scenarios}

- [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
- [`wal` reference]({{< relref "/docs/reference/wal" >}}) — investigate `sys_wal` retention blockers
- [`object` reference]({{< relref "/docs/reference/object" >}}) — drill into large tables, partitions, and indexes inside `-d <db>`
