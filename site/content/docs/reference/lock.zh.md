---
title: "lock：锁阻塞链与 DDL 队列诊断"
linkTitle: "lock"
description: "查看锁等待、阻塞树与 DDL 队列前置者。"
weight: 40
aliases: ["/docs/reference/locks/"]
---

读写受阻时，沿等待链查找根持锁者和挡住后续请求的排队 DDL。

## 常用命令

```bash
kbdiag lock
kbdiag lock --tree
kbdiag lock 100
kbdiag lock --table public.orders
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/locks_pileup.txt.golden` · `--limit 3`

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
WARN  DDL queue pileup: PID 101 waiting AccessExclusiveLock on public.orders blocks 2 downstream sessions
UNKNOWN  wait_time: 1 waiting row masked (insufficient_privilege)
SUMMARY  5 waiting sessions  5 lock requests  2 root blockers  1 unprobed
```

## 关键信号与下一步

- 等锁满 10 秒即使根不可见也报 WARN。DDL 或 2PC 告警要求下游等待达阈值。遇到 `gid=?` 用 `kbdiag txn` 核对。
- 仅 V9R2 非空 `waitstart` 给出精确时长。`(est.)` 是按 `state_change` 估算的上界，`? (masked)` 表示时长被遮蔽。
- 最多查询 50 个等待 PID 的阻塞关系。`UNPROBED WAITERS` 尚未查询。证据不全且无已确认 WARN 时返回 UNKNOWN。
- `blocks` 按下游 PID 去重。示例中用 `kbdiag session 100` 查根持锁者，跨库 OID 按 `NEXT` 切库核实。
- PID 和表名筛选取匹配链的交集，筛选和 `--limit` 均不缩小判定范围。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
