---
title: "日常巡检与基线盘点"
description: "执行有界十域日常巡检、导出零 JS 离线 HTML 报告、短时基线采样，并以低锁方式完成陌生库首次摸底。"
weight: 70
---

适用于每日/变更前例行巡检、短时负载基线采样、全集群授权核验，以及接管陌生 KingbaseES 实例时的低锁对象盘点。

## 适用场景与前置边界 {#symptoms}

- **典型用途**：每日/每周巡检归档、发布前基线留痕、接管陌生库摸底、逐节点授权到期检查。
- **有界与低锁姿态**：
  - `kbdiag check` 在单条只读连接内完成十域有界巡检（强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`、`--timeout 10s`、`--total-timeout 30s`）。
  - `kbdiag object` 的总览与列表模式默认走低锁系统目录估算，不会全库扫表申请 `AccessShareLock`。
- **关键判定与环境边界**：
  - **始终读取顶层 `verdict` 与进程退出码（`0`/`1`/`2`/`3`/`64`/`69`）**，不要凭 `findings[].level` 最大值反推总体结论。
  - 经 TCP（含 `localhost`）运行 `kbdiag check` 时，`disk` 域记为 `not_applicable`（若无其他 `WARN`/`FAIL` 则总体降级 `UNKNOWN`）；需要磁盘巡检时请在数据库本机通过 Unix 套接字运行。
  - 在**备库**执行 `kbdiag object index --unused` **总是**输出说明性 `WARN` finding（`obj.indexes.unused_standby`），且顶层 `verdict` 恒为 `UNKNOWN`（退出码 `3`），因为备库索引扫描计数无法证明主库未使用该索引。
  - `kbdiag object seq` 按 `has_sequence_privilege(..., 'SELECT, USAGE')` 判定权限遮蔽；`sys_monitor` **不**授予序列 `SELECT` 权限，不可读序列会记入 `redacted[]`（无其他故障时判 `UNKNOWN`，若同时存在已耗尽的可读序列则判 `FAIL`）。

## 巡检与盘点流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag check --json --html ./patrol.html"] --> B{"顶层 verdict？"}
  B -- "FAIL / WARN" --> C["转入对应故障排障剧本"]
  B -- "OK / UNKNOWN（核对缺口）" --> D["步骤 2：kbdiag status sample --duration 10s"]
  D --> E["步骤 3：逐节点运行 kbdiag server 与 kbdiag server license"]
  E --> F["步骤 4：kbdiag space 与 kbdiag object"]
```

## 逐步巡检与盘点 {#steps}

{{% steps %}}

### 执行有界十域巡检并归档报告

以 `kbdiag check` 起步；如需同时给脚本解析与人工留档，可在一次运行中联用 `--json` 与 `--html`。

```bash
kbdiag check
kbdiag check --json --html ./patrol.html
```

- `--html` 以 `0600` 权限原子落盘通过 meta 标签声明 CSP 的零 JS 静态 HTML 报告，默认脱敏 SQL（传 `--html-raw-sql` 显示原始 SQL 但仍脱敏凭据与敏感参数；仅传 `--html-raw-sql` 不传 `--html` 不会写文件；HTML 写失败返回退出码 `3`）。
- `check` 的 `indexes` 域仅用 `LIMIT 1` 拉取单条无效索引见证；若命中告警，切到目标库运行 `kbdiag -d <db> object index --invalid --all-schemas --limit 0` 拉取完整清单（默认 `--limit=20` 会同时截断文本与 JSON 输出），并核对采集覆盖缺口。
- 注意文本输出中的 `NEXT` 同时包含**人工修复建议**（如 `SELECT sys_reload_license(...)`）和**只读核验 SQL**——`kbdiag` 绝不自动执行其中任何一条。

### 采集短时负载基线

在业务平稳期做一次有界采样，记录分库计数增量、WAL 速率与等待事件分布作为对照基线。

```bash
kbdiag status sample --duration 10s
kbdiag --total-timeout 65s status sample --duration 60s
```

