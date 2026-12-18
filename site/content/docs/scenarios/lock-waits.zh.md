---
title: "锁等待与阻塞链"
description: "沿阻塞链定位持锁源头、排队 DDL 前驱、会话明细与两阶段提交（2PC）持锁者，全程只读不误杀。"
weight: 10
---

当业务查询卡在表锁或行锁、DDL 排队挡住后续冲突请求、`kbdiag status` 展示出锁等待压力或覆盖度缺口，或 `kbdiag check` 触发锁等待告警规则时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：`kbdiag session waits` 中 `Lock` 等待飙升、接口超时、`ALTER TABLE` / `TRUNCATE` / `CREATE INDEX` 排队挡住后续冲突请求。
- **只读护栏**：所有诊断会话均强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`，并受 `--timeout`（默认 `10s`）与 `--total-timeout`（默认 `30s`）约束。
- **权限与版本边界**：
  - 不具备 `sys_monitor`（或超管）权限时，其他用户 SQL 会被遮蔽（`<insufficient privilege>`）。在缺少 `sys_locks.waitstart` 的内核（KES V8R6）上，等锁时长靠 `state_change` 推算，若 `query` 被遮蔽或 `track_activities=off` 会一并遮蔽，仅在无已确认 `WARN`/`FAIL` 时将顶层结论降级为 `UNKNOWN`；在 KES V9R2 上即使 SQL 脱敏，只要 `waitstart` 可见仍可算出等锁时长。
  - 两阶段提交（`2PC`）仅存在于**主库**的 `sys_prepared_xacts`；若阻塞树出现 `PID 2PC`（`0`），须回主库核实。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag lock --tree"] --> B{"根持锁源头类型？"}
  B -- "普通后端 PID" --> C["步骤 2：kbdiag session 12345"]
  B -- "PID 2PC (0)" --> D["步骤 3：主库运行 kbdiag txn"]
  C --> E{"idle in transaction 还是活跃查询？"}
  E -- "长事务 / 拖住清理视界" --> D
  E -- "活跃 SQL 或排队 DDL" --> F["步骤 4：核对业务归属与人工处置"]
  D --> F
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 拉出完整阻塞树

先运行 `kbdiag lock --tree` 看清完整层级，避免盯着中间等待者排查。排队中的 DDL（如申请 `AccessExclusiveLock`）即使尚未拿到目标锁，也可能作为冲突队列中的关键前驱挡住后面排队的新请求。

```bash
kbdiag lock --tree
kbdiag lock <pid>
kbdiag lock --table public.orders
```

- `kbdiag lock <pid>` 与 `kbdiag lock --table public.orders` 只过滤**展示**的锁链，`GLOBAL FINDINGS` 仍按已采集的全量锁快照判定。
- `kbdiag lock` 设有双重采集预算：最多采集 `5000` 条锁记录，并对最多 `50` 个等待 PID 追查阻塞边。任一预算溢出时，若无已确认 `WARN`，顶层结论降级为 `UNKNOWN`。
- 集群级 `sys_locks` 中的跨库锁 OID 绝不会误按当前库同名表解析。

### 钻取根持锁会话

对阻塞链源头执行 `kbdiag session <pid>`。两次命令之间现场快照可能已变化，需结合状态、事务时长与等待事件共同判断。

```bash
kbdiag session <pid>
```

- 对于 `idle in transaction` 会话，`kbdiag session <pid>` 会将上一条执行语句标为 `LAST SQL`。请注意：`idle in transaction` 只说明事务尚未提交或回滚，必须结合锁树确认它确实持有冲突锁。
- 重点核对 `wait_event`、事务持续时长、已持锁/等待锁模式以及 `application_name`，定位对应的业务服务。
- 若遇到权限遮蔽（`redacted[]`）或 `track_activities=off`，仅在不存在已确认 `WARN`（如可见的超时空闲事务或锁等待）时才会降级为 `UNKNOWN`。

### 核实 2PC 与事务视界持有人

若阻塞树显示 `PID 2PC`（`0`），或根源是长事务拖住清理视界，使用 `kbdiag txn` 核对长事务与预备事务。

```bash
kbdiag txn
kbdiag txn --xid 12345
kbdiag txn --gid prep_order_01
```

- `--xid`（正 `uint64`）与 `--gid`（非空字符串）互斥，不可同传。
- 排查 `2PC` 必须在**主库**执行：备库 `sys_prepared_xacts` 查不到主库预备事务，在备库传 `--gid` 会返回 `UNKNOWN`。
- 若出现 `txn.prepared_blocker_ambiguous`，表示目标匹配到了预备事务、存在等待者的阻塞集合包含 `0`（`2PC`），且当前有多个预备事务并存，因此无法唯一断定是哪一个 GID 挡住了该等待者。

### 处置前二次复核

通知业务或人工处置前，再跑一次 `kbdiag lock --tree` 确认阻塞是否仍在、根 PID 是否已切换。

```bash
kbdiag lock --tree --lock-wait-warn 5
```

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：`kbdiag` 绝不自动杀会话
> `kbdiag` 从不执行 `pg_cancel_backend()`、`pg_terminate_backend()` 或 `ROLLBACK PREPARED`。
> - 取消查询（`pg_cancel_backend`）或终止会话（`pg_terminate_backend`）必须在**发现该会话的原节点**重新核实 PID、用户、当前 SQL 与事务身份后人工执行——**严禁**把备库 PID 拿到主库执行，防止误杀主库无关会话。
> - 仅两阶段提交（`COMMIT PREPARED` / `ROLLBACK PREPARED`）需回到**主库**核实并处置。

| 现场情况 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 根源是正在跑的慢查询 | 在**原节点**复跑 `kbdiag session <pid>` 重新核实 PID、用户、耗时与当前 SQL | 与业务确认后，在**原节点**优先尝试取消当前查询（`pg_cancel_backend`），确有必要再断开会话（`pg_terminate_backend`） |
| 根源是 `idle in transaction` | 在**原节点**用 `kbdiag session <pid>` 与 `kbdiag txn` 核实持续时间、事务身份与持锁 | 优先让应用侧提交/回滚；确认为孤儿连接且评估完回滚代价后，在**原节点**复核 PID/用户/事务身份再手动断开 |
| 排队 DDL 成为冲突队列关键前驱 | 用 `kbdiag lock --tree` 确认该 DDL 确为冲突队列中的关键前驱并核对下游等待者 | 经业务确认后再在**原节点**考虑取消该排队 DDL；取消后重跑 `kbdiag lock --tree` 核对是否仍有剩余阻塞者，再择机配合显式 `lock_timeout` 重跑 DDL |
| 孤儿两阶段提交（`PID 2PC`） | 在**主库**用 `kbdiag txn` 核对 GID、时长与归属 | 先与分布式事务协调器（XA/DTM）核对状态，再在**主库**手动执行 `COMMIT PREPARED` 或 `ROLLBACK PREPARED` |

## 相关命令手册 {#related}

- [lock — 锁阻塞链与等锁诊断]({{< relref "/docs/reference/lock" >}})
- [session — 活跃会话、等待事件与单 PID 钻取]({{< relref "/docs/reference/session" >}})
- [txn — 长事务、2PC 与清理视界]({{< relref "/docs/reference/txn" >}})
- [status — 实例状态总览]({{< relref "/docs/reference/status" >}})
