---
title: "排查慢 SQL"
description: "区分瞬时等待、累计计数与实时查询身份。"
weight: 20
---

## 区分此刻与累计

`session waits` 反映此刻的等待分布，`session` 定位当前活跃 PID。`sql top` 基于 `sys_stat_statements` 统计重置以来的累计开销排序，不代表该语句此刻正在执行；判读时需结合调用次数、`mean`、`max` 与 `total`。

```bash
kbdiag session waits
kbdiag session
kbdiag sql top --by=time
kbdiag sql top --by=calls --sql-db=test --sql-user=system
kbdiag sql show --id=<signed-int64> --sql-db=test --sql-user=system
kbdiag session <pid>
```

`queryid` 是有符号 64 位整数（可为负数），传负数时需用 `--id=<负数>` 或 `-- <负数>`。`--sql-db`、`--sql-user` 筛选统计归属，`-d`、`-U` 控制诊断连接。

## 核对身份与能力

不同 `(dbid, userid)` 下的相同 `queryid` 独立统计，绝不混并。在 KES V9R2 上 `sql show` 可通过 `sys_stat_activity.queryid` 直接关联活跃会话 PID；在缺少活动 `queryid` 列的内核（如 KES V8R6）上会明确标记 `unavailable` 并返回 `UNKNOWN`，不因文本相似做模糊匹配，也不误报“零活跃”。

## 沿瓶颈深钻

命中 `Lock` 等待转向 `lock --tree`，长维护阶段查看 `session progress`，临时文件或 I/O 偏高时结合 `space` 与 `wal` 判断。统计扩展缺失或 `track=none` 且无历史残留行时会报告 `UNKNOWN`/skipped（若此前残留记录仍可读则返回 `OK` 并注明 `track=none`）；诊断工具绝不会自动修改配置或执行在线 `EXPLAIN`。

[SQL 负载参考]({{< relref "/docs/reference/sql" >}}) · [会话诊断参考]({{< relref "/docs/reference/session" >}})
