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
  - **V8R6 与 V9R2 的 XID 位宽与 WARN/FAIL 分级**：严格区分预警 `WARN`（达到适用的 autovacuum 冻结年龄阈值，仍有安全窗口安排 `VACUUM (FREEZE)`）与 32 位 XID/MXID 停止线 `FAIL`（实例拒绝新事务写入，须立即进入 KES 回卷应急流程）。KES V8R6 采用 32 位 XID，达到停止线会触发停写 `FAIL`；64 位 XID 环境（如 KES V9R2，按 `uint64` 解析）不套用 32 位 XID 停写 `FAIL`，但 multixact 冻结年龄与死元组积压仍需持续治理。

## 排障决策流程 {#workflow}

```mermaid
flowchart TD
  A["步骤 1：kbdiag maint"] --> B["步骤 2：kbdiag maint vacuum --all-schemas 与 kbdiag maint freeze"]
  B --> C["步骤 3：kbdiag session progress"]
  C --> D["步骤 4：kbdiag txn（核对 HORIZON）"]
  D --> E{"相关视界是否被事务 / 2PC / 槽拖住？"}
  E -- "是" --> F["先评估并解除相关持有人，确认视界推进"]
  E -- "否" --> G["步骤 5：kbdiag object table --by dead（并调优 autovacuum）"]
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
- 严格区分冻结预警（`WARN`：达到适用 autovacuum 冻结年龄阈值，按剩余安全窗口安排清理）与 32 位 XID/MXID 停写停止线（`FAIL`：已拒绝新事务写入，须立即进入 KES 回卷应急流程；64 位 XID 环境不套用 32 位停写 `FAIL`）。

### 核实当前是否已有清理在运行

不要先入为主认为 autovacuum 没启动，先用 `kbdiag session progress` 查看实时清理与建索引进度。

```bash
kbdiag session progress
```

- `kbdiag session progress` 通过两个进度探针（`progress.list`、`progress.checkpoint`）采集 `VACUUM`、`CREATE INDEX`、`CLUSTER`/`VACUUM FULL` 与检查点的实时进度。
- 它的判定由这两个进度探针的状态与阶段字段是否被权限遮蔽决定：两探针均成功、无遮蔽且返回零行时可判 `OK`（表示当前无进行中的清理/建索引，并非异常）。
- 若某个清理进程长时间停在大表上，用 `kbdiag session <pid>` 查明是在限流等待（`VacuumDelay`）还是被表锁挡住。

### 核查清理视界与候选持有人

比活跃清理视界更新的死元组需等对应视界推进后才能回收。手动执行 `VACUUM` 之前，建议先跑 `kbdiag txn` 与 `kbdiag ha slots`，分清受阻的是哪类视界，以及候选持有人是否真的影响目标业务表。

```bash
kbdiag txn
kbdiag txn --json
kbdiag ha slots
```

- 判读 `kbdiag txn` 时，区分文本 `HORIZON` 行展示的三类视界与覆盖度规则：
  - **`oldest`**：全部已采集视界来源中的最老 XID。
  - **`user_table`**：影响普通业务表死元组回收的视界。
  - **`catalog`**：影响系统目录清理的视界（例如仅持有 `catalog_xmin` 的逻辑复制槽）。
  - **覆盖度与主备判定规则**：文本 `HORIZON` 行展示 `oldest`、`user_table`、`catalog`，采集缺口见顶部的缺失探针提示（例如 `UNKNOWN  repl_feedback, slots: horizon not collected`）；结构化 `coverage` 字段（`complete` / `partial`）通过 `kbdiag txn --json` 查看。在**主库**上，视界覆盖缺口**仅在无已确认告警时**降级为 `UNKNOWN`——若同时存在已确认 `WARN`（如长事务或非活跃复制槽告警），顶层仍保留 `WARN`。在**备库**上，强制固定为 `UNKNOWN` 的是 `txn.horizon`（主库清理视界判定），因为备库无法确认主库清理覆盖度；而顶层 `kbdiag txn` 的 `verdict` 仍按备库本地事务与采集证据独立判定，可返回 `OK` 或 `WARN`。
- **候选持有人不能直接证明业务表死元组无法回收**（例如仅卡住 `catalog` 视界的候选对象并不会直接阻止普通业务表清理）。按以下三类核对 `HORIZON` 下列出的候选持有人：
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
| 冻结年龄预警 `WARN`（达到适用 autovacuum 冻结年龄阈值） | 复查 `kbdiag maint freeze` 与 `kbdiag session progress` | 按剩余安全窗口手动执行非阻塞 `VACUUM (FREEZE, VERBOSE)`，审慎评估后再调整清理代价/限流参数 |
| 32 位 XID/MXID 停止线 `FAIL`（V8R6 / 32 位 XID；拒绝新事务写入） | 用 `kbdiag maint freeze` 确认触发停止线的库与表 | 立即进入 KES 回卷应急流程（按官方应急手册单用户/维护模式冻结恢复）；64 位 XID 环境不套用 32 位停写 `FAIL` |
| 高频更新大表 autovacuum 追不上 | 查 `kbdiag maint vacuum --all-schemas` 与 `kbdiag server params --name autovacuum` | 在主库按表级精细化下调 `autovacuum_vacuum_scale_factor` 或适度提高单表清理代价上限 |
| 严重物理膨胀需向操作系统回收空间 | 用 `kbdiag object table --by size` 与 `kbdiag space` 确认剩余磁盘空间 | 先确认磁盘余量足够重写，再在审批维护窗口执行在线重组工具、`VACUUM FULL` 或历史分区清理 |

## 相关命令手册 {#related}

- [maint — 自动清理滞后与冻结水位]({{< relref "/docs/reference/maint" >}})
- [txn — 清理视界持有人、长事务与 2PC]({{< relref "/docs/reference/txn" >}})
- [session — 活跃会话与清理进度]({{< relref "/docs/reference/session" >}})
- [object — 死元组与表大小排行]({{< relref "/docs/reference/object" >}})
- [wal — WAL 生成与检查点影响]({{< relref "/docs/reference/wal" >}})
