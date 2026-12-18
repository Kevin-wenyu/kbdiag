---
title: "wal：WAL 体量、保留、归档与检查点"
linkTitle: "wal"
description: "检查 WAL 位点、sys_wal 目录大小、保留原因（wal retention）、归档健康度（wal archive）与检查点（wal checkpoint）。"
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

读取 WAL/回放位点、`sys_wal` 占用、保留原因（复制槽、`wal_keep`、`.ready` 待归档队列）及归档状态（`kbdiag wal archive`）；只读检查，绝不切换、删除或触发 checkpoint。

## 用法

```bash
kbdiag wal
kbdiag wal retention
kbdiag wal archive
kbdiag wal checkpoint
kbdiag wal --json
```

## 子命令与参数

| 命令 / 参数 | 说明 |
|---|---|
| `kbdiag wal` | 展示 LSN、WAL 文件、`sys_wal` 体积、`max_wal_size`、`wal_keep`、复制槽与 `.ready` 数量 |
| `kbdiag wal retention` | 对比复制槽 `restart_lsn`、归档积压与 WAL 保留参数 |
| `kbdiag wal archive` | 展示 `archive_mode`、`archive_command`、成功/失败计数与 `.ready`/`.done` 队列 |
| `kbdiag wal checkpoint` | 展示检查点频率、checkpointer/bgwriter/后端刷脏分布与检查点参数 |
| `--json` | 输出结构化 JSON（`wal.position`、`space.wal`、`slot.list`、`archive.ready`、`archive.status`） |

## 判定与输出解读

- **`wal`**：
  - **OK（0）** 表示已采集保留证据。多个槽的保留范围可能重叠，不能相加。
  - **UNKNOWN（3）**：必要输入缺失。目录覆盖取决于 `sys_ls_waldir()` 和 `sys_ls_archive_statusdir()` 的实际执行权限。
- **`wal archive`**：
  - **`WARN`（`exit=1`）**：归档已启用（主库非 `off`，或备库为 `always`）且有 `archive_command`，但最近一次失败晚于最近成功（或从未成功），告警 `archive.failing`。
  - 归档适用时，`true`、`:`、`exit 0` 等明确的空操作触发 `archive.noop`（WARN）。空命令跳过失败判定，可能显示 OK。OK 或命令成功退出均不能证明可恢复。
  - **UNKNOWN（3）**：缺少必要证据且无已确认告警。

`wal_keep` 是跨版本保留配置标签。`.ready` 统计待归档文件，`.done` 统计完成标记。`wal checkpoint` 展示 `checkpoint_lsn`，`checkpoint_warning=0` 表示关闭该告警。备库按 restartpoint 解读。

## 实测示例（KES V9R2 主库，80 列）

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

## 关联命令

- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — 排查非活跃复制槽拉住 WAL 与 `xmin`
- [`kbdiag wal checkpoint`]({{< relref "/docs/reference/wal" >}}) — 检查点触发比例与 bgwriter / backend 刷盘
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — 排查 `data_directory`、`sys_wal` 与表空间磁盘余量
