---
title: "status：实例概况与短窗采样"
linkTitle: "status"
description: "查看实例版本、角色、复制、会话活跃度、授权、本机磁盘概况与有界短窗采样（status sample）。"
weight: 10
aliases: ["/docs/reference/profile/"]
---

## 用途定位 {#purpose}

`kbdiag status` 是接手任何 KingbaseES 实例时的首选命令，单次快速确认版本、主备角色、连接余量、复制状态、授权有效期与本机磁盘概况。`kbdiag status sample` 则在有界短窗（`1s`–`60s`）内采样分库增量、WAL 速率与等待事件分布。

## 常用命令 {#commands}

```bash
# 快速查看实例概况
kbdiag status

# 短窗负载采样（默认 10s）
kbdiag status sample

# 采样 30s（需同步调大 --total-timeout，建议至少 duration + 5s）
kbdiag --total-timeout 40s status sample --duration 30s

# 输出机器可读 JSON
kbdiag status --json
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag status` | — | — | 单次实例概况快照（`point` + `counter` 事实）。 |
| `kbdiag status sample` | `--duration` | `10s` | 有界采样窗口，范围 `1s`..`60s`（每秒 1 个 tick）。硬校验要求 `--total-timeout` 严格大于 `duration + 2s`（支持小数秒，例如 `60s` 须严格大于 `62s`，如 `62.5s` 或整数秒 `63s`）；报错提示建议预留 `duration + 5s`（如 `65s`）作为安全余量。 |

## 真实输出与字段解读 {#output}

```text
status WARN  primary  system@local:54321  db=kingbase  2026-09-26 18:28:09+08
WARN  sync candidates=0/1  synchronous_commit=remote_apply
WARN  oldest_xact=1h32m  state=idle in transaction  threshold=5m

KES V008R006C009B0014  database_mode=oracle  up=5d20h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data
connections  86/97 (max 100, reserved 3, incl self)
clients      80 (excl self)  active=21  idle-in-txn=3  idle=56
active_wait  no_wait=9  Lock=12  top=Lock:transactionid (10/12)
lock_wait    max=47s  source=sys_locks.waitstart
replication  downstreams=0  synchronous_standby_names=ANY 1 (node2)
data_disk    7% used  185 GB avail
wal_disk     58% used  42 GB avail
databases    5  total=382 MB

NEXT
  kbdiag ha repl
  kbdiag lock
```

- **`connections` 与 `clients` 区分**：`connections` 取自 `sys_stat_database` 的 `sum(numbackends)`（**包含** `kbdiag` 自身连接）；`clients` 统计 `sys_stat_activity` 中的客户端会话（**排除** `kbdiag` 自身）。
- **`lock_wait`**：KES V9 读取 `sys_locks.waitstart`；V8R6 上标记为 `not_applicable`。
- **`data_disk` / `wal_disk`**：按非 root 可用空间计算 `used / (used + avail) * 100`；若 `sys_wal` 与 `data_directory` 位于同一文件系统（同 `FSID`），`wal_disk` 标记为 `not_applicable`。
- **`databases`**：若 `--total-timeout` 剩余预算 `<= --timeout`，会跳过分库大小统计。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `inst.connections` | `FAIL` | 常规可用上限 `usable = max_connections - superuser_reserved_connections`（`usable > 0`），当 `connections >= usable` 触发。**没有**固定 80%/90% 警告线。 |
| `inst.disk` / `status.wal_disk` | `WARN` / `FAIL` | 按 `used / (used + avail)` 计算，使用率 `>= 90%` 判 `WARN`，`>= 95%` 判 `FAIL`。 |
| `inst.upstream` | `WARN` | 备库无 WAL receiver、`status != "streaming"`，或在 `streaming` 状态下同时满足 `wal_receiver_timeout_s > 0` 且 `last_msg_age_s > wal_receiver_timeout_s`（两值均有效；超时设为 `0` 时仍可为 `OK`）。 |
| `status.oldest_xact` | `WARN` | 最老可见客户端事务时长 `>= 300s`（`5m`）。 |
| 合并核心规则 | `WARN` / `FAIL` | 合并授权（`license.expiring`/`license.expired`）、复制（`repl.sync_short`/`repl.replay_paused`）、非活跃槽（`slot.inactive`）与归档（`archive.failing`/`archive.noop`）。 |
| `profile.deadlocks`（`status sample`） | `WARN` | 窗口内任意有效库增量出现 `deadlocks > 0`。 |
| `profile.temp_spill`（`status sample`） | `WARN` | 窗口内临时文件溢出总量 `>= 64 MiB` 或速率 `>= 10 MiB/s`。 |
| `profile.lock_waits`（`status sample`） | `WARN` | 至少 3 个采样点观测到锁等待且最大等待时长 `>= 10s`。 |

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] 采样一致性与连接边界
> - **远程 TCP / 回环连接**：`localhost`、`127.0.0.1`、`::1` 走 TCP（`location: "remote"`），本机 `data_disk` 与 `wal_disk` 会记为 `not_applicable`。
> - **`status sample --duration 60s`**：默认 `--total-timeout` 为 `30s`。硬校验要求 `--total-timeout` 严格大于 `--duration + 2s`（`--total-timeout` 支持小数秒，因此 `--duration >= 28s` 必须调大，例如 `60s` 须严格大于 `62s`，如 `62.5s` 或整数秒 `63s`）；报错文案给出的 `duration + 5s`（如 `65s`）是安全建议值而非硬下限。
> - **采样窗口异常降级**：窗口内发生主备角色切换、`stats_reset` 变化、计数回退、建库/删库、`track_counts=off`、`track_activities=off`、丢采样点或等待事件被权限遮蔽时，在无 `WARN` 时降级为 `UNKNOWN`。
> - **WAL 速率口径**：主库采样 WAL **生成速率**，备库采样 WAL **回放速率**。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag status` | `status` |
| `kbdiag status sample` | `profile` |

## 相关排查剧本 {#scenarios}

- [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})
- [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}})
- [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}})
