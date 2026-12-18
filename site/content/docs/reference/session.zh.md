---
title: "session：活跃会话、单 PID 详情与等待分布"
linkTitle: "session"
description: "查看活跃与阻塞会话、钻取单个 PID 的 SQL 与锁，或按等待事件聚合。"
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

连接堆积时，用它找出活跃客户端、阻塞者和等待事件。

## 常用命令

```bash
kbdiag session
kbdiag session --all --wide
kbdiag session 795860
kbdiag session waits
kbdiag session progress
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/sessions_primary_injected.txt.golden` · `--idle-in-txn-warn 1`

```text
session WARN  primary  system@local  2026-09-26 19:26:45+08
WARN  session 795860 has been idle in transaction for 1s
clients      5 (excl self)  active=1  idle-in-txn=1  idle=3
active_wait  no_wait=0  Timeout:PgSleep=1
other        walsenders=1  background=7
```

## 关键信号与下一步

- `--app` 和 `--state` 仅筛选展示行，汇总和 JSON 仍覆盖全实例。活动被遮蔽时可能返回 UNKNOWN。
- 样例把事务内空闲告警从默认 300 秒降到 1 秒。PID 详情中的 `LAST SQL` 是上一条语句。
- PID 详情中等锁满 10 秒报 WARN，沿阻塞者 PID 追查或运行 `kbdiag lock --tree`。 空闲事务仅凭自身 `backend_xid` 下钻 `txn --xid`，不能用 `backend_xmin` 认定持有者。
- `session waits` 将后台进程和空闲 WAL 发送循环与活跃等待分开统计。维护任务进度查 `session progress`。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
