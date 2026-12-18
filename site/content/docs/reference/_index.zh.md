---
title: "命令手册"
description: "按六大运维分组组织的 12 个规范命令、作用域规则、21 条隐藏兼容路径迁移表与 10 条可见别名。"
weight: 40
aliases:
  - /docs/features/
---

按问题与作用域选择 12 个规范命令之一。`kbdiag check` 是有界十域巡检，而非全库逐表审计。完整全局参数、子命令与局部参数默认值见[命令与参数速查]({{< relref "/docs/cli-reference" >}})。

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

## 作用域与解释 {#scope}

- **面向当前实例**：`session`、`lock`、`txn`、`session progress`、`ha repl`、`ha slots`、`wal` 与 `server` 面向当前连接实例；锁对象名仅解析当前库或共享对象（跨库对象显示为 `<datname>.<oid>`）。
- **面向当前数据库**：`object` 与 `maint vacuum` 面向当前连接库（`-d`）；`maint freeze` 同时结合**全实例**库级 XID/MXID 年龄与**当前库**表级年龄。
- **仅限本机 Unix 套接字**：`space`、`status` 磁盘检查、`check` 磁盘域以及 `ha cluster` 读取本机 `repmgr.conf` 均仅在 Unix 套接字下执行（`localhost`/`127.0.0.1`/`::1` 走 TCP，视为远程连接）。
- **repmgr 元数据库**：`ha cluster` 默认自动连接 `esrep`，仅在 CLI 显式传入 `-d` 时覆盖。
- **累计统计与短窗采样**：`sql` 按 `(dbid, userid, queryid)` 独立排序 `sys_stat_statements` 累计统计，不是慢查询日志；`status sample` 在短时有界窗口内采样全实例分库增量、WAL 速率（主库生成、备库回放）与等待分布。

连接参数优先级与退出码（`0` OK、`1` WARN、`2` FAIL、`3` UNKNOWN、`64` 用法错误、`69` 连接失败）见[连接与认证]({{< relref "/docs/connection" >}})与[读懂结果]({{< relref "/docs/get-started/reading-results" >}})。

## 兼容迁移表（21 条隐藏旧路径） {#compatibility-migrations}

早期版本的扁平路由仍保留为隐藏兼容路径以兼容既有脚本，但不再出现在 `--help` 中。新脚本与排障手册请统一使用下方规范命令。

| # | 隐藏旧路径 | 规范命令 | 说明与语义差异 |
|---|---|---|---|
| 1 | `server summary` | `kbdiag server` | 同一操作 ID（`inst.summary`）。 |
| 2 | `profile` | `kbdiag status sample` | 同一操作 ID（`profile`）与 `--duration` 参数。 |
| 3 | `progress` | `kbdiag session progress` | 同一操作 ID（`progress`）。 |
| 4 | `vacuum` | `kbdiag maint vacuum` | 同一操作 ID（`vacuum`）与 `--schema`/`--all-schemas`/`--limit` 参数。 |
| 5 | `freeze` | `kbdiag maint freeze` | 同一操作 ID（`freeze`）与 `--schema`/`--all-schemas`/`--limit` 参数。 |
| 6 | `checkpoint` | `kbdiag wal checkpoint` | 同一操作 ID（`checkpoint`）。 |
| 7 | `repl` | `kbdiag ha repl` | 同一操作 ID（`repl`）。 |
| 8 | `slots [name]` | `kbdiag ha slots` | 同一操作 ID（`slots`）与可选槽名参数。 |
| 9 | `cluster` | `kbdiag ha cluster` | 同一操作 ID（`cluster`）与 `--events-limit` 参数。 |
| 10 | `inst` | `kbdiag server` | 同一操作 ID（`inst.summary`）。 |
| 11 | `inst summary` | `kbdiag server` | 同一操作 ID（`inst.summary`）。 |
| 12 | `inst params` | `kbdiag server params` | 同一操作 ID（`params`）与 `--name` 参数。 |
| 13 | `inst license` | `kbdiag server license` | 同一操作 ID（`license`）。 |
| 14 | `params` | `kbdiag server params` | 同一操作 ID（`params`）与 `--name` 参数。 |
| 15 | `license` | `kbdiag server license` | 同一操作 ID（`license`）。 |
| 16 | `top` | `kbdiag sql top` | 同一操作 ID（`top`）与 `--by`/`--limit`/`--sql-db`/`--sql-user` 参数。 |
| 17 | `top-objects` | `kbdiag object` / `kbdiag object table` / `kbdiag object index` | **并非完全等价**：保留独立操作 ID（`top-objects`），不支持 `--schema`/`--all-schemas`/`--exact-budget`，开启 `--exact` 时每张列表最多对 **50** 个估算候选执行精确测量（可能申请 `AccessShareLock`）。 |
| 18 | `seq` | `kbdiag object seq` | **接口较窄**：不支持位置参数 `[name]` 及 `--schema`/`--all-schemas`（仅支持 `--limit`），操作 ID 同为 `seq`。 |
| 19 | `archive` | `kbdiag wal archive` | 同一操作 ID（`archive`）。 |
| 20 | `waits` | `kbdiag session waits` | 同一操作 ID（`waits`）。 |
| 21 | `table <name>` | `kbdiag object table <name>` | **接口较窄**：必须传入位置参数 `<name>` 且仅支持 `--catalog-only`（无列表模式与 schema 过滤），操作 ID 同为 `table`。 |

## 可见别名（10 条） {#visible-aliases}

以下 10 条可见短别名可在对应规范路径上直接使用：

| 别名 | 规范命令路径 |
|---|---|
| `sessions` | `kbdiag session` |
| `locks` | `kbdiag lock` |
| `trx` | `kbdiag txn` |
| `obj` | `kbdiag object` |
| `tables` | `kbdiag object table` |
| `partitions` | `kbdiag object partition` |
| `part` | `kbdiag object partition` |
| `indexes` | `kbdiag object index` |
| `sequence` | `kbdiag object seq` |
| `replication` | `kbdiag ha repl` |
