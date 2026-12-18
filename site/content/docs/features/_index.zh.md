---
title: "功能总览"
description: "按问题和作用域选择 12 个规范命令。"
weight: 20
---

先确定问题与作用域。`check` 是有界十域巡检，不是全库逐表审计。

<!-- GENERATED:CLI-GROUPS-ZH:START -->
## 总入口 {#group-0}

| 命令 | 入口与说明 |
|---|---|
| [`status`]({{< relref "/docs/reference/status" >}}) | `status sample` — 查看实例身份与基础健康状态：角色、复制、连接数、库容量与磁盘（两者兼有） |
| [`check`]({{< relref "/docs/reference/check" >}}) | 有界十域巡检：致命问题置顶，并显式报告各域覆盖情况（两者兼有） |

## 运行与并发 {#group-1}

| 命令 | 入口与说明 |
|---|---|
| [`session`]({{< relref "/docs/reference/session" >}}) | `session waits`; `session progress` — 列出活动会话或钻取单个 PID；展示等待摘要（排障） |
| [`lock`]({{< relref "/docs/reference/lock" >}}) | 列出锁等待会话及其直接阻塞源（排障） |
| [`txn`]({{< relref "/docs/reference/txn" >}}) | 排查长事务、两阶段提交（2PC）与 XID 地平线（排障） |

## 工作负载 {#group-2}

| 命令 | 入口与说明 |
|---|---|
| [`sql`]({{< relref "/docs/reference/sql" >}}) | `sql top`; `sql show [signed-int64]` — 累计高开销 SQL 统计；默认等价于 sql top（两者兼有） |

## 存储、对象与维护 {#group-3}

| 命令 | 入口与说明 |
|---|---|
| [`space`]({{< relref "/docs/reference/space" >}}) | `space db [name]`; `space tablespace [name]` — 查看空间占用去向：文件系统、WAL、数据库与表空间（两者兼有） |
| [`object`]({{< relref "/docs/reference/object" >}}) | `object summary`; `object table [name]`; `object partition [name]`; `object index [name]`; `object seq [name]` — 盘点与诊断数据库对象（两者兼有） |
| [`maint`]({{< relref "/docs/reference/maint" >}}) | `maint summary`; `maint vacuum`; `maint freeze` — 自动清理、事务冻结与维护健康状态（两者兼有） |

## 持久化与刷盘 {#group-4}

| 命令 | 入口与说明 |
|---|---|
| [`wal`]({{< relref "/docs/reference/wal" >}}) | `wal archive`; `wal checkpoint`; `wal retention` — 定位 WAL 位置、sys_wal 占用与积压滞留原因：参数、复制槽与归档（排障） |

## 复制与实例 {#group-5}

| 命令 | 入口与说明 |
|---|---|
| [`ha`]({{< relref "/docs/reference/ha" >}}) | `ha summary`; `ha repl`; `ha slots [name]`; `ha cluster` — 主备复制与 repmgr 集群状态（两者兼有） |
| [`server`]({{< relref "/docs/reference/server" >}}) | `server params`; `server license` — 实例配置参数与授权许可状态（盘点） |
<!-- GENERATED:CLI-GROUPS-ZH:END -->

## 作用域与解释

`session`、`lock`、`txn`、`session progress`、`ha repl`、`ha slots`、`server` 面向当前连接实例；锁对象名仅解析当前库或共享对象。`object`、`maint vacuum` 面向当前库；`maint freeze` 同时展示全实例库龄与当前库表龄；`space` 含仅限本机 Unix socket 采集的文件系统证据。`ha cluster` 读取 repmgr 元数据库（默认为 `esrep`）。

`sql` 基于 `sys_stat_statements` 累计统计按 `(dbid, userid, queryid)` 独立排序，不是慢查询日志。`status sample` 则在短时有界窗口内采样全实例 WAL、分库增量与等待事件分布。
