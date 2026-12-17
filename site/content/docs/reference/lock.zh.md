---
title: "lock：锁阻塞链与 DDL 队列诊断"
linkTitle: "lock"
description: "查看锁等待、阻塞树与 DDL 队列前置者。"
weight: 40
aliases: ["/docs/reference/locks/"]
---

定位持锁源头、等待队列以及被挡住但正阻断后续读写的 DDL 前置请求。只读安全：不中断持锁会话，也不释放任何锁。

## 用法

```bash
kbdiag lock                       # 阻塞者与等待队列汇总
kbdiag lock --tree                # 阻塞层级树与 DDL 前置请求
kbdiag lock 91815                 # 聚焦展示与 PID 91815 相连的链
kbdiag lock --table public.orders # 聚焦展示涉及目标表的阻塞链
kbdiag lock --tree --limit 100    # 调整等待 PID 展示上限（0 不限制）
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `--tree` | 展开等待者身份和可见 SQL，保留 DDL 队列标记 |
| `--table <name>` | 按表筛选展示的阻塞链（仅解析当前库或共享对象名） |
| `--lock-wait-warn <秒>` | 触发 `WARN` 的等锁阈值（默认 `10` 秒） |
| `--limit <N>` | 限制展示等待 PID 数（`0` 不限）；全局阻塞关系采集上限为 50 个等待 PID |

## 判定与输出解读

没有锁等待时只显示实例首行与 `No lock waits observed.`。有等待时先看告警和 `SUMMARY`，再沿 `ROOT BLOCKERS` 检查持锁者状态、事务年龄、应用和 SQL。`blocks` 统计所有可达的下游会话，同一 PID 只算一次。

- 等待达到阈值时返回 WARN（1）。DDL 排队和 2PC 的提示独立于阈值。无法关联预备事务时显示 `gid=?`，用 `kbdiag txn` 核对。
- 仅 V9 非空 `waitstart` 提供精确时长。V8R6 和 V9 空起点回退到 `state_change`，`<=2m (est.)` 表示估计上界。遮蔽的时长显示 `? (masked)`，不展示被遮蔽的事务年龄或 SQL。
- `UNPROBED WAITERS` 表示未查询阻塞关系。已查询但未发现阻塞者的 PID 单独标记。证据不完整且没有已确认告警时返回 UNKNOWN（3）。
- 多个父节点共享的等待者只在影响最大的父节点下展开。环路在 `[cycle -> PID …]` 处停止。PID 与表名筛选取连通分量交集，判定仍覆盖全部已采集请求。跨库对象显示为库名和 OID，按 `NEXT` 切库核对表名。

## 示例（测试夹具，`--limit 0`）

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
WARN  2PC prepared transaction (gid=?) holds ShareLock on public.长表名, blocking 1 session
WARN  DDL queue pileup: PID 101 waiting AccessExclusiveLock on public.orders blocks 2 downstream sessions
UNKNOWN  wait_time: 1 waiting row masked (insufficient_privilege)
SUMMARY  5 waiting sessions  5 lock requests  2 root blockers  1 unprobed

ROOT BLOCKERS
  PID 100  state=idle in transaction  xact=3m3s  alice@10.0.0.8  app=订单服务  blocks=3
    holds  public.orders (AccessExclusiveLock)
    sql    LOCK TABLE public.orders IN ACCESS EXCLUSIVE MODE
    +- PID 101 [DDL queue predecessor]  AccessExclusiveLock on public.orders  waited 2m
    +- PID 102  AccessShareLock on public.orders  waited <=30s (est.) (also blocked by PID 101)
    +- PID 103  AccessShareLock on public.orders  waited ? (masked) (also blocked by PID 101)
  PID 2PC  blocks=1
    holds  public.长表名 (ShareLock)
    +- PID 104  ExclusiveLock on public.长表名  waited <=0s (est.)

UNPROBED WAITERS (1)
  +- PID 105 [blocker unprobed]  ShareLock on transactionid (row/txn lock wait)  waited <=5s (est.)

NEXT
  kbdiag session 100
  kbdiag txn
  kbdiag lock --tree
```

## 关联命令

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 钻取根持锁 PID 的事务状态与完整 SQL
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — 排查未完成 `2PC` 或超长事务持锁源头
- [`kbdiag progress`]({{< relref "/docs/reference/session" >}}) — 排查 `CREATE INDEX CONCURRENTLY` 等待旧快照情况
