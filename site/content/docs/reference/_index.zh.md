---
title: "命令手册"
description: "按运维场景分组的 12 个诊断命令。"
weight: 10
---

`kbdiag` 提供 **12** 个顶层命令，按排障工作流分为六组（与 `kbdiag --help` 一致）。旧版本扁平命令路径仍作为隐藏兼容别名保留；完整参数列表见[命令与参数速查]({{< relref "/docs/cli-reference" >}})。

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

## 连接参数与退出码

使用 `-h`/`--host`、`-p`、`-d`、`-U`、`-W`/`--password` 和 `--sslmode` 指定目标实例（优先级：显式参数 > `KINGBASE_*` > `PG*` > 默认值；密码来自 `-W`、`KINGBASE_PASSWORD`、`PGPASSWORD` 或 `~/.pgpass`），查看帮助请用 `--help`。`--json` 输出结构化 JSON 结果。

退出码：`0` OK、`1` WARN、`2` FAIL、`3` UNKNOWN、`64` 用法错误、`69` 连接失败。
