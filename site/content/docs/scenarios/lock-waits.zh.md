---
title: "排查锁等待"
description: "查找持锁源头、排队 DDL 前驱与事务负责人。"
weight: 10
---

## 找到阻塞链

先运行 `lock --tree` 查看完整阻塞层级，再按 PID 或表收窄。排队中的 DDL 即使尚未拿到目标锁，也可能挡住后续查询；直接阻塞者未必是根持锁源头。

```bash
kbdiag lock --tree
kbdiag lock <pid>
kbdiag lock --table public.orders
kbdiag session <pid>
kbdiag txn
```

多次命令之间的快照可能发生变化。`lock <pid>` 与 `--table` 只过滤展示链路，`GLOBAL FINDINGS` 仍按已采集的全量锁记录判定；仅阻塞关系采边（查找持锁方 PID）设全局上限 50 个等待 PID。跨库锁 OID 不会按当前库同名表解析。

## 核对事务负责人

`session <pid>` 展示完整 SQL（`idle in transaction` 标为 `LAST SQL`）、等待事件、持锁/等锁明细与事务时长。`idle in transaction` 仅表示事务未结束，不证明它一定阻塞他人。再用 `txn` 查看 `HORIZON` / `HOLDERS` 视界摘要，核查老事务、可独立持锁的两阶段提交（`2PC`）及卡住清理视界的复制槽。

## 操作前验证

若使用不带 `sys_monitor` 的账号排查，他人 SQL 会被遮蔽；在依赖 `state_change` 推算等锁的内核上（如无 `sys_locks.waitstart` 时），他人等锁时长同样会被遮蔽并判为 `UNKNOWN`（而在 V9R2 上即使 SQL 脱敏，若 `waitstart` 可见仍可算出等锁时长）。与事务负责人确认后再决定提交、回滚或取消会话；`kbdiag` 从不自动杀会话。

[锁诊断参考]({{< relref "/docs/reference/lock" >}}) · [会话诊断参考]({{< relref "/docs/reference/session" >}}) · [事务视界参考]({{< relref "/docs/reference/txn" >}})
