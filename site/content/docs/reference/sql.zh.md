---
title: "sql：累计负载排行与 queryid 画像"
linkTitle: "sql"
description: "按累计消耗排序 SQL，并按有符号 queryid 钻取画像与活跃会话。"
weight: 70
aliases: ["/docs/reference/top/"]
---

定位累计开销最高的语句，再用有符号 queryid 查找当前活跃会话。

## 常用命令

```bash
kbdiag sql
kbdiag sql top --by=calls --limit=20
kbdiag sql top --sql-db=app --sql-user=app
kbdiag sql show --id=-42
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/sql_show.txt.golden` · `sql show --id=-42`

```text
PROFILE
  queryid=-42; cumulative since statistics reset (reset time unknown)
  scope: instance-wide across all databases (header shows connection db)
  identity   : dbid=1 userid=8 queryid=-42
  scope      : database=app user=system
  execution  : calls=9 total=3.00 s mean=0.00 ms max=0.00 ms rows=0
  blocks     : shared hit=0 read=0 temp written=0
```

## 关键信号与下一步

- 未筛选时 `sql top` 覆盖全实例，头部库名只表示连接库。同一 queryid 按库和用户分开展示。
- 计数自统计重置后累加，`track=none` 仍可能保留旧记录。当前负载用 `kbdiag status sample` 查看。
- `--by io` 按读取块数排名，`--by temp` 按临时块写入数排名。用 `kbdiag space` 核查磁盘余量。
- 遇到 UNKNOWN，检查 `sys_stat_statements`、跟踪设置和 queryid 权限。V8R6 缺少 `sys_stat_activity.queryid`，无法关联活跃会话，改用 `kbdiag session` 查看现场。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
