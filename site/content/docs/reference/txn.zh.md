---
title: "txn：长事务、2PC 与最老视界诊断"
linkTitle: "txn"
description: "排查长事务、未完成的两阶段提交（2PC）与最老 xmin/xid 视界持有者。"
weight: 50
---

## 用途定位 {#purpose}

`kbdiag txn` 用于排查长时间未提交的事务、滞留的两阶段提交预备事务（2PC），以及拖住 `VACUUM` 清理地平线的最老 `xid`/`xmin` 视界持有者。可见别名：`trx`。

## 常用命令 {#commands}

```bash
# 查看长事务、2PC 与最老视界总览
kbdiag txn

# 调整告警阈值与展示条数
kbdiag txn --xact-warn 60 --prepared-warn 300 --limit 100

# 按事务 ID（正 uint64）精准钻取
kbdiag txn --xid 6170

# 按两阶段提交 GID 精准钻取
kbdiag txn --gid order_2pc_42
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag txn` | `--gid` | — | 按精确 GID 钻取单个 2PC 预备事务（非空字符串；与 `--xid` 互斥）。 |
| `kbdiag txn` | `--xid` | — | 按事务 ID 钻取（正 `uint64`；与 `--gid` 互斥）。 |
| `kbdiag txn` | `--limit` | `50` | 最多展示长事务 / 2PC 行数（`0` 为不限制），不缩小规则判定范围。 |
| `kbdiag txn` | `--prepared-warn` | `900` | 两阶段预备事务存续秒数触发 `WARN` 的阈值（`>= 0`）。 |
| `kbdiag txn` | `--xact-warn` | `300` | 开放事务持续秒数触发 `WARN` 的阈值（`>= 0`）。 |

## 真实输出与字段解读 {#output}

```text
txn WARN  primary  system@local  2026-09-26 19:41:17+08
WARN  session 801150 has had a transaction open for 16s, now idle in transaction
WARN  session 801314 has had a transaction open for 14s, now active
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6170 user_table=6170 catalog=-
  xid=6170 owner PID 801150
  xid=6170 snapshot_reference PID 801314
  Candidates do not prove tuple retention.

OPEN TRANSACTIONS
  PID 801150  idle in transaction  xact=16s
    xid=6170 xmin=-  system@local/test app=kbdiag_inj_idle_txn
    sql : select txid_current() as kbdiag_last, pg_sleep(1);
  PID 801314  active  xact=14s
    xid=- xmin=6170  system@local/test app=kbdiag_inj_long_query
    sql : select pg_sleep(3600);

NEXT
  kbdiag session 801150
  kbdiag session 801314
```

- **持有者与视界引用严格区分**：`owner` 指真正拥有该事务的会话（`backend_xid`）或 2PC（`sys_prepared_xacts.transaction`/`gid`）；`horizon_reference`（`snapshot_reference`）涵盖 `backend_xmin`、复制槽 `xmin`/`catalog_xmin` 与备库反馈 `txn.feedback.backend_xmin`——即使不拥有 XID，同样能拖住死元组清理视界。
- **视界缺口诚实提示**：若 `prepared`、`slots`、`repl_feedback` 或 `sessions` 任一来源缺测或被遮蔽，均明确标出 `(older horizon holder may exist)`。

## 判定规则与阈值 {#rules}

### 总览模式（未传 `--xid` / `--gid`）

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `txn.long` | `WARN` | 开放会话事务持续时长 `>= --xact-warn`（默认 `300s`）。 |
| `txn.prepared` | `WARN` | 2PC 预备事务存续时长 `>= --prepared-warn`（默认 `900s`）。 |
| `slot.inactive` | `WARN` | 主库存在非活跃复制槽（常拖住 `xmin`/`catalog_xmin`）。 |

### 目标钻取模式（传 `--xid` 或 `--gid`）

- **命中 `owner`**：评估 `txn.long`、`txn.prepared` 与明确锁等待（`lock.waiting`）；当目标匹配到预备事务、某个等待者的阻塞者集合包含 `0`（2PC），且当前存在多个预备事务导致无法确定具体是哪一个阻塞了该等待者时，额外提示 `txn.prepared_blocker_ambiguous` 并在无 `WARN` 时降级 `UNKNOWN`。
- **命中 `horizon_reference`**：报告 `txn.horizon_reference`（若关联非活跃复制槽同时报 `slot.inactive` `WARN`），不误判为事务所有者。
- **未命中（`none`）**：输出 `txn.not_found` 并判 **`UNKNOWN`**。

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] 主备 2PC 可见性、XID 位宽与视界语义
> - **2PC 须回主库核实**：备库 `sys_prepared_xacts` 查不到主库发起的 2PC；在备库执行 `kbdiag txn --gid <gid>` 会报 `txn.gid_standby_na` 并判 **`UNKNOWN`**，请切回主库核查。
> - **备库视界覆盖**：备库无法观测主库 `slots` 与 `repl_feedback`，总览模式视界覆盖固定降级为 **`UNKNOWN`**。
> - **V8 32 位与 V9 64 位 XID**：V8R6 按 32 位回绕比较，V9 按 64 位 `uint64` 比较，均自动兼容。
> - **参数互斥与边界**：`--xid`（正 `uint64`）与 `--gid`（非空）互斥；传入 `--xid=0` 或空值返回退出码 `64`。
> - **非超管可见性**：无 `sys_monitor` 时他人会话 `query` 显示 `<insufficient privilege>`，但 `backend_xid`/`backend_xmin` 仍可读；遮蔽行在无 `WARN` 时降级 `UNKNOWN`。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag txn` | `txn` |

## 相关排查剧本 {#scenarios}

- [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})
- [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}})
