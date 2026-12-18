---
title: "ha：流复制、复制槽与 repmgr 集群"
linkTitle: "ha"
description: "查看高可用综合摘要、内核流复制延迟、复制槽 WAL 保留与 repmgr 集群拓扑。"
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

## 用途定位 {#purpose}

`kbdiag ha`（与 `kbdiag ha summary`）汇总流复制状态、复制槽、WAL/归档概况以及当前库可见的 `repmgr` 拓扑信息。下设 `ha repl`（别名 `replication`）、`ha slots [name]` 与 `ha cluster` 三个专项子命令。

## 常用命令 {#commands}

```bash
# 查看当前连接库的高可用综合摘要
kbdiag ha
kbdiag ha summary

# 查看内核流复制状态（主库下游 walsender / 备库上游 receiver 与回放状态）
kbdiag ha repl

# 列出所有复制槽，或钻取单个命名复制槽
kbdiag ha slots
kbdiag ha slots repmgr_slot_2

# 查看 repmgr 集群拓扑与近期事件（未显式传 -d 时默认优先尝试 esrep）
kbdiag ha cluster
kbdiag ha cluster --events-limit 10
kbdiag ha cluster -d esrep --events-limit 0
```

## 子命令与局部参数 {#flags}

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag ha` | — | — | 在当前连接库（`-d`）内汇总高可用、复制槽、WAL 与归档状态。 |
| `kbdiag ha summary` | — | — | 与 `kbdiag ha` 完全等价的显式摘要入口（操作 ID `ha.summary`）。 |
| `kbdiag ha repl` | — | — | 原生流复制连接、同步备库计数与备库回放暂停检测（别名 `replication`）。 |
| `kbdiag ha slots` | — | — | 列出全部复制槽，或按槽名钻取单个复制槽（`kbdiag ha slots <name>`）。 |
| `kbdiag ha cluster` | `--events-limit` | `5` | 最多展示 `repmgr.events` 条数（`>= 0`，`0` 表示展示全部已采事件，采集上限固定为 20 条）。 |

## 真实输出与字段解读 {#output}

```text
ha OK  primary  system@local  db=esrep  2026-09-27 21:23:05+08

CLUSTER
  nodes=2  active_primaries=1  local=node1 (primary)

REPLICATION
  synchronous_standby_names=ANY 1( node2)  synchronous_commit=remote_apply
  downstreams=1  synchronous_now=1  max_replay_lag_bytes=0 bytes

SLOTS
  count=1  inactive=0  largest_slot_span=0 bytes

WAL & ARCHIVE
  lsn=0/A9128C08  file=0000000300000000000000A9  current_tli=3
  sys_wal=179 files, 2688 MB  max_wal_size=1024 MB  wal_keep=8192 MB
  archive_mode=off  .ready=0

NEXT
  kbdiag ha cluster
  kbdiag ha repl
  kbdiag ha slots
  kbdiag wal
  kbdiag wal archive
```

- **默认查库差异**：`kbdiag ha` / `kbdiag ha summary` 仅查询**当前连接库**（`-d`，默认 `test`）；而 `kbdiag ha cluster` 在 CLI 未显式传 `-d`/`--dbname` 时默认优先尝试连接 **`esrep`**（`KINGBASE_DATABASE`/`PGDATABASE` 不会覆盖 `esrep`）。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `inst.upstream`（`ha repl`） | `WARN` | 备库无 WAL receiver、`status != "streaming"`，或在 `streaming` 状态下同时满足 `wal_receiver_timeout_s > 0` 且 `last_msg_age_s > wal_receiver_timeout_s`（两值均有效；超时设为 `0` 时仍可为 `OK`）。 |
| `repl.replay_paused`（`ha repl`） | `WARN` | 备库 `sys_is_wal_replay_paused()` 为 `true`。 |
| `repl.sync_short`（`ha repl`） | `WARN` | 主库 `synchronous_commit` 为 `on`/`remote_write`/`remote_apply` 且 `synchronous_standby_names` 要求 `N > 0`，但当前 `sync`/`quorum` 状态的 walsender 数量 `< N`。 |
| `slot.inactive`（`ha slots`） | `WARN` | 存在 `active = false` 的复制槽（同时列明滞留 WAL、`xmin` 与 `catalog_xmin`）。 |
| `slot.wal_lost`（`ha slots <name>`） | `WARN` / `FAIL` | 单槽 `wal_status = "unreserved"` 判 `WARN`，`"lost"` 判 `FAIL`。 |
| `cluster.primaries`（`ha cluster`） | `WARN` | `repmgr.nodes` 中活跃主库数 **`> 1`**（元数据脑裂信号）。 |
| `cluster.inactive`（`ha cluster`） | `WARN` | `repmgr.nodes` 存在 `active = false` 的节点。 |
| `cluster.role_mismatch`（`ha cluster`） | `WARN` | 本节点在 `repmgr.nodes.type` 中的角色与数据库实际主备恢复状态不一致。 |
| `cluster.detached`（`ha cluster`） | `WARN` | `repmgr.nodes` 中标记为活跃的下游备库在主库上找不到对应 `application_name` 的 walsender。 |
| `cluster.sync_degraded`（`ha cluster`） | `WARN` | 本机 `repmgr.conf` 配置了 `synchronous`（`sync`/`quorum`/`all`），但运行中 `synchronous_standby_names` 为空。 |

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] 延迟阈值、repmgr 语义与 20 条事件采集上限
> - **不设统一的字节/秒延迟硬阈值**：不同业务对复制延迟容忍度差异极大，`ha repl` 如实输出写/刷/回放延迟字节与时间供运维结合业务判断，不内置拍脑袋的统一字节或秒数告警线。
> - **`repmgr` `inactive` 不直接证明节点离线**：`repmgr.nodes` 仅反映集群元数据状态，节点是否真实存活或可写须在各节点实测确认。
> - **20 条事件采集上限**：`ha cluster` 固定最多从 `repmgr.events` 采集 **`20`** 条近期事件；`--events-limit`（默认 `5`，`0` 显示全部 `20` 条）仅控制展示行数。
> - **`esrep` 回退机制**：`esrep` 不存在（`3D000`）时回退默认库并标 `not_applicable`；`esrep` 拒绝访问时返回 `StatusSkipped`（`UNKNOWN`），不会直接报退出码 `69`。
> - **本机 `repmgr.conf` 读取边界**：`cluster.sync_degraded` 仅在主库本机 Unix 套接字下读取 `$sys_bindir/../etc/repmgr.conf`（上限 1 MiB）；远程 TCP 连接会标 `cluster_sync` 为 `UNKNOWN`。
> - **单槽不存在**：`ha slots <name>` 查无该槽时报 `slot.not_found` 并判 **`UNKNOWN`**。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag ha`、`kbdiag ha summary` | `ha.summary` |
| `kbdiag ha repl` | `repl` |
| `kbdiag ha slots` | `slots` |
| `kbdiag ha cluster` | `cluster` |

## 相关排查剧本 {#scenarios}

- [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [`wal` 手册]({{< relref "/docs/reference/wal" >}}) — 联动分析复制槽滞留与 `sys_wal` 膨胀
- [`txn` 手册]({{< relref "/docs/reference/txn" >}}) — 排查非活跃复制槽或 `hot_standby_feedback` 是否拖住清理视界