- `--duration` 支持 `1s..60s`。
- **超时下限规则**：`--total-timeout` 必须**严格大于 `duration + 2s`**（支持小数秒，如 60s 采样须大于 `62s`，可填 `62.5s` 或整数秒 `63s`；报错提示建议预留至 `duration + 5s`，即 `65s`）。
- WAL 速率在主库统计**生成速率**，在备库统计**回放速率**。
- 告警阈值：`profile.deadlocks` > 0；`profile.temp_spill` >= `64 MiB` 或 >= `10 MiB/s`；`profile.lock_waits` >= `3` 次采样且 >= `10s`。

### 审计实例参数与逐节点授权

核查非默认参数、待重启配置，并**对集群中每一个主备节点分别核验授权到期天数**。

```bash
kbdiag server
kbdiag server params
kbdiag server license
```

- 授权判定：`-2`（永久）或 `> 30` 天判 `OK`；`0..30` 天判 `WARN`；已过期（`< 0` 且 `!= -2`）判 `FAIL`。
- 受限参数需超管或授予 `sys_read_all_settings` / `pg_read_all_settings` 角色读取。

### 低锁盘点数据库、表、分区、索引与序列

接管陌生集群时，先用 `kbdiag space db` 摸清各库体积，再通过 `-d <db>` 切入业务库做对象盘点。

```bash
kbdiag space db --limit 20
kbdiag -d <db> object
kbdiag -d <db> object table --partitioned --all-schemas --limit 30
kbdiag -d <db> object partition --bounds --limit 30
kbdiag -d <db> object index --invalid --all-schemas --limit 0
kbdiag -d <db> object index --invalid --unused --all-schemas --limit 0
kbdiag -d <db> object seq --all-schemas
```

- `kbdiag object`（与 `kbdiag object summary` 等价）默认基于系统目录估算输出对象规模与头部清单。
- `object table --partitioned` 会同时保留分区父表与叶子分区。
- `object partition --bounds` 仅在 `--limit` 显示窗口内解码分区边界表达式，且不接受 `--exact`。
- `object index --invalid --unused` 返回**交集**（同时无效且未使用的索引）。在主库排查冗余索引时，先确认统计重置时间再运行 `kbdiag -d <db> object index --unused --all-schemas`。
- 留意具名对象锁边界：`kbdiag object table <name>` 默认会申请 `AccessShareLock`（除非加 `--catalog-only`）；`kbdiag object index <name>` 默认调用 `pg_get_indexdef`（存在锁风险）。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：巡检与盘点绝不修改数据库
> `kbdiag` 从不重载授权、不删建索引、不执行 `ALTER SYSTEM` 也不改动分区。所有治理动作须与业务方确认后在变更窗口手动执行。

| 巡检 / 盘点发现 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 授权临期（`0..30` 天）或已过期 | 逐个节点运行 `kbdiag server license` 确认范围 | 部署新 `license.dat` 并手动执行 `SELECT sys_reload_license('<path>')`，再用 `kbdiag server license` 复验 |
| 存在无效索引或冗余未使用索引 | 在目标库运行 `kbdiag -d <db> object index --invalid --all-schemas --limit 0` 核清全量清单（默认 `--limit=20` 会截断文本与 JSON；注意检查覆盖缺口，主库排查 `--unused` 须先确认统计周期） | 经评审在维护窗口手动重建或删除确认废弃的索引 |
| 存在待重启生效参数 | 查看 `kbdiag server params` 明细 | 按主备滚动重启流程（先备后主）在计划窗口重启生效 |
| `kbdiag check` 某域报 `WARN` / `FAIL` | 按 [排查场景]({{< relref "/docs/scenarios" >}}) 症状路由转入对应排障剧本 | 沿证据链确认根因后再人工介入 |

## 相关命令手册 {#related}

- [check — 有界十域健康巡检]({{< relref "/docs/reference/check" >}})
- [status — 实例总览与短时基线采样]({{< relref "/docs/reference/status" >}})
- [server — 参数、待重启项与授权核验]({{< relref "/docs/reference/server" >}})
- [space — 磁盘、数据库与表空间容量]({{< relref "/docs/reference/space" >}})
- [object — 低锁数据库对象盘点]({{< relref "/docs/reference/object" >}})
- [maint — 表清理与冻结水位基线]({{< relref "/docs/reference/maint" >}})
