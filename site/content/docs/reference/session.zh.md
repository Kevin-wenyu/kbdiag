---
title: "session：活跃会话、单 PID 详情与等待分布"
linkTitle: "session"
description: "查看活跃与阻塞会话、钻取单个 PID 的 SQL 与锁，或按等待事件聚合。"
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

## 用途定位 {#purpose}

`kbdiag session` 用于列出全实例活跃与事务中会话，或钻取单个 PID 的完整 SQL、持锁与阻塞关系；`kbdiag session waits` 汇总当前客户端等待事件分布；`kbdiag session progress` 查看正在运行的 `VACUUM`、`CREATE INDEX`、`CLUSTER`/`VACUUM FULL` 与检查点进度。可见别名：`sessions`。

## 常用命令 {#commands}

```bash
# 查看活跃与事务中会话（默认视图）
kbdiag session

# 包含空闲会话、加宽列宽并取消命令行 SQL 截断
kbdiag session --all --wide --sql-len 0

# 按状态、等待类型、应用、库名、用户与事务时长筛选文本行
kbdiag session --state waiting --wait-type Lock --sort query --min-xact-age 5
kbdiag session --session-db test --session-user app_rw --app orders-api --limit 100

# 钻取单个 PID 并自定义锁等待告警阈值
kbdiag session <pid> --lock-wait-warn 5

# 汇总等待事件分布或查看维护操作实时进度
kbdiag session waits
kbdiag session progress
```

## 子命令与局部参数 {#flags}

`kbdiag session` 共提供 **13 个局部参数**；请注意区分列表模式与单 PID 模式（`session <pid>`）的生效范围及仅文本参数边界：

| 作用域路径 | 本地参数 | 默认值 | 生效范围 | 说明 |
|---|---|---|---|---|
| `kbdiag session` | `--all` | `false` | 列表、仅文本 | 文本输出包含 `idle` 空闲会话（默认仅展示活跃与事务中会话）。 |
| `kbdiag session` | `--app` | — | 列表、仅文本 | 按 `application_name` 筛选展示行。 |
| `kbdiag session` | `--idle-in-txn-warn` | `300` | 列表与单 PID、规则 | `idle in transaction` 持续秒数触发 `WARN` 的阈值（`>= 0`）。 |
| `kbdiag session` | `--limit` | `50` | 列表、文本与 JSON | 最多展示/返回行数（`0` 为不限制），绝不缩小规则判定范围。 |
| `kbdiag session` | `--lock-wait-warn` | `10` | 单 PID、规则 | 锁等待持续秒数触发 `WARN` 的阈值（`>= 0`）。 |
| `kbdiag session` | `--min-xact-age` | `0` | 列表、仅文本 | 仅展示事务持续时间 `>= N` 秒的会话（`>= 0`）。 |
| `kbdiag session` | `--session-db` | — | 列表、仅文本 | 按数据库名仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束。 |
| `kbdiag session` | `--session-user` | — | 列表、仅文本 | 按数据库用户仅筛选文本展示行；摘要、告警与 JSON 不受该筛选影响，JSON 返回行数仍受 `--limit` 约束。 |
| `kbdiag session` | `--sort` | `xact` | 列表、仅文本 | 按 `xact`（事务时长）或 `query`（当前/最近语句时长）排序展示行。 |
| `kbdiag session` | `--sql-len` | `auto` | 列表、仅文本 | SQL 最大展示宽度（默认 `auto` 自动适配终端；内部哨兵 `-1` 显式传入会被拒绝；`0` 不主动截断，仍受 `track_activity_query_size` 约束）。 |
| `kbdiag session` | `--state` | — | 列表、仅文本 | 按会话状态筛选：`active`、`idle`、`idle-in-txn` 或 `waiting`（含**所有**非空闲等待，不限于锁等待）。 |
| `kbdiag session` | `--wait-type` | — | 列表、仅文本 | 按 `wait_event_type` 筛选展示行（如 `Lock`、`LWLock`、`IO`、`Client`）。 |
| `kbdiag session` | `--wide` | `false` | 列表、仅文本 | 加宽表格列，减少应用名、来源与 SQL 折叠。 |
| `kbdiag session waits` | — | — | 实例级 | 汇总当前所有活跃/等待客户端的等待事件分布。 |
| `kbdiag session progress` | — | — | 实例级 | 查看 `VACUUM`、`CREATE INDEX`、`CLUSTER`/`VACUUM FULL` 与检查点实时进度。 |

