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
kbdiag lock --tree --limit 100    # 调整等待行展示上限（0 不限制）
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `--tree` | 输出阻塞层级树并标出 `[DDL queue predecessor]` |
| `--table <name>` | 按表筛选展示的阻塞链（仅解析当前库或共享对象名） |
| `--lock-wait-warn <秒>` | 触发 `WARN` 的等锁阈值（默认 `10` 秒） |
| `--limit <N>` | 限制展示等待行数（`0` 不限）；全局阻塞关系采集上限为 50 个等待 PID |

## 判定与输出解读

- **`WARN`（`exit=1`）**：等锁时长达到 `--lock-wait-warn`（默认 `10` 秒），包括被未提交两阶段提交（`2PC`）长期阻塞的场景。
- **`UNKNOWN`（`exit=3`）**：非监控账号看不到他人等锁时长时返回 `UNKNOWN`；注意 `lock <pid>` 与 `--table` 仅在采集后筛选输出与 `NEXT`，`FINDINGS` 仍按全实例判定，且不突破全局 50 等待 PID 的采边上限。`lock --tree` 中未采边节点（`BlockedBy == nil`）会明确标为 `[blocker unprobed]`（若自身还挡住下游等待者则标 `[root holder; blocker unprobed]`），严格区分于快照已采但无阻塞者的 `[no visible blocker at snapshot]`。
- **V8R6 与 V9 差异**：无 `sys_locks.waitstart` 的版本按 `state_change` 显示上界估算 `<=Ns (est.)`。

## 实测示例（KES V9 主库，`--tree`）

```text
lock  WARN  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-06T12:20:44Z)

OVERVIEW
--------
  waiting : 6 sessions, 6 lock requests

BLOCKING TREE
-------------
  PID 2PC [root holder]
    holds : transactionid xid=77390 ExclusiveLock gid=kbdiag_lab_2pc_shop
  +- PID 62630
      waits : ShareLock on transactionid xid=77390 (9m 28s)
      session : user=kbdiag_lab_settle app=settle-2pc
      sql : UPDATE account_ledger SET balance_cents = balance_cents +...
  PID 62620 [root holder]
    holds : public.orders AccessShareLock
    session : user=kbdiag_lab_bi app=bi-export
    sql : SELECT count(*) FROM orders WHERE id <= 100
  +- PID 62626 [DDL queue predecessor]
      holds : queued ahead for public.orders AccessExclusiveLock
      session : user=system app=flyway-migrate
      sql : ALTER TABLE orders ADD COLUMN IF NOT EXISTS kbdiag_lab_co...
    +- PID 62629,62631,62633,62634 (4 sessions)
        waits : AccessShareLock on public.orders (9m 28s)
        session : user=kbdiag_lab_order app=order-api
        sql : SELECT total_cents FROM orders WHERE id = 1

FINDINGS
--------
  [WARN] lock.waiting  session 62626 has waited 568s for AccessExclusiveLock on public.orders, blocked by 62620
  ...

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' session 62620  # inspect blocker (1 waiter)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' session 62626  # inspect blocker (4 waiters)
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' txn  # inspect prepared blocker (2PC)
```

## 关联命令

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 钻取根持锁 PID 的事务状态与完整 SQL
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — 排查未完成 `2PC` 或超长事务持锁源头
- [`kbdiag progress`]({{< relref "/docs/reference/session" >}}) — 排查 `CREATE INDEX CONCURRENTLY` 等待旧快照情况
