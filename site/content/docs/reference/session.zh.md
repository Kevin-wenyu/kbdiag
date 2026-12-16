---
title: "session：活跃会话、单 PID 详情与等待分布"
linkTitle: "session"
description: "查看活跃与阻塞会话、钻取单个 PID 的 SQL 与锁，或按等待事件聚合。"
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

从三个视角排查实例会话：`session`（总览与活跃/阻塞列表）、`session <pid>`（单会话完整 SQL、等待与持锁），以及 `session waits`（等待事件分布）。只读安全：绝不中止或取消会话。

## 用法

```bash
kbdiag session                   # 总览与活跃/事务中/持锁阻塞会话
kbdiag session --app order-svc   # 按应用筛选列表（默认不含普通 idle）
kbdiag session --all --wide      # 含 idle/后台进程，并展开客户端与 queryid
kbdiag session 91166             # 钻取单个 PID 的 SQL、等待与持锁状态
kbdiag session waits             # 按等待事件分布汇总当前会话
kbdiag session progress          # 查看正在运行的 VACUUM / CREATE INDEX / CLUSTER / CHECKPOINT 进度
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `--app`、`--session-user`、`--session-db` | 仅筛选展示行（顶部 `OVERVIEW` 与 JSON 仍覆盖全实例） |
| `--state`、`--wait-type`、`--min-xact-age` | 按会话状态（`active`/`idle`/`idle-in-txn`/`waiting`）、等待类型或事务时长筛选 |
| `--sort xact\|query`、`--limit N`、`--wide` | 控制排序字段、显示条数及扩展列输出 |

## 判定与输出解读

- **`WARN`（`exit=1`）**：`idle in transaction` 时长 `>= 300s`（`--idle-in-txn-warn`），或 `session <pid>` 等锁时长 `>= 10s`（`--lock-wait-warn`）。
- **`OK`（`exit=0`）**：可见会话均未超阈值。
- **`UNKNOWN`（`exit=3`）**：非监控账号看不到他人 SQL/等待时输出 `REDACTED` 与实际可见数量，绝不假报 `0` 活跃。
- **`session <pid>` / `session waits`**：`idle in transaction` 的最后 SQL 标记为 `LAST SQL` 并附阻塞者跳转命令；`session waits` 将后台与空闲 `walsender` 主循环与真实等待分离统计。

## 实测示例（KES V9 主库节选）

```text
session  WARN  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    2026-12-06T12:20:44Z)

OVERVIEW
--------
  connected   : 23 client sessions (not counting kbdiag), 1 walsender, 7 background
  states      : active=7, idle-in-txn=3, idle=13
  wait events : Lock=6, Client=3 (excl. idle Client/Activity)
  blocking    : 2 direct blockers -> 5 waiting sessions; 1 session waiting on 2PC
                (sessions verdict judges idle-in-txn only)

BLOCKING FOCUS
--------------
  PID 62626  flyway-migrate     active         (9m 28s) -> blocking 4 (62629,62631,62633,62634) [blocked by 62620]
  PID 62620  bi-export          idle in txn    (9m 28s) -> blocking 1 (62626)
  2PC: 1 session is directly blocked by prepared transaction(s) (run kbdiag txn)

ACTIVE & IN-TXN SESSIONS (10)
-----------------------------
  PID    APP              STATE        XACT    QUERY   STATE_AGE  WAIT                BLOCK
  -----  ---------------  -----------  ------  ------  ---------  ------------------  --------------------
  62620  bi-export        idle in txn  9m 28s  9m 28s  9m 28s     Client:ClientRead   blocking 1
    kbdiag_lab_bi/kbdiag_lab_shop | SELECT count(*) FROM orders WHERE id <= 100
  62626  flyway-migrate   active       9m 28s  9m 28s  9m 28s     Lock:relation       blocking 4; by 62620
    system/kbdiag_lab_shop | ALTER TABLE orders ADD COLUMN IF NOT EXISTS kbdiag_lab_col int
  ...
```

## 关联命令

- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — 展开完整阻塞树与排队 DDL 前驱链
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — 排查未提交长事务与孤立两阶段提交（`2PC`）
- [`kbdiag sql`]({{< relref "/docs/reference/sql" >}}) — 将 `session --wide` 中的 `queryid` 关联到累计开销画像
