---
title: "space：磁盘容量、WAL 体量与库/表空间"
linkTitle: "space"
description: "核对数据目录/WAL/表空间所在文件系统余量、WAL 保留上限以及各数据库与表空间大小。"
weight: 80
---

## 用途定位 {#purpose}

`kbdiag space` 用于定位 `data_directory`、`sys_wal` 与表空间所在的文件系统挂载点与可用余量，展示 `sys_wal` 体量与 WAL 保留参数，并按大小排序各数据库与表空间。`kbdiag space db` 与 `kbdiag space tablespace` 分别用于下钻数据库或表空间清单（或按名称查单个目标）。

## 常用命令 {#commands}

```bash
# 查看空间全貌：本机文件系统、sys_wal、数据库与表空间
kbdiag space

# 按大小排序数据库或查看单个数据库
kbdiag space db --limit 50
kbdiag space db test

# 按大小排序表空间或查看单个表空间
kbdiag space tablespace --limit 50
kbdiag space tablespace sys_default

# 发现大库后，务必用 -d 切换到目标库再下钻对象
kbdiag -d test object table --limit 20
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag space` | — | — | 本机文件系统余量（仅 Unix 套接字）、`sys_wal` 大小/上限、全实例数据库与表空间概览。 |
| `kbdiag space db` | `--limit` | `50` | 最多展示数据库数量（`0` 为不限制）；可选位置参数 `[name]` 精确过滤单个库。 |
| `kbdiag space tablespace` | `--limit` | `50` | 最多展示表空间数量（`0` 为不限制）；可选位置参数 `[name]` 精确过滤单个表空间。 |

## 真实输出与字段解读 {#output}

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

- **数据库与表空间不可相加**：数据库对象存放在表空间内，两者统计口径天然重叠。
- **下钻大库须切库**：`space` 是实例级视图，而 `object` 仅查当前连接库；发现大库后务必加 `-d <db>` 再执行 `kbdiag object table` 或 `kbdiag object index`。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `space.disk_full` | `FAIL` | 承载 `data_directory` 或 `sys_wal` 的文件系统可用空间 `< wal_segment_bytes`（不足单个 WAL 段）。仅承载外部表空间的挂载点只展示不触发此规则。 |
| `space db` / `space tablespace` | 纯展示 | 按 `size_bytes` 降序排列（`NULL` 置后）；指定 `[name]` 不存在或不可见时标记 `skipped` 并判 **`UNKNOWN`**。 |

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] 本机套接字限制与目录权限边界
> - **远程 TCP / 回环连接（`localhost`/`127.0.0.1`/`::1`）**：`space.disk` 依赖本机 `statfs`（仅 Unix 套接字 `-h /tmp` 或套接字目录可用）；走 TCP 时 `space.disk` 记为 `not_applicable`，导致 `kbdiag space` 判 **`UNKNOWN`**。
> - **`sys_ls_waldir()` 目录权限**：无权读取 `sys_wal` 的低权限账号会触发 `42501`（`insufficient_privilege`），导致 `kbdiag space` 判 **`UNKNOWN`**。
> - **库/表空间大小权限**：无权调用 `pg_database_size` / `pg_tablespace_size` 的对象会记为遮蔽（`redacted[]` -> `UNKNOWN`）。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag space` | `space` |
| `kbdiag space db` | `space.db` |
| `kbdiag space tablespace` | `space.tablespace` |

## 相关排查剧本 {#scenarios}

- [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}})
- [`wal` 手册]({{< relref "/docs/reference/wal" >}}) — 排查 `sys_wal` 滞留原因
- [`object` 手册]({{< relref "/docs/reference/object" >}}) — 切换 `-d <db>` 下钻大表、分区与索引
