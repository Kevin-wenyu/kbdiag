---
title: "磁盘暴涨与 WAL 堆积"
description: "快速分流磁盘告警来源：区分 WAL 滞留、归档积压、复制槽卡死与业务表/表空间增长，避开误删 WAL 红线。"
weight: 30
---

当磁盘使用率超过 90%、`sys_wal` 目录异常增长，或 `kbdiag status` / `kbdiag check` 报出磁盘与 WAL 告警时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：主机磁盘告警（`status` 本地阈值 `>= 90%` WARN / `>= 95%` FAIL）、`space.disk_full`（仅对 `data_directory` 与 `wal` 所在文件系统且 WAL 段大小采集成功时，可用空间不足 1 个 WAL 段判 `FAIL`）、`sys_wal/` 持续暴涨或独立表空间告急。
- **本地套接字前提**：排查磁盘余量时请尽量在数据库本机通过 Unix 套接字（`/tmp/.s.KINGBASE.<port>`）运行 `kbdiag space`。通过 TCP（哪怕是 `localhost`、`127.0.0.1` 或 `::1`）均视为 `remote`，无法采集本机 `statfs`，磁盘探测记为 `not_applicable`，`kbdiag space` 将返回 `UNKNOWN`（退出码 `3`）。
- **目录权限与备库边界**：
  - `wal archive` 与 `wal retention` 通过数据库目录函数读取 `sys_wal/` 与 `sys_wal/archive_status/`；账号权限不足时对应探针降级为 `UNKNOWN`。
  - 在 `archive_mode = on`（非 `always`）的备库上，归档告警规则会被跳过，但若 `archive.ready`（`sys_ls_archive_statusdir()`）采集失败，仍会导致 `wal archive` 返回 `UNKNOWN`。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：本机套接字运行 kbdiag space"] --> B{"空间主要消耗在何处？"}
  B -- "sys_wal 持续增长" --> C["步骤 2：kbdiag wal archive 与 kbdiag wal checkpoint"]
  C --> D["步骤 3：kbdiag wal retention 与 kbdiag ha slots"]
  B -- "数据目录 / 表空间增长" --> E["步骤 4：kbdiag space db 与 kbdiag space tablespace"]
  E --> F["步骤 5：kbdiag -d appdb object table --by size"]
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 在本机核实磁盘余量与分布

在数据库主机上用 Unix 套接字执行 `kbdiag space`，同时拿到挂载点剩余空间以及分库/分表空间汇总。

```bash
kbdiag space
kbdiag space db --limit 20
kbdiag space tablespace --limit 20
```

- `space.disk_full`（`FAIL`，退出码 `2`）**仅对 `data_directory` 与 `wal` 所在文件系统**，且在 WAL 段大小采集成功、剩余空间不足 1 个 WAL 段时判定；独立表空间所在文件系统**不会**直接触发该项 `FAIL`，需人工另行核查其挂载点容量。
- 本地套接字运行 `kbdiag status` 时，磁盘使用率 `>= 90%` 报 `WARN`，`>= 95%` 报 `FAIL`。
- 先分清告警落在 `sys_wal` 所在分区、`data_directory` 分区，还是独立表空间所在分区。

### 检查 WAL 归档与检查点压力

若是 `sys_wal` 暴涨，优先检查归档是否失败积压，以及检查点是否异常滞后。

```bash
kbdiag wal archive
kbdiag wal checkpoint
```

- `kbdiag wal archive` 综合 `sys_stat_archiver`（`failed_count`、`last_failed_wal`、`last_failed_time`）与 `sys_wal/archive_status/` 下待归档 `.ready` 文件数。
- `kbdiag wal checkpoint` 核对定时与请求检查点比例、落盘与同步耗时。

### 核查 WAL 保留与复制槽滞留

对照 WAL 保留估算与复制槽状态，排查是否存在失活或严重落后的复制槽。

```bash
kbdiag wal retention
kbdiag ha slots
```

- `kbdiag wal` 与 `kbdiag wal retention` 采集逻辑同源。
- **切勿直接求和各复制槽与 `.ready` 归档积压的保留字节数**：不同复制槽与归档队列保留的 WAL LSN 区间往往高度重叠，直接相加会重复计算。
- 重点盯防 `active = false` 且 `retained` 巨大的复制槽（下线备库、停掉的 CDC 消费端或残留逻辑槽）。

### 切库定位最大表与膨胀源

若压力来自 `base/` 或自定义表空间，从 `kbdiag space db` 找到最大业务库后，用 `-d <db>` 切换目标库再看表排行。

```bash
kbdiag -d <db> object table --by size --limit 20 --all-schemas
kbdiag -d <db> object table --by dead --limit 20 --all-schemas
```

- `kbdiag object table` 默认采用低锁系统目录估算（`relpages` / 统计信息），不会全库扫表申请 `AccessShareLock`。
- 仅在需要核实头部候选对象精确物理体积时再显式加 `--exact`（受 `--exact-budget` 默认 `20` 与 `lock_timeout = 500ms` 约束）；若测量不完整且无已确认告警，顶层结论降级为 `UNKNOWN`。
- 若大表同时伴随严重死元组积压，转入 [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：严禁手动删除 `sys_wal/` 下的文件
> 手动删除 `sys_wal/` 或 `sys_wal/archive_status/` 中的文件会破坏崩溃恢复链路甚至导致实例无法启动。`kbdiag` 从不删除 WAL、不删复制槽、也不执行 `VACUUM FULL` 或 `TRUNCATE`。

| 确认根因 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| `archive_command` 失败导致 `.ready` 积压 | 复跑 `kbdiag wal archive`，并用 `kbdiag server params --name archive_command` 核对命令 | 修复归档目标存储、网络或权限，确认 `.ready` 自动回落，严禁人工删 WAL |
| 失活复制槽长期卡住 WAL 回收 | 用 `kbdiag ha slots` 与 `kbdiag ha` 核实下游消费端状态 | 恢复下游备库/CDC；确认废弃并评估好重建方案后，在主库手动执行 `pg_drop_replication_slot` |
| 批量写入或临时文件引发突发扩容 | 查 `kbdiag wal checkpoint` 与 `kbdiag sql top --by=temp` | 拆小批处理、合理调整 `max_wal_size` / `checkpoint_timeout` 或治理大排序/哈希 SQL |
| 单表/历史分区增长或严重膨胀 | 用 `kbdiag -d <db> object partition --bounds` 核对分区边界与大表分布 | 归档并人工清理过期分区，或在维护窗口做低锁膨胀治理 |

## 相关命令手册 {#related}

- [space — 磁盘、数据库与表空间容量]({{< relref "/docs/reference/space" >}})
- [wal — WAL 归档、检查点与保留分析]({{< relref "/docs/reference/wal" >}})
- [ha — 主备复制、复制槽与 repmgr 集群]({{< relref "/docs/reference/ha" >}})
- [object — 表、分区与索引盘点]({{< relref "/docs/reference/object" >}})
- [check — 有界十域巡检]({{< relref "/docs/reference/check" >}})
