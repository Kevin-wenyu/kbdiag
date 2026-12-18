---
title: "space: filesystems, WAL size, databases and tablespaces"
linkTitle: "space"
description: "Check data/WAL/tablespace filesystem usage, WAL retention settings, database sizes, and tablespace capacities."
weight: 80
---

When disk space runs low, locate the affected mount and rank databases and tablespaces by size.

## Common commands

```bash
kbdiag space
kbdiag space db
kbdiag space tablespace
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/space_primary.txt.golden`

```text
space OK  primary  system@local  2026-09-27 21:20:09+08

DISK
  MOUNT  PATHS                                                         USED    SIZE    FREE  USE
  ?      data_directory /home/kingbase/cluster/install/kingbase/data  14 GB  199 GB  185 GB   7%
  ?      wal /home/kingbase/cluster/install/kingbase/data/sys_wal
    Instance lower bound: 3068 MB
```

## Key signals and next steps

- The overview reports `FAIL` if the data or WAL filesystem has less than one WAL segment free. Check `FREE` against `wal_segment_size`.
- Remote checks, inaccessible paths or missing segment size can yield `UNKNOWN`. Rerun locally and check directory and `sys_ls_waldir()` permissions.
- `db` and `tablespace` only check visibility in scope. A missing named target yields `UNKNOWN`. Sizes show `?` for masked values and `-` for NULL.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
