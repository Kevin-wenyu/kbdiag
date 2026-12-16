---
title: "功能总览"
description: "按问题和作用域选择 12 个规范命令。"
weight: 20
---

先确定问题与作用域。`check` 是有界九域巡检，不是全库逐表审计。

<!-- GENERATED:CLI-GROUPS-ZH:START -->
## 总入口 {#group-0}

| 命令 | 入口与说明 |
|---|---|
| [`status`]({{< relref "/docs/reference/status" >}}) | `status sample` — Show what this instance is and whether its basics hold: role, replication, connections, sizes, disk [both] |
| [`check`]({{< relref "/docs/reference/check" >}}) | Bounded health check: fatal findings first, with explicit domain coverage [both] |

## 运行与并发 {#group-1}

| 命令 | 入口与说明 |
|---|---|
| [`session`]({{< relref "/docs/reference/session" >}}) | `session waits`; `session progress` — List sessions or inspect one PID; wait summary [triage] |
| [`lock`]({{< relref "/docs/reference/lock" >}}) | List lock waits and their direct blockers [triage] |
| [`txn`]({{< relref "/docs/reference/txn" >}}) | Transactions, 2PC, and XID horizon [triage] |

## 工作负载 {#group-2}

| 命令 | 入口与说明 |
|---|---|
| [`sql`]({{< relref "/docs/reference/sql" >}}) | `sql top`; `sql show [signed-int64]` — Cumulative SQL statistics; defaults to top [both] |

## 存储、对象与维护 {#group-3}

| 命令 | 入口与说明 |
|---|---|
| [`space`]({{< relref "/docs/reference/space" >}}) | `space db [name]`; `space tablespace [name]` — Show where the space goes: filesystems, WAL, databases, tablespaces [both] |
| [`object`]({{< relref "/docs/reference/object" >}}) | `object summary`; `object table [name]`; `object partition [name]`; `object index [name]`; `object seq [name]` — Inventory and diagnose database objects [both] |
| [`maint`]({{< relref "/docs/reference/maint" >}}) | `maint summary`; `maint vacuum`; `maint freeze` — Vacuum, freeze, and maintenance health [both] |

## 持久化与刷盘 {#group-4}

| 命令 | 入口与说明 |
|---|---|
| [`wal`]({{< relref "/docs/reference/wal" >}}) | `wal archive`; `wal checkpoint`; `wal retention` — Where WAL is, how much sys_wal holds, and what keeps it: settings, slots, archiving [triage] |

## 复制与实例 {#group-5}

| 命令 | 入口与说明 |
|---|---|
| [`ha`]({{< relref "/docs/reference/ha" >}}) | `ha summary`; `ha repl`; `ha slots [name]`; `ha cluster` — Replication and repmgr cluster [both] |
| [`server`]({{< relref "/docs/reference/server" >}}) | `server params`; `server license` — Instance configuration and license [inventory] |
<!-- GENERATED:CLI-GROUPS-ZH:END -->

## 作用域与解释

`session`、`lock`、`txn`、`progress`、`repl`、`slots`、`server` 面向当前连接实例；锁对象名仅解析当前库或共享对象。`object`、`vacuum` 面向当前库；`freeze` 同时展示全实例库龄与当前库表龄；`space` 含仅限本机 Unix socket 采集的文件系统证据。`cluster` 读取 repmgr 元数据库（默认为 `esrep`）。

`sql` 基于 `sys_stat_statements` 累计统计按 `(dbid, userid, queryid)` 独立排序，不是慢查询日志。`profile` 则在短时有界窗口内采样全实例 WAL、分库增量与等待事件分布。
