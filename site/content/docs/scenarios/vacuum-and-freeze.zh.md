---
title: "表清理、膨胀与冻结水位"
description: "联动排查死元组积压、XID/MXID 冻结年龄、正在运行的清理进度与拖住清理视界的事务/复制槽。"
weight: 50
---

当业务表死元组持续积压、autovacuum 追不上写入速度，或 `kbdiag check` / `kbdiag maint` 报出表或库级冻结年龄告警时，按本剧本排查。

## 适用症状与前置边界 {#symptoms}

- **典型症状**：死元组占比升高、顺序/索引扫描变慢、`datfrozenxid` / `datminmxid` 年龄攀升，或 autovacuum 长时间卡在单表。
- **角色与作用域边界**：
  - **在主库排查**：备库不执行 autovacuum，清理与冻结治理须以主库采集为准。
  - **默认 schema 范围因命令而异**：`kbdiag maint` / `maint summary` 默认查 `public`；`kbdiag maint vacuum` 默认查非系统 schema；`kbdiag maint freeze` 默认查全部 schema。需要全库表覆盖时加 `--all-schemas`（与 `--schema` 互斥）。
  - **库级冻结年龄始终是全实例范围**：传 `--schema` 只收窄表清单，绝不缩小库级 `datfrozenxid` / `datminmxid` 判定。
- **版本与语义边界**：
  - **死元组积压 ≠ 真实物理膨胀率**：`maint vacuum` 反映 `sys_stat_user_tables` 中的死元组数量与清理滞后，不直接等同于磁盘空闲空间碎片率。
  - **V8R6 与 V9R2 的 XID 位宽差异**：KES V8R6 采用 32 位 XID，逼近回卷停止线会触发 `FAIL`；KES V9R2 采用 64 位 XID（按 `uint64` 解析），不会触发 32 位回卷停止 `FAIL`，但 multixact 冻结年龄与死元组膨胀仍需持续治理。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag maint"] --> B["步骤 2：kbdiag maint vacuum --all-schemas 与 maint freeze"]
  B --> C["步骤 3：kbdiag session progress"]
  C --> D["步骤 4：kbdiag txn（定位视界持有人）"]
  D --> E{"是否存在长事务 / 2PC / 槽卡住视界？"}
  E -- "是" --> F["先解除视界持有人，再清理"]
  E -- "否" --> G["步骤 5：kbdiag object table --by dead 与调优 autovacuum"]
```

## 逐步诊断与判读 {#steps}

{{% steps %}}

### 获取维护与冻结总览

先运行 `kbdiag maint`（或显式 `kbdiag maint summary`），再展开全部 schema，避免遗漏非 `public` 业务表。

```bash
kbdiag maint
kbdiag maint vacuum --all-schemas --limit 20
kbdiag maint freeze --limit 20
```

- 同时关注**表级**死元组/冻结年龄与**库级** `datfrozenxid` / `datminmxid` 年龄。
- 在 V8R6 上，一旦库级或表级冻结年龄逼近回卷上限，须立即优先处置。

### 核实当前是否已有清理在运行

不要先入为主认为 autovacuum 没启动，先用 `kbdiag session progress` 查看实时清理与建索引进度。

```bash
kbdiag session progress
```

- `kbdiag session progress` 通过两个进度探针（`progress.list`、`progress.checkpoint`）采集 `VACUUM`、`CREATE INDEX`、`CLUSTER`/`VACUUM FULL` 与检查点的实时进度。
- 它的判定由这两个进度探针的状态与阶段字段是否被权限遮蔽决定：两探针均成功、无遮蔽且返回零行时可判 `OK`（表示当前无进行中的清理/建索引，并非异常）。
- 若某个清理进程长时间停在大表上，用 `kbdiag session <pid>` 查明是在限流等待（`VacuumDelay`）还是被表锁挡住。

### 找出拖住清理视界的元凶

任何比全局最老 `xmin` 更新的死元组都无法被 autovacuum 回收。手动跑 `VACUUM` 之前**必须**先跑 `kbdiag txn` 与 `kbdiag ha slots`——视界不释放，盲目 `VACUUM` 只会白耗 I/O。

```bash
kbdiag txn
kbdiag ha slots
```

- 重点查看 `kbdiag txn` 中的 `HORIZON` / `HOLDERS`：
  1. 持有老 `backend_xmin` 的活跃长事务或 `idle in transaction` 会话。
  2. 孤儿两阶段提交（`2PC`，仅在主库可见）。
  3. 持有老 `xmin` / `catalog_xmin` 的复制槽，或开启 `hot_standby_feedback = on` 的备库长查询。

### 对照死元组排行与表体积

在目标库（`-d <db>`）对比死元组排行与表体积排行，并核对 autovacuum 参数。

```bash
kbdiag object table --by dead --all-schemas --limit 20
kbdiag object table --by size --all-schemas --limit 20
kbdiag server params --name autovacuum
```

- 表清单默认走低锁目录估算；仅在确有必要核实头部候选对象精确体积时再单独排查或加 `--exact`（受 `--exact-budget` 约束）。

{{% /steps %}}

## 下一步核验与人工处置边界 {#remediation}

> [!CAUTION] 人工写操作边界：优先非阻塞 `VACUUM`，慎用 `VACUUM FULL`
> `kbdiag` 从不自动执行 `VACUUM`、`VACUUM (FREEZE)`、`VACUUM FULL` 或 `REINDEX`。业务高峰期**严禁随意执行 `VACUUM FULL`**，因为它会申请 `AccessExclusiveLock` 并全表重写。

| 确认瓶颈 | 安全只读核验 | 人工处置建议（在 `kbdiag` 之外执行） |
|---|---|---|
| 老 `xmin` / `2PC` / 复制槽卡住回收视界 | 用 `kbdiag txn` 与 `kbdiag ha slots` 核对视界持有人 | 先与负责人解除根源持有人（提交/回滚/清理异常会话或治理滞留槽），再让 autovacuum 自然追平 |
| V8R6 冻结年龄告急（或 multixact 压力） | 复查 `kbdiag maint freeze` 与 `kbdiag session progress` | 低峰期手动执行常规 `VACUUM (FREEZE, VERBOSE)`（不锁正常读写），审慎评估后再调整清理代价参数 |
| 高频更新大表 autovacuum 追不上 | 查 `kbdiag maint vacuum --all-schemas` 与 `kbdiag server params --name autovacuum` | 在主库按表级精细化下调 `autovacuum_vacuum_scale_factor` 或适度提高单表清理代价上限 |
| 严重物理膨胀需向操作系统回收空间 | 用 `kbdiag object table --by size` 与 `kbdiag space` 确认剩余磁盘空间 | 先确认磁盘余量足够重写，再在审批维护窗口执行在线重组工具、`VACUUM FULL` 或历史分区清理 |

## 相关命令手册 {#related}

- [maint — 自动清理滞后与冻结水位]({{< relref "/docs/reference/maint" >}})
- [txn — 清理视界持有人、长事务与 2PC]({{< relref "/docs/reference/txn" >}})
- [session — 活跃会话与清理进度]({{< relref "/docs/reference/session" >}})
- [object — 死元组与表大小排行]({{< relref "/docs/reference/object" >}})
- [wal — WAL 生成与检查点影响]({{< relref "/docs/reference/wal" >}})
