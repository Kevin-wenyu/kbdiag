---
title: "连接打满与会话排查"
description: "按真实连接耗尽阈值定位连接池打满、idle in transaction 泄漏、长事务与连接参数瓶颈，全程只读不误断。"
weight: 60
---

当业务报 `too many clients already`、连接数逼近上限，或 `idle in transaction` 与长事务持续堆积时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：应用建连失败、`kbdiag status` 报 `inst.connections`（`FAIL`）、`idle in transaction` 或等待会话激增、连接池吞吐骤降。
- **连接耗尽判定公式**：`kbdiag status` 仅在可用上限 `max_connections - superuser_reserved_connections > 0` 且 `connections >= max_connections - superuser_reserved_connections` 时触发 `inst.connections`（`FAIL`，退出码 `2`），**不存在**固定的 80% / 90% 告警线。注意 `connections` 计入 `kbdiag` 自身连接，而 `clients` 排除自身。
- **预留连接位提示**：普通业务账号已被拒连时，可在数据库本机以超管经 Unix 套接字（`/tmp/.s.KINGBASE.<port>`）接入，占用 `superuser_reserved_connections` 预留位完成只读诊断。
- **权限与筛选边界**：
  - 普通 `kbdiag session` 列表模式仅判定 `idle in transaction` 告警，**不判定**锁等待 `WARN`（`--state=waiting`、`--wait-type` 等仅用于筛选展示明细；单 PID 钻取 `kbdiag session <pid>` 才会合并锁等待判定）。
  - 权限遮蔽（`redacted[]`）或 `track_activities = off` 形成覆盖缺口，**仅在无已确认 `WARN` 时**降级为 `UNKNOWN`；若已确认存在可见的超时空闲事务告警（或在 `session <pid>` 中确认锁等待告警），顶层仍保留 `WARN`。
  - `kbdiag session` 的文本筛选参数（`--all`、`--state`、`--session-user`、`--session-db`、`--app`、`--wait-type`、`--min-xact-age`）仅筛选文本展示行；摘要计数、告警与 `--json` 不受这些文本筛选影响（`--json` 仍受 `--limit` 约束）。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag status"] --> B["步骤 2：kbdiag session 与 session waits"]
  B --> C{"会话堆积主导模式？"}
  C -- "idle in transaction 激增" --> D["步骤 3a：session --state=idle-in-txn 与 kbdiag txn"]
  C -- "大量会话卡在等待" --> E["步骤 3b：session --state=waiting 与 kbdiag lock --tree"]
  C -- "大量 idle 连接占满配额" --> F["步骤 3c：kbdiag server params --name max_connections"]
  D --> G["步骤 4：与业务方核对后再决定人工处置"]
  E --> G
  F --> G
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 核实连接余量与节点角色

先用 `kbdiag status` 对照 `connections`（含自身）与 `clients`（不含自身）距 `max_connections - superuser_reserved_connections` 的余量。

```bash
kbdiag status
kbdiag session waits
```

- 逼近 `max_connections - superuser_reserved_connections` 表示存在连接耗尽风险；只有当 `connections` **达到或超过** `max_connections - superuser_reserved_connections`（且可用上限 `> 0`）时，才会触发 `inst.connections`（`FAIL`，退出码 `2`）并拒绝普通业务账号新连接（此时即使超管预留位仍有余量，普通账号也无法新建连接）。

### 按状态、归属与时长切片会话

用 `kbdiag session` 先看 `TOP SOURCES` 聚合来源，再拆分活跃查询、`idle in transaction` 泄漏、等待态会话与空闲连接池明细。

```bash
kbdiag session --limit 30
kbdiag session --all --session-user=app_rw --limit 30
kbdiag session --state=idle-in-txn --min-xact-age 10
kbdiag session --state=waiting --limit 30
kbdiag session --app=order-api --sql-len 120
```

