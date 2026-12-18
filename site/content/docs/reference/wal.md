---
title: "wal: WAL volume, retention, archiving and checkpoints"
linkTitle: "wal"
description: "Check WAL LSN position, sys_wal directory size, retention blockers (wal retention), archiver health (wal archive), and checkpoints (wal checkpoint)."
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

When `sys_wal` grows, compare slot retention, archive backlog and checkpoint activity.

## Common commands

```bash
kbdiag wal
kbdiag wal retention
kbdiag wal archive
kbdiag wal checkpoint
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/wal_primary.txt.golden`

```text
wal OK  primary  system@local  2026-09-27 21:20:09+08

POSITION
  lsn  : 0/A9128C08
  file : 0000000300000000000000A9  current_tli=3

SYS_WAL
  usage        : 179 files, 2688 MB
  max_wal_size : 1024 MB
```

## Key signals and next steps

- `OK` means retention evidence was collected. Compare slot restart positions without adding overlapping byte ranges.
- For `UNKNOWN`, check access to `sys_ls_waldir()` and `sys_ls_archive_statusdir()`. Track pending `.ready` files against `.done` markers.
- With archiving active (primary mode other than `off`, standby `always`), a configured command warns if failure follows the last success or it has failed without ever succeeding.
- Active archiving with `true`, `:` or `exit 0` warns. An empty command skips failure checks. Verify recovery separately.
- On standbys read checkpoints as restartpoints. A zero `checkpoint_warning` disables the warning.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
