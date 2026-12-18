---
title: "命令手册"
description: "按运维场景分组的 12 个诊断命令。"
weight: 10
---

按任务选择 12 个命令之一。完整参数和别名见[命令与参数速查]({{< relref "/docs/cli-reference" >}})。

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

## 连接参数与退出码

使用 `-h`/`--host`、`-p`、`-d`、`-U`、`-W`/`--password` 和 `--sslmode` 指定目标实例（优先级：显式参数 > `KINGBASE_*` > `PG*` > 默认值；密码来自 `-W`、`KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass`），查看帮助请用 `--help`。`--json` 输出结构化 JSON 结果。

退出码：`0` OK、`1` WARN、`2` FAIL、`3` UNKNOWN、`64` 用法错误、`69` 连接失败。