- 默认 `kbdiag session` 列表不展开 `idle` 行，但 `TOP SOURCES` 会汇总全部客户端连接来源；排查连接风暴时先看 `TOP SOURCES`，再配合 `--all` 与 `--session-user` / `--session-db` / `--app` 核对包含 `idle` 在内的逐行明细。
- 普通 `kbdiag session` 列表不判定锁等待 `WARN`；`--state=waiting` 仅用于筛选展示明细，且匹配**所有**非空闲等待状态（`Lock`、`LWLock`、`IO`、`Client` 等），不仅限于锁等待。
- `--sql-len` 默认为 `auto`（内部哨兵值 `-1`；显式传 `--sql-len=-1` 会被拒绝并返回退出码 `64`，传 `--sql-len=0` 则不主动限制输出宽度）。
- 若 `Lock` 等待占主导，直接转入 [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})。
- 对重点会话执行 `kbdiag session <pid>` 钻取单会话详情（单 PID 钻取同时合并锁等待 `WARN` 判定）。

### 交叉核对长事务与清理视界

未提交长事务不仅占着连接位，还可能持锁或拖住垃圾回收视界，用 `kbdiag txn` 一并核对。

```bash
kbdiag txn
kbdiag txn --xact-warn 300 --prepared-warn 60
```

- 备库查不到主库 `sys_prepared_xacts`；若涉及 `2PC` 请在主库核实。

### 核对连接与会话超时参数

通过 `sys_settings` 查看当前有效运行值、来源与 `pending_restart` 状态。

```bash
kbdiag server params --name max_connections
kbdiag server params --name superuser_reserved_connections
kbdiag server params --name idle_in_transaction_session_timeout
```

- `kbdiag server params --name <name>` 读取 `sys_settings`（有效运行值、来源、是否 `pending_restart`），不会直接输出配置文件中的待生效目标值；若存在 `pending_restart`，需由具备权限的 DBA 按 `NEXT` 建议进一步查询 `sys_file_settings` 核对配置文件目标值。
- 受限参数需超管或授予 `sys_read_all_settings` / `pg_read_all_settings` 角色读取；具名查询不可见参数时可能返回 `skipped`。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：`kbdiag` 绝不断开会话或改参数
> `kbdiag` 从不调用 `pg_terminate_backend()`、`pg_cancel_backend()` 或 `ALTER SYSTEM`。断开 `idle in transaction` 会话或调整需重启的 `max_connections` 必须经业务确认并走变更窗口手动执行。

| 发现模式 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 单个应用/用户泄漏 `idle in transaction` | 用 `kbdiag session <pid>` 与 `kbdiag txn` 确认 `application_name`、时长与 `LAST SQL` | 修复应用未提交/未回滚事务；按角色配置合理的 `idle_in_transaction_session_timeout`；经确认后再手动断开泄漏会话 |
| 应用连接池过大或未池化导致连接风暴 | 先看 `kbdiag session` 的 `TOP SOURCES`，再用 `kbdiag session --all` 配合 `--session-user`、`--session-db`、`--app` 核对含 `idle` 的逐行明细 | 优先收紧应用连接池上限或引入连接池（如 PgBouncer），避免盲目调高 `max_connections` |
| 大量连接因锁阻塞或慢 SQL 排队堆积 | 转向 `kbdiag lock --tree` 或 `kbdiag session waits` | 先解决底层锁/SQL 瓶颈；阻塞未解时提高 `max_connections` 只会放大争用 |
| 经容量评估确需扩容 `max_connections` | 用 `kbdiag server params --name max_connections` 核对当前值与待重启项 | 评估并发内存开销（`work_mem` × 并发）并在计划重启窗口变更（`postmaster` 参数需重启生效） |

## 相关命令手册 {#related}

- [status — 连接耗尽判定与实例总览]({{< relref "/docs/reference/status" >}})
- [session — 会话筛选、等待分布与单 PID 钻取]({{< relref "/docs/reference/session" >}})
- [txn — 长事务、2PC 与清理视界]({{< relref "/docs/reference/txn" >}})
- [lock — 锁阻塞链与等锁诊断]({{< relref "/docs/reference/lock" >}})
- [server — 参数核验与待重启配置]({{< relref "/docs/reference/server" >}})
