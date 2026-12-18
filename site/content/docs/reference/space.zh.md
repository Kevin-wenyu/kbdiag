---
title: "space：磁盘容量、WAL 体量与库/表空间"
linkTitle: "space"
description: "核对数据目录/WAL/表空间所在文件系统余量、WAL 保留上限以及各数据库与表空间大小。"
weight: 80
---

磁盘余量告急时，先定位挂载点，再按大小排查数据库和表空间。

## 常用命令

```bash
kbdiag space
kbdiag space db
kbdiag space tablespace
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/space_primary.txt.golden`

```text
space OK  primary  system@local  2026-09-27 21:20:09+08

DISK
  MOUNT  PATHS                                                         USED    SIZE    FREE  USE
  ?      data_directory /home/kingbase/cluster/install/kingbase/data  14 GB  199 GB  185 GB   7%
  ?      wal /home/kingbase/cluster/install/kingbase/data/sys_wal
    Instance lower bound: 3068 MB
```

## 关键信号与下一步

- 数据或 WAL 所在文件系统可用空间不足一个 WAL 段时，总览判 `FAIL`。对照 `FREE` 和 `wal_segment_size`。
- 远程连接、路径不可读或段大小缺失可导致 `UNKNOWN`。在本机复查目录和 `sys_ls_waldir()` 权限。
- `db` 和 `tablespace` 仅检查各自范围的可见性。具名目标不存在时判 `UNKNOWN`。大小列的 `?` 表示遮蔽，`-` 表示 NULL。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
