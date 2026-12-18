---
title: "lock：锁阻塞链与 DDL 队列诊断"
linkTitle: "lock"
description: "查看锁等待、阻塞树与 DDL 队列前置者。"
weight: 40
aliases: ["/docs/reference/locks/"]
---

## 用途定位 {#purpose}

`kbdiag lock` 沿锁等待链追溯根持锁者，并专门识别排队中的 DDL（如 `ALTER TABLE`、`LOCK TABLE`）如何挡住后续读写请求造成级联堆积。可见别名：`locks`。

## 常用命令 {#commands}

```bash
# 查看根阻塞者与锁等待摘要
kbdiag lock

# 展开完整多层阻塞树
kbdiag lock --tree

# 按表过滤或聚焦单个等待/阻塞 PID
kbdiag lock --table public.orders --limit 100
kbdiag lock <pid> --lock-wait-warn 5
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag lock` | `--limit` | `50` | 最多展示锁等待行数（`0` 为不限制），不缩小规则判定与根阻塞者识别范围。 |
| `kbdiag lock` | `--lock-wait-warn` | `10` | 锁等待持续秒数触发 `WARN` 的阈值（`>= 0`）。 |
| `kbdiag lock` | `--table` | — | 仅展示指定表上的锁等待（如 `public.orders`）。 |
| `kbdiag lock` | `--tree` | `false` | 展开完整多层阻塞链，而非仅展示直接阻塞关系。 |

可选位置参数 `[pid]`（正 `int32`）：传入时会优先保留该 PID 及其直接关联的阻塞/等待行，避免高并发下被预算截断。

## 真实输出与字段解读 {#output}

```text
lock WARN  primary  system@local  2026-09-26 19:40:48+08
WARN  PID 100  state=idle in transaction  xact=3m3s  holds AccessExclusiveLock on public.orders  blocks=3  longest 2m
WARN  DDL queue pileup: PID 101 waiting AccessExclusiveLock on public.orders blocks 2 downstream sessions
UNKNOWN  wait_time: 1 waiting row masked (insufficient_privilege)
SUMMARY  5 waiting sessions  5 lock requests  2 root blockers  1 unprobed

ROOT BLOCKERS
  PID 100  state=idle in transaction  xact=3m3s  alice@10.0.0.8  app=订单服务  blocks=3
    holds  public.orders (AccessExclusiveLock)
    sql    LOCK TABLE public.orders IN ACCESS EXCLUSIVE MODE
    +- PID 101 [DDL queue predecessor]  AccessExclusiveLock on public.orders  waited 2m
    +- PID 102  AccessShareLock on public.orders  waited <=30s (est.) (also blocked by PID 101)
    +- PID 103  AccessShareLock on public.orders  waited ? (masked) (also blocked by PID 101)
  PID 2PC  blocks=1
    holds  public.长表名 (ShareLock)

  ... 2 more waiters (--limit 0)

NEXT
  kbdiag session 100
  kbdiag txn
  kbdiag lock --tree
```

- **`[DDL queue predecessor]`**：标出正在排队等重锁（如 `AccessExclusiveLock`）且顺带挡住下游 `AccessShareLock` 查询的 DDL 会话，提醒先解决根持锁者而非盲目杀下游读会话。
- **`PID 2PC`**：`sys_blocking_pids()` 返回 `0`，表明阻塞源是未决的两阶段提交预备事务，应立即用 `kbdiag txn` 定位 GID。
- **`<=Ns (est.)`**：KES V8R6 缺少 `sys_locks.waitstart`，以 `sys_stat_activity.state_change` 估算等待上界。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `lock.waiting` | `WARN` | 存在未授予锁请求且等待时长 `>= --lock-wait-warn`（默认 `10s`）。 |
| 预算溢出 / 权限遮蔽 | `UNKNOWN` | 锁行数超过 `5000`、等待 PID 超过 `50`、等待时长被权限遮蔽或查询超时时触发（绝不掩盖已确认的 `WARN`）。 |

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] 双重采集预算、跨库 OID 与 V8R6 口径
> - **双重采集预算**：`kbdiag lock` 严格执行 **`5000` 条锁行上限**（`LIMIT 5001` 哨兵）与 **`50` 个等待 PID 阻塞图上限**（`LIMIT 51` 哨兵）。任一预算溢出都会标记覆盖不完整并降级为 `UNKNOWN`，绝不假装链路完整。
> - **跨库 OID 防误解析**：`sys_locks` 是实例级视图，但 `kbdiag` **仅**在 `l.database = 0`（共享对象）或 `l.database = current_database()` 时关联 `sys_class`；其他库的锁对象统一显示为 `<datname>.<oid>`，绝不按当前库同名或同 OID 误译。
> - **V8R6 与 V9 差异**：V9 使用精确 `sys_locks.waitstart`；V8R6 退化为 `state_change` 估算（`<=Ns (est.)`）。
> - **权限遮蔽**：非 `sys_monitor` 账号可能看到 `? (masked)`，无 `WARN` 时降级为 `UNKNOWN`。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag lock` | `locks` |

## 相关排查剧本 {#scenarios}

- [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})
- [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}})
