---
title: "txn：长事务、2PC 与最老视界诊断"
linkTitle: "txn"
description: "排查长事务、未完成的两阶段提交（2PC）与最老 xmin/xid 视界持有者。"
weight: 50
---

列出未提交长事务与孤立两阶段提交（`2PC`），并综合会话、`2PC` 与复制槽定位卡住 vacuum 推进的最老视界源头。只读安全：绝不自动提交、回滚或终止事务。

## 用法

```bash
kbdiag txn                              # 活动事务、2PC 与最老视界持有者
kbdiag txn --xid=9007199254740993       # 定点钻取单个 XID（严格区分 owner 与 horizon_reference）
kbdiag txn --gid='app_tx_01'            # 按精确原始 GID 钻取单个 2PC 事务
kbdiag txn --xact-warn 600 --prepared-warn 600
kbdiag txn --limit 20                   # 控制显示条数（0 不限；判定覆盖全量）
kbdiag txn --json                       # 查看 txn.target 64 位字符串 XID 与原始 2PC GID
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `--xid <uint64>` | 定点钻取正整数 XID，严格隔离事务持有者（`backend_xid`/`2PC`）与仅持快照/复制槽视界者 |
| `--gid <string>` | 按未裁剪的精确原始 GID 钻取单个 `2PC` 事务 |
| `--xact-warn <秒>` | 活动事务触发 `WARN` 的时长阈值（默认 `300` 秒） |
| `--prepared-warn <秒>` | 两阶段提交（`2PC`）触发 `WARN` 的滞留阈值（默认 `900` 秒） |
| `--limit <N>` | 限制展示的活动事务条数（`0` 不限制；`2PC` 事务不截断，且判定覆盖全量事务） |
| `txn --json` | `session.activity`, `txn.prepared`, `slot.list`, `txn.feedback`, `txn.horizon`, `txn.horizon_holders` |
| `txn --xid` / `txn --gid` (`--json`) | `txn.target`, `txn.long`, `session.activity`, `txn.prepared`, `lock.list`, `slot.list`. XID 为字符串，GID 保留空格。 |

## 判定与输出解读

- **WARN（1）** 包括 `txn.long`、`txn.prepared` 及涉及目标的已确认长等待。无持有者的视界引用中，若非活跃槽的 `xmin` 或 `catalog_xmin` 挂住目标 XID，触发 `slot.inactive`，没有时长阈值。
- **`UNKNOWN`（`exit=3`）**：`session.activity` 被遮蔽/失败、关键探针缺失、目标未找到（`txn.not_found`）、备库查 `--gid`（`txn.prepared = not_applicable`），或多 `2PC` 并发下出现 `sys_blocking_pids=0` 无法排他归因时诚实标为未知（绝不盲目错怪）。备库场景下 `HORIZON` 子摘要（`txn.horizon`）恒为 `UNKNOWN`（主库槽位/反馈/2PC 不可见），但不覆盖普通 `kbdiag txn` 的本地顶层 verdict。
- **用法错误（`exit=64`）**：`--xid` 与 `--gid` 混用、`--xid` 非正整数或 `--gid=""`。
- **Owner 与视界隔离及 `txn.feedback` 拓扑限制**：仅挂住 `backend_xmin` / 槽位 `xmin` / `catalog_xmin` 的会话或槽位与真实事务持有者（`backend_xid`/`2PC`）隔离展示，且 `catalog_candidate_xid` 与 `user_table_candidate_xid` 分域计算。在 `repmgr` 带槽拓扑（配置 `primary_slot_name`）下，备库 `hot_standby_feedback` 记录在物理槽 `xmin`（`slot_retainer`），主库 `sys_stat_replication.backend_xmin` 为 `NULL`；仅无槽物理备库产生非空 `backend_xmin`（`feedback_retainer`，已在临时无槽 KES V8 备库实测验证，KES V9R2 非空 `backend_xmin` 分支仅单元测试验证）。处置 `2PC` 或评估完整清理视界须在主库核查并先向协调者确认最终结果。

用 `--xid` 或 `--gid` 交叉核对会话、锁和预备事务。`prepared_database` 为所在库，`prepared_age` 对应 `prepared_age_s`。

## 2PC 测试夹具，2 秒告警使用降低的阈值（`--xact-warn 1 --prepared-warn 1`）

顶部列出告警和视界采集缺口。缺失的数据源可能藏有更早的持有者。开放事务按权限显示 `user@client/db`、应用名和 SQL。排查两阶段事务时先看 `lock`，再按加引号的 GID 下钻。GID 含非 ASCII 字符或控制字符时，NEXT 省略该下钻命令。

```text
txn WARN  primary  system@local  2026-09-26 19:42:53+08
WARN  two-phase transaction kbdiag_inj_2pc prepared 2s ago and not finished, holding back the vacuum horizon
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6175 user_table=6175 catalog=-
  xid=6175 owner 2PC kbdiag_inj_2pc
  Candidates do not prove tuple retention.

PREPARED TRANSACTIONS
  Check the 2PC coordinator before commit/rollback.
  xid=6175 age=2s gid=kbdiag_inj_2pc system/test

NEXT
  kbdiag lock
  kbdiag txn --gid 'kbdiag_inj_2pc'
```

## 关联命令

- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 查看长事务 PID 的当前/历史 SQL 与持锁情况
- [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — 排查卡住 `xmin` / `catalog_xmin` 推进的复制槽
- [`kbdiag maint vacuum`]({{< relref "/docs/reference/maint" >}}) / [`kbdiag maint freeze`]({{< relref "/docs/reference/maint" >}}) — 评估长事务造成的死元组与事务号年龄影响
