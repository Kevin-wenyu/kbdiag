---
title: "wal：WAL 体量、保留、归档与检查点"
linkTitle: "wal"
description: "检查 WAL 位点、sys_wal 目录大小、保留原因（wal retention）、归档健康度（wal archive）与检查点（wal checkpoint）。"
weight: 120
aliases: ["/docs/reference/archive/", "/docs/reference/checkpoint/"]
---

`sys_wal` 增长时，对比复制槽保留量、归档积压和检查点活动。

## 常用命令

```bash
kbdiag wal
kbdiag wal retention
kbdiag wal archive
kbdiag wal checkpoint
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/wal_primary.txt.golden`

```text
wal OK  primary  system@local  2026-09-27 21:20:09+08

POSITION
  lsn  : 0/A9128C08
  file : 0000000300000000000000A9  current_tli=3

SYS_WAL
  usage        : 179 files, 2688 MB
  max_wal_size : 1024 MB
```

## 关键信号与下一步

- 总览 `OK` 表示已采集保留证据。对比各槽起始位点，保留范围有重叠，不能相加。
- 遇到 `UNKNOWN` 先查 `sys_ls_waldir()` 和 `sys_ls_archive_statusdir()` 权限。对照待归档的 `.ready` 与完成标记 `.done`。
- 归档适用（主库非 `off`，备库为 `always`）且已配置命令时，最近失败晚于成功，或有失败且从未成功，判 `WARN`。
- 归档适用时，`true`、`:` 或 `exit 0` 等空操作触发告警，空命令跳过失败判定。恢复能力须另行验证。
- 备库按 restartpoint 解读检查点。`checkpoint_warning=0` 表示关闭该告警。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
