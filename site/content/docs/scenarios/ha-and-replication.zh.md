---
title: "主备复制、复制槽与集群状态"
description: "跨主备两节点排查复制延迟、WAL 接收中断、复制槽滞留与 repmgr 拓扑事件，严防误判脑裂与盲目切主。"
weight: 40
---

当备库回放滞后、流复制断链、复制槽卡住 WAL 或 `xmin` 视界，或 `repmgr` 报出拓扑与事件告警时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：主备延迟升高、备库 WAL receiver 非 `streaming`、复制槽失活、HA 摘要中 `active_primaries > 1` 或 `ha cluster` 触发 `cluster.primaries`（`WARN`），或近期发生 `repmgr` 切换/故障转移事件。
- **双节点核对原则**：尽可能同时在**主库**和**备库**执行 `kbdiag ha`——主库提供 `sys_stat_replication` 与复制槽全貌，备库提供 `sys_stat_wal_receiver`（`status`、`last_msg_age_s`、`wal_receiver_timeout_s`）与回放位点（`sys_last_wal_replay_lsn()`）。
- **核心边界**：
  - `kbdiag` 刻意**不设统一的字节/秒级延迟阈值**，因为不同业务 RPO/RTO 差异巨大，需将输出延迟对照自身 SLA 判读。
  - 备库 `streaming` 超时 `WARN` 必须**同时满足** `wal_receiver_timeout_s > 0` **且** `last_msg_age_s > wal_receiver_timeout_s`（两值均有效；当超时配置为 `0` 时仍可判 `OK`）。
  - `kbdiag ha` 与 `kbdiag ha summary` 查询当前连接库；`kbdiag ha cluster` 默认自动连接 `esrep` 库，仅在命令行显式传 `-d` 时覆盖（`KINGBASE_DATABASE` / `PGDATABASE` 不覆盖 `esrep`）。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：主备两端运行 kbdiag ha"] --> B{"节点角色与流复制状态？"}
  B -- "主库：备库滞后或失联" --> C["步骤 2：kbdiag ha repl 与 kbdiag ha slots"]
  B -- "备库：非 streaming 或接收超时" --> D["步骤 3：kbdiag ha repl 与 kbdiag wal archive"]
  C --> E["步骤 4：kbdiag ha cluster --events-limit 20"]
  D --> E
  E --> F["步骤 5：直连对端节点二次核实后再决定人工介入"]
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 在主备两端检查复制总览

先运行 `kbdiag ha`（与 `kbdiag ha summary` 等价）确认节点角色、复制链路与槽位状态。

{{< tabs group="ha-node" default="primary" >}}
{{< tab label="主库执行" value="primary" >}}
```bash
kbdiag ha
kbdiag ha repl
kbdiag ha repl --json
```
{{< /tab >}}
{{< tab label="备库执行" value="standby" >}}
```bash
kbdiag -h <host> -p <port> ha
kbdiag -h <host> -p <port> ha repl
```
{{< /tab >}}
{{< /tabs >}}

- 在主库上，默认 `kbdiag ha repl` 文本表主要展示 `state`、`sync_state` 及 `SENT` / `FLUSHED` / `REPLAYED` 等落后量，用于判断瓶颈是网络发送（主 → 备）还是备库回放（回放冲突或备库磁盘 I/O）；如需查看原始 LSN 位点（`sent_lsn`、`write_lsn`、`flush_lsn`、`replay_lsn`），请运行 `kbdiag ha repl --json`。
- 在备库检查 `sys_stat_wal_receiver.status`（正常为 `streaming`）、`last_msg_age_s` 与 `wal_receiver_timeout_s`。

### 核查复制槽与 WAL 保留

检查物理/逻辑复制槽是否活跃、是否滞留大量 WAL 或卡住清理视界。

```bash
kbdiag ha slots
kbdiag wal retention
```

- 失活槽（`active = false`）可能无限保留 WAL 直至撑满磁盘，请联动 [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})。
- 持有老 `xmin` / `catalog_xmin` 的复制槽或开启 `hot_standby_feedback = on` 的备库会拖住主库垃圾回收，可结合 `kbdiag txn` 与 [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}) 核实。
- 切勿将多个复制槽的 WAL 保留量直接相加，它们的 LSN 保留区间可能重叠。

### 排查 repmgr 拓扑与近期事件

通过 `kbdiag ha cluster` 查看集群成员与历史切换事件。

```bash
kbdiag ha cluster
kbdiag ha cluster --events-limit 20
```

- `kbdiag ha cluster` 默认自动连接 `esrep` 库，除非在命令行显式指定 `-d <db>`。
- 事件采集上限为 `20` 条（`--events-limit` 默认显示 `5` 条，传 `--events-limit 0` 显示全部已采集的最多 20 条）。
- 排查多主风险时，请区分 HA 摘要（`kbdiag ha`）中的 `active_primaries` 计数与 `kbdiag ha cluster` 触发的 `cluster.primaries`（`WARN`）告警；无论哪处提示多个活跃主库，都必须逐节点直连执行 `kbdiag status` 核对真实角色后再决定是否允许写入。
- `repmgr.nodes` 显示 `active = false` **不能**直接证明实例已宕机（可能是元数据滞后或 `repmgrd` 暂停），必须直连目标节点核实。

### 核对归档连续性与吞吐

若流复制已断开且备库需靠归档追赶，检查主库归档状态与关键参数。

```bash
kbdiag wal archive
kbdiag server params --name archive_mode
kbdiag server params --name hot_standby_feedback
```

- 若要观察主库 WAL 生成速率或备库 WAL 回放速率，可运行 `kbdiag status sample --duration 10s`（主库统计生成速率，备库统计回放速率）。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：`kbdiag` 绝不自动切主或删槽
> `kbdiag` 从不执行 `repmgr standby promote`、主备切换、隔离旧主或 `pg_drop_replication_slot()`。任何高可用切换都必须先直连所有节点完成角色与隔离确认，再按容灾预案手动执行。

| 发现现象 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 备库 `streaming` 但回放持续滞后 | 查备库 `kbdiag session waits`、回放速率 `kbdiag status sample --duration 10s` 与长只读查询冲突 | 迁移/治理冲突长查询、合理调整 `max_standby_streaming_delay` 或排查备库磁盘 I/O |
| WAL receiver 断开或停滞 | 检查主备连通性、`kbdiag wal archive` 与 `kbdiag ha slots` | 修复网络/认证/归档缺口；若主库已回收所需 WAL，则按手册重搭备库（`repmgr standby clone` / `sys_basebackup`） |
| 多主风险（`ha` 摘要 `active_primaries > 1` / `ha cluster` 报 `cluster.primaries` `WARN`） | 逐节点直连执行 `kbdiag status` 与 `kbdiag ha` 核对真实角色 | 立即隔离旧主防写冲突，按双主应急预案人工收敛 |
| 失活复制槽撑满主库磁盘 | 用 `kbdiag ha slots` 与 `kbdiag space` 确认消费端状态 | 恢复下游消费端，或经评审确认重搭计划后在主库手动删除废弃复制槽 |

## 相关命令手册 {#related}

- [ha — 主备复制、复制槽与 repmgr 集群]({{< relref "/docs/reference/ha" >}})
- [wal — WAL 归档、检查点与保留分析]({{< relref "/docs/reference/wal" >}})
- [status — 节点角色、连接与 WAL 速率采样]({{< relref "/docs/reference/status" >}})
- [txn — 清理视界与备库反馈排查]({{< relref "/docs/reference/txn" >}})
- [server — 集群参数与逐节点授权核验]({{< relref "/docs/reference/server" >}})
