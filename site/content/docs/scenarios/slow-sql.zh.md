---
title: "慢 SQL 与负载分析"
description: "区分此刻瞬时等待与 sys_stat_statements 累计热点，安全钻取 queryid 身份与目标表结构。"
weight: 20
---

当接口延迟升高、CPU 或缓冲读压力攀升，或需要分辨热点语句是“此刻正在跑”还是“统计重置以来的历史累计”时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：业务响应变慢、CPU/IO 持续偏高、临时文件溢出增加，或 `kbdiag status` 出现活跃等待积压。
- **只读护栏**：`kbdiag` 强制 `default_transaction_read_only = on` 与 `lock_timeout = 500ms`，**绝不**执行 `EXPLAIN ANALYZE`、建索引或修改参数。
- **扩展、权限与版本边界**：
  - `kbdiag sql` / `sql top` / `sql show` 依赖 `sys_stat_statements`。若扩展未安装，或 `track = none` 且无历史残留行，返回 `UNKNOWN` / `skipped`（若 `track = none` 但仍有残留行可读，可返回 `OK` 并注明）。
  - KES V9R2 可通过 `sys_stat_activity.queryid` 将 `sql show` 直接关联活跃 PID；KES V8R6 缺少该列，`sql show` 会将实时关联标为 `unavailable` 并返回 `UNKNOWN`（退出码 `3`），绝不做文本模糊匹配，也不会误报“零活跃”。
  - 无 `sys_monitor` 权限时，他人 SQL 文本会被遮蔽（`<insufficient privilege>`）。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag status 与 kbdiag session waits"] --> B{"当前主导等待类型？"}
  B -- "Lock 等待" --> C["转入 锁等待与阻塞链 剧本"]
  B -- "维护阶段" --> D["查看 kbdiag session progress"]
  B -- "CPU / IO / IPC / 无明显锁" --> E["步骤 2：kbdiag sql top --by=time"]
  E --> F["步骤 3：kbdiag sql show --id=-42"]
  F --> G["步骤 4：kbdiag object table public.orders --catalog-only"]
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 先看此刻压力，再看历史累计

先确认实例现状与实时等待分布：`kbdiag session waits` 反映**此刻**，`kbdiag sql top` 反映**统计重置以来的累计开销**。

```bash
kbdiag status
kbdiag session waits
kbdiag session --min-xact-age 5
```

- 若 `Lock` 等待占主导，直接转入 [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}})。
- 若存在长耗时 `VACUUM` 或建索引，执行 `kbdiag session progress` 或转入 [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})。
- 注意 `--min-xact-age` 仅筛选文本展示行；摘要、告警与 `--json` 不受文本筛选影响（`--json` 仍受 `--limit` 约束）。

### 多维度排序累计热点

分别按总耗时、均耗时、调用次数、共享块读与临时文件溢出排查，避免只看总耗时遗漏刚退化的低频慢查询。

```bash
kbdiag sql top --by=time
kbdiag sql top --by=mean --limit 20
kbdiag sql top --by=io --sql-db=test --sql-user=system
kbdiag sql top --by=temp
```

- `--by=io` 按**共享块读取数（`shared_blks_read`）**排序，反映未命中共享缓冲而向 OS 页缓存或存储读取的块数，不能直接等同于物理磁盘 I/O。
- `--sql-db` 与 `--sql-user` 用于筛选 `sys_stat_statements` 的统计归属，与控制诊断连接的 `-d`、`-U` 彼此独立。
- 判读时务必同时看 `calls`、`mean`、`max` 与 `total`：高 `total` + 极低 `mean` 多半是高频调用放大；高 `mean` + 低 `calls` 多半是执行计划、索引或表膨胀问题。

### 钻取精确 queryid 身份

使用 `sql show` 查看目标语句详情。`queryid` 是有符号 64 位整数（允许 `0`，负数也很常见）。

```bash
kbdiag sql show --id=<signed-int64> --sql-db=test --sql-user=system
kbdiag sql show -- -42
```

- 传负数时必须写成 `--id=-42` 或 `-- -42`，防止被命令行解析成参数开关。
- 不同 `(dbid, userid)` 下的相同 `queryid` 独立统计，绝不混并。
- 在 V8R6 上实时关联不可用时，结合步骤 1 找到的活跃慢 PID 运行 `kbdiag session <pid>` 核对当前执行的语句。

### 低锁核查目标表结构与索引

定位到核心业务表后，核对行数估算、死元组与索引健康状态。

```bash
kbdiag -d <db> object table public.orders --catalog-only
kbdiag -d <db> object index --invalid --all-schemas --limit 0
```

- 排查对象时务必用 `-d <db>` 连接目标业务库；拉取全量无效索引需显式加 `--limit 0`（默认 `--limit=20` 会同时截断文本与 JSON 输出），并核对是否存在采集覆盖缺口（`redacted[]` / `UNKNOWN`）。

> [!WARNING] 具名单表查询的锁边界
> 不加 `--catalog-only` 时，具名 `kbdiag object table public.orders` 默认会执行精确大小与索引定义查询，可能申请 `AccessShareLock`（受 `lock_timeout = 500ms` 保护）。在 DDL 并发或锁紧张期间，优先加 `--catalog-only` 跳过目标表的精确大小与索引定义 `AccessShareLock` 探针、改用系统目录估算（仍受系统目录访问与 `lock_timeout = 500ms` 约束）。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：不自动跑 `EXPLAIN ANALYZE` 或 DDL
> `kbdiag` 从不自动执行 `EXPLAIN ANALYZE`、不建删索引、也不修改 `work_mem` 或优化器参数。请先在安全环境或只读会话人工验证执行计划，再经评审变更。

| 瓶颈线索 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 单表 `mean` 或 `shared_blks_read` 偏高 | 用 `kbdiag object table <name> --catalog-only` 与 `kbdiag maint vacuum` 核对统计与索引 | 在 `ksql` 中先用纯 `EXPLAIN`（写语句避免 `ANALYZE`），确认是否需要 `ANALYZE` 或择机执行 `CREATE INDEX CONCURRENTLY` |
| `sql top --by=temp` 临时文件溢出高 | 用 `kbdiag space` 查磁盘余量，用 `kbdiag server params --name work_mem` 查配置 | 先优化排序/哈希关联语句；调大 `work_mem` 优先按角色/会话控制（并发每个排序/哈希算子独立占用） |
| 高 `calls` + 极低 `mean` | 用 `kbdiag session` 结合 `application_name` 与用户定位调用方 | 从应用侧治理 N+1 查询、批量合并或加缓存，而非单条微调 SQL |
| 发现无效索引 | 在目标库运行 `kbdiag -d <db> object index --invalid --all-schemas --limit 0` 拉全量清单（默认 `--limit=20` 会截断文本与 JSON）并核对采集覆盖缺口 | 在维护窗口人工重建或清理无效索引 |

## 相关命令手册 {#related}

- [sql — 累计负载与 queryid 钻取]({{< relref "/docs/reference/sql" >}})
- [session — 活跃会话、等待事件与单 PID 钻取]({{< relref "/docs/reference/session" >}})
- [status — 实例总览与基线采样]({{< relref "/docs/reference/status" >}})
- [object — 表、索引、分区与序列盘点]({{< relref "/docs/reference/object" >}})
- [space — 磁盘与表空间容量排查]({{< relref "/docs/reference/space" >}})
