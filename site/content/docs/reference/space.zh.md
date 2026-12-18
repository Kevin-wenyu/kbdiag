---
title: "space：磁盘容量、WAL 体量与库/表空间"
linkTitle: "space"
description: "核对数据目录/WAL/表空间所在文件系统余量、WAL 保留上限以及各数据库与表空间大小。"
weight: 80
---

检查 `data_directory`、`sys_wal` 及独立表空间所在文件系统余量（仅本机 Unix socket 可采集），并统计 `sys_wal` 体积/阈值、各库大小及表空间用量。只读检查：不清理 WAL，也不扫描表内容。

## 用法

```bash
kbdiag space
kbdiag space db
kbdiag space tablespace
kbdiag space --json
```

## 子命令与常用参数

| 命令 / 参数 | 说明 |
|---|---|
| `kbdiag space` | 本机挂载点、WAL 体积、数据库与表空间总览 |
| `kbdiag space db [name]` | 按容量排行数据库或查看单个数据库（`--limit`） |
| `kbdiag space tablespace [name]` | 按容量排行表空间并展示存储路径（`--limit`） |
| `--json` | 输出 JSON 探针（`space.disk`、`space.wal`、`inst.databases`、`space.tablespaces`） |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：`space.disk_full`，`data_directory` 或 `wal` 所在文件系统可用空间低于 1 个 WAL 段（`wal_segment_size`）。
- **`OK`（`exit=0`）**：探针全部完整采集、无权限遮蔽列，且数据与 WAL 文件系统均保留至少 1 个 WAL 段空闲空间。
- **`UNKNOWN`（`exit=3`）**：远程连接（`space.disk` 不适用）、无权限访问 `sys_wal`/表空间挂载点（`partial: skipped`）、无权限调 `sys_ls_waldir()`（如 `kbdiag_ro`）或缺少 WAL 段大小；局部目录无权访问时 `DISK` 仍会保留展示已采集的文件系统。

以上磁盘规则适用于 `space` 总览。`space db [name]` 与 `space tablespace [name]` 只在各自范围核查可见性。大小被遮蔽显示 `?`，NULL 显示 `-`。具名目标不存在时证据不足（UNKNOWN）。

## 输出示例

回归测试夹具 `internal/scenario/testdata/space_primary.txt.golden`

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

## 关联命令

- [`kbdiag wal`]({{< relref "/docs/reference/wal" >}}) — 结合复制槽与归档积压定位 WAL 目录增长原因
- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — 排查卡住 WAL 回收的失效复制槽
- [`kbdiag object`]({{< relref "/docs/reference/object" >}}) — 定位单库内占用空间最大的表与索引