## 真实输出与字段解读 {#output}

```text
session WARN  primary  system@local  2026-09-23 21:40:05+08
WARN  session 236201 has been idle in transaction for 1830s
clients      2 (excl self)  active=1  idle-in-txn=1  idle=0
active_wait  no_wait=1

ACTIVE & IN-TXN SESSIONS (2)
  PID     APP                  STATE        XACT     QUERY    STATE_AGE  WAIT               BLOCK
  236201  kbdiag_inj_idle_txn  idle in txn  30m 30s  30m 30s  30m 30s    Client:ClientRead  -
    system@local/test | select txid_current();
  236188  ksql                 active       0s       0s       0s         -                  -
    system@192.168.105.1/test | select * from orders where id = 42

TOP SOURCES (2 GROUPS)
  COUNT  ACT  TXN  USER    DB    APP                  CLIENT
  1      1    0    system  test  ksql                 192.168.105.1
  1      0    1    system  test  kbdiag_inj_idle_txn  local

NEXT
  kbdiag session 236201
```

- **`clients ... (excl self)`**：已排除 `kbdiag` 自身诊断连接。
- **`no_wait`**：采样瞬间未观察到等待事件，不能直接等同于 CPU 打满。
- **`TOP SOURCES`**：按 `(user, db, app, client)` 聚合客户端连接来源，便于快速定位连接泄漏或突增源。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `session.idle_in_txn` | `WARN` | 会话处于 `idle in transaction` 或 `idle in transaction (aborted)` 且持续时长 `>= --idle-in-txn-warn`（默认 `300s`）。 |
| `lock.waiting`（`session <pid>`） | `WARN` | 目标 PID（或等待它的会话）存在未授予锁等待且时长 `>= --lock-wait-warn`（默认 `10s`）。 |
| `session waits` | 纯展示 | 无阈值告警；`track_activities=off`、客户端行被权限遮蔽或等待探针失败时判 `UNKNOWN`。 |
| `session progress` | 纯展示 | 无阈值告警；由两个进度探针（`progress.list`、`progress.checkpoint`）采集状态与阶段字段遮蔽决定——两探针成功、无遮蔽且返回零行时可为 `OK`，不与 `track_activities=off` 直接等同。 |

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] `--json`、阻塞探测预算与权限边界
> - **`--json` 与文本筛选参数**：同时传 `--json` 和仅文本参数（`--all`/`--state`/`--app`/`--session-db`/`--session-user`/`--wait-type`/`--min-xact-age`/`--sort`/`--wide`/`--sql-len`）时，会向 stderr 提示忽略这些筛选；但 JSON 返回行数仍受 `--limit` 约束（需全量请传 `--limit 0`）。
> - **`--state=waiting` 口径**：匹配**全部**带 `wait_event_type` 的非空闲会话（含 `LWLock`、`IO`、`IPC`、`Lock` 等），不仅限于锁等待。
> - **`--sql-len` 边界**：默认 `auto`（内部 `-1`），显式传 `--sql-len=-1` 返回退出码 `64`；`--sql-len=0` 关闭命令行截断，但仍受数据库参数 `track_activity_query_size` 限制。
> - **阻塞源探测预算**：`sys_blocking_pids()` 上限为 **50** 个独立锁等待 PID。
> - **目标 PID 不存在**：`session <pid>` 查不到该 PID（可能已退出）时判 **`UNKNOWN`** 并在 stderr 提示。
> - **权限与 `track_activities` 区分**：在 `session`、`session <pid>` 与 `session waits` 上，非 `sys_monitor` 账号查看他人会话会出现 `<insufficient privilege>`（记入 `redacted[]`），`track_activities=off` 同样会产生覆盖缺口；此类缺口仅在**无已确认告警**时将顶层降级为 `UNKNOWN`——若已确认存在 `WARN`（例如可见的超时空闲事务或锁等待；单 PID 钻取同时合并锁等待判定），顶层仍保留 `WARN`。而在 `session progress` 上，`UNKNOWN` 取决于两个进度探针是否失败/跳过以及阶段字段是否被遮蔽（两探针成功、无遮蔽且零行时仍判 `OK`）。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag session` | `sessions` |
| `kbdiag session <pid>` | `session` |
| `kbdiag session waits` | `waits` |
| `kbdiag session progress` | `progress` |

## 相关排查剧本 {#scenarios}

- [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})
- [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}})
- [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
