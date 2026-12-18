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
| `--app`、`--session-user`、`--session-db` | 仅筛选展示行（顶部汇总 与 JSON 仍覆盖全实例） |
| `--state`、`--wait-type`、`--min-xact-age` | 按会话状态（`active`/`idle`/`idle-in-txn`/`waiting`）、等待类型或事务时长筛选 |
| `--sort xact\|query`、`--limit N`、`--wide` | 控制排序字段、显示条数及扩展列输出 |

## 判定与输出解读

- **`WARN`（`exit=1`）**：`idle in transaction` 时长 `>= 300s`（`--idle-in-txn-warn`），或 `session <pid>` 等锁时长 `>= 10s`（`--lock-wait-warn`）。
- **`OK`（`exit=0`）**：可见会话均未超阈值。
- **`UNKNOWN`（`exit=3`）**：非监控账号看不到他人 SQL/等待时在顶部说明原因，仅统计可见的活动。
- **`session <pid>` / `session waits`**：`idle in transaction` 的最后 SQL 标记为 `LAST SQL` 并附阻塞者跳转命令；`session waits` 将后台与空闲 `walsender` 主循环与真实等待分离统计。

`clients` 排除诊断连接。`active_wait` 按原生等待事件统计活跃客户端，`no_wait` 表示采样时未观察到等待。SQL 前的 `user@client/db` 标识来源，本地连接显示 `local`。`BLOCK` 中 `by` 指向阻塞者，`blocking` 表示直接影响的会话数，`?` 仅用于阻塞关系未知的锁等待，`-` 表示未观察到阻塞关系。

`session <pid>` 在 `BLOCKING` 和 `WAITING FOR` 中显示可见的对方应用、身份及 SQL，受限字段显示 `?`。只有非空 `waitstart` 给出精确时长，`<=16s (est.)` 是按 `state_change` 估算的上界。

`session <pid>` 仅对可见且已跟踪的有符号 64 位查询 ID 推荐 `sql show --id`。空闲事务只有自身持有 `backend_xid` 时才推荐 `txn --xid`，快照 `backend_xmin` 无法确定持有者。根阻塞者可沿 `lock --tree` 下钻。

## 示例（测试夹具，`--idle-in-txn-warn 1`）

回归测试夹具 `internal/scenario/testdata/sessions_primary_injected.txt.golden`

```text
session WARN  primary  system@local  2026-09-26 19:26:45+08
WARN  session 795860 has been idle in transaction for 1s
clients      5 (excl self)  active=1  idle-in-txn=1  idle=3
active_wait  no_wait=0  Timeout:PgSleep=1
other        walsenders=1  background=7

ACTIVE & IN-TXN SESSIONS (2)
  PID     APP                    STATE        XACT  QUERY  STATE_AGE  WAIT               BLOCK
  795860  kbdiag_inj_idle_txn    idle in txn  3s    2s     1s         Client:ClientRead  -
    system@local/test | select txid_current() as kbdiag_last, pg_sleep(1);
  795975  kbdiag_inj_long_query  active       0s    0s     0s         Timeout:PgSleep    -
    system@local/test | select pg_sleep(3600);

TOP SOURCES (4 GROUPS)
  COUNT  ACT  TXN  USER    DB     APP                    CLIENT
  2      0    0    esrep   esrep  internal_rwcmgr        192.168.105.10
  1      1    0    system  test   kbdiag_inj_long_query  local
  1      0    1    system  test   kbdiag_inj_idle_txn    local
  1      0    0    esrep   esrep  internal_rwcmgr        192.168.105.11

NEXT
  kbdiag session 795860
```

## 关联命令

- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — 展开完整阻塞树与排队 DDL 前驱链
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — 排查未提交长事务与孤立两阶段提交（`2PC`）
- [`kbdiag sql`]({{< relref "/docs/reference/sql" >}}) — 将 `session --wide` 中的 `queryid` 关联到累计开销画像
