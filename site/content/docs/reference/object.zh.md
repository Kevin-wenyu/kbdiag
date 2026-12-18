---
title: "object：对象盘点、表、分区、索引与序列检查"
linkTitle: "object"
description: "按 schema 盘点当前库对象，并钻取表、分区、索引与序列。"
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

## 用途定位 {#purpose}

`kbdiag object` 面向**当前连接数据库**（`-d`），覆盖 6 条规范路径：`object` / `object summary`、`object table [name]`、`object partition [name]`、`object index [name]` 与 `object seq [name]`。列表模式默认全部基于系统目录低锁估算（`relpages * block_size`），不逐表申请 `AccessShareLock`。可见别名：`obj`、`tables`、`partitions`、`part`、`indexes`、`sequence`。

## 常用命令 {#commands}

```bash
# 按 schema 汇总当前库对象（默认排除内置系统 schema）
kbdiag object
kbdiag object summary --schema public --exact --exact-budget 20
kbdiag object --all-schemas

# 按大小、行数、死元组或顺序扫描排列表；或钻取具名单表
kbdiag object table --by size --limit 20 --partitioned
kbdiag object table --schema public --exact --exact-budget 20
kbdiag object table public.orders --catalog-only

# 查看分区表层级、边界表达式与按 schema 分组汇总
kbdiag object partition --by leaves --limit 20
kbdiag object partition public.events --tree --bounds
kbdiag object partition --group-by schema --all-schemas

# 查找无效索引或未用索引（同时传为交集），或钻取具名索引
kbdiag object index --invalid --all-schemas
kbdiag object index --invalid --unused --by scans --limit 20
kbdiag object index public.orders_pkey --exact --exact-budget 20

# 检查序列余量与耗尽风险
kbdiag object seq --limit 20 --all-schemas
kbdiag object seq public.orders_id_seq
```

## 子命令与局部参数 {#flags}

以下覆盖全部 6 条规范路径与 34 项局部路径参数组合（默认排除 `pg_catalog`、`sys_catalog`、`information_schema`、`pg_toast`、`sys`、`sysmac`、`sysaudit`、`dbms_sql`、`utl_file`、`sys_hm`、`kdb_schedule` 与 `pg_temp*` 等系统 schema；`--schema` 与 `--all-schemas` 互斥）：

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag object` | `--all-schemas` | `false` | 纳入系统与临时 schema（与 `--schema` 互斥）。 |
| `kbdiag object` | `--exact` | `false` | 显式开启有界精确大小测量（存在 `AccessShareLock` 锁风险）。 |
| `kbdiag object` | `--exact-budget` | `20` | `--exact` 最多测量的物理关系数量（`> 0`）。 |
| `kbdiag object` | `--schema` | — | 指定纳入的 schema（可重复传入；与 `--all-schemas` 互斥）。 |
| `kbdiag object summary` | `--all-schemas` | `false` | 汇总时纳入系统 schema。 |
| `kbdiag object summary` | `--exact` | `false` | 汇总时显式开启有界精确测量。 |
| `kbdiag object summary` | `--exact-budget` | `20` | 精确测量预算（`> 0`）。 |
| `kbdiag object summary` | `--schema` | — | 指定汇总范围的 schema（可重复传入）。 |
| `kbdiag object table` | `--all-schemas` | `false` | 表清单纳入系统 schema。 |
| `kbdiag object table` | `--by` | `size` | 表清单排序方式：`size`、`rows`、`dead` 或 `seq_scan`（仅列表模式）。 |
| `kbdiag object table` | `--catalog-only` | `false` | **仅限具名单表**（`object table <name>`）：跳过需要 `AccessShareLock` 的精确大小测量与 `pg_get_indexdef`。 |
| `kbdiag object table` | `--exact` | `false` | 表清单显式开启有界精确大小测量（传 `<name>` 时拒绝）。 |
| `kbdiag object table` | `--exact-budget` | `20` | 表清单精确测量预算（`> 0`；传 `<name>` 时拒绝）。 |
| `kbdiag object table` | `--limit` | `20` | 最多展示表数量（`0` 为不限制；传 `<name>` 时拒绝）。 |
| `kbdiag object table` | `--partitioned` | `false` | 仅保留分区父表及叶子分区（传 `<name>` 时拒绝）。 |
| `kbdiag object table` | `--schema` | — | 按 schema 过滤表清单（可重复传入）。 |
| `kbdiag object partition` | `--all-schemas` | `false` | 分区分析纳入系统 schema。 |
| `kbdiag object partition` | `--bounds` | `false` | 通过 `pg_get_expr(c.relpartbound, 0::oid)` 为 `--limit` 展示窗口内的子分区解码边界表达式（不支持 `--exact`）。 |
| `kbdiag object partition` | `--by` | `leaves` | 分区树排序方式：`leaves`（叶分区数）或 `size`（叶分区估算总大小）。 |
| `kbdiag object partition` | `--group-by` | — | 按 `schema` 聚合分区汇总（为空则扁平排行）。 |
| `kbdiag object partition` | `--limit` | `20` | 最多展示分区树/子分区数量（`0` 为不限制）。 |
| `kbdiag object partition` | `--schema` | — | 按 schema 过滤分区层级（可重复传入）。 |
| `kbdiag object partition` | `--tree` | `false` | 以缩进树形展开多级分区结构。 |
| `kbdiag object index` | `--all-schemas` | `false` | 索引清单纳入系统 schema。 |
| `kbdiag object index` | `--by` | `size` | 索引排序方式：`size` 或 `scans`。 |
| `kbdiag object index` | `--exact` | `false` | 索引清单或单索引开启有界精确测量（存在 `AccessShareLock` 锁风险）。 |
| `kbdiag object index` | `--exact-budget` | `20` | 索引精确测量预算（`> 0`）。 |
| `kbdiag object index` | `--invalid` | `false` | 筛选无效或未就绪索引（传 `<name>` 时拒绝）。 |
| `kbdiag object index` | `--limit` | `20` | 最多展示索引数量（`0` 为不限制）。 |
| `kbdiag object index` | `--schema` | — | 按 schema 过滤索引（可重复传入）。 |
| `kbdiag object index` | `--unused` | `false` | 筛选零扫描索引；与 `--invalid` 同时传入时为**交集**（传 `<name>` 时拒绝）。 |
| `kbdiag object seq` | `--all-schemas` | `false` | 序列检查纳入系统 schema。 |
| `kbdiag object seq` | `--limit` | `20` | 最多展示序列数量（`0` 为不限制）。 |
| `kbdiag object seq` | `--schema` | — | 按 schema 过滤序列（可重复传入）。 |

## 真实输出与字段解读 {#output}

```text
object summary OK  primary  system@local  db=test  1970-01-01 00:00:00Z

OBJECTS
  db=test, default system schemas excluded
  SCHEMA  TYPE   PARTITION  OBJECTS  ESTIMATED  EXACT
  public  table  none             4      16 MB      -
  public  index  none             6    4096 kB      -
  total: 2 schemas (1 empty), 10 objects, est=20 MB
  empty schemas: audit_empty

NEXT
  kbdiag object table
  kbdiag object index
```

- **目录估算与 `--exact`**：`ESTIMATED` 读取 `relpages * block_size`，不锁业务表；仅当开启 `--exact` 时填充 `EXACT`，且仅对物理关系计费（分区父表 `relkind='p'` 与序列 `'S'` 不占预算），受 `--exact-budget` 约束。

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `obj.index_invalid` | `WARN` | 索引满足 `!indisvalid || !indisready`（单索引钻取还检查 `!indislive`）。 |
| `seq.exhausted` | `FAIL` | 非循环序列剩余可用值 `left <= 0`（仅主库判定，采用 `math/big` 精确 `int64` 算术）。 |
| `freeze.table_age` / `vacuum.disabled` / `vacuum.table_disabled` | `WARN` / `FAIL` | 在具名单表钻取（`object table <name>`）中复用表级冻结与清理规则。 |
| `obj.exact.partial` / `obj.subtree.incomplete` | `WARN` finding（顶层多为 `UNKNOWN`） | 超出 `--exact-budget`、精确测量超时/失败，或分区后代落在所选 schema 之外；会附带说明性 `WARN` finding，但顶层 `verdict` 仍为 `UNKNOWN`（若同报告还确认了无效索引等告警，顶层可提升为 `WARN`）。 |
| `obj.indexes.unused_standby` | `WARN` finding（顶层恒为 `UNKNOWN`） | 在备库执行 `object index --unused`（备库 `idx_scan` 不可靠）；总是输出该说明性 `WARN` finding 且顶层 `verdict` 恒为 `UNKNOWN`（退出码 `3`）。 |

## 权限、主备、版本与边界 {#boundaries}

> [!WARNING] 锁风险、备库口径与参数作用域边界
> - **`--catalog-only` 仅用于具名单表**：`kbdiag object table <name>` 默认调用 `table.size` 与 `pg_get_indexdef`（可能申请 `AccessShareLock`）；表被长锁占住时可加 `--catalog-only` 退回纯目录读取。无表名传 `--catalog-only`，或有表名传列表参数（`--exact`/`--exact-budget`/`--limit`/`--by`/`--partitioned`）均报退出码 `64`。
> - **具名索引 `pg_get_indexdef` / `--exact` 局部失败**：`kbdiag object index <name>` 会调用 `pg_get_indexdef(c.oid)`，遇重锁可能触发 `500ms` `lock_timeout`；定义获取失败会产生独立的 `obj.index_definition_unavailable` finding，`--exact` 大小失败会产生 `obj.index_exact_partial`，同时保留目录画像不丢弃，最终 `verdict` 由采集缺口与已确认告警（如 `obj.index_invalid`）共同决定。
> - **`object index --invalid --unused` 为交集**：同时传入仅保留既无效又零扫描的索引；传具名 `<name>` 时禁止使用这两个参数（退出码 `64`）。
> - **备库 `--unused` 结论边界**：备库 `idx_scan` 为 NULL 或不可靠，在备库执行 `object index --unused` **总是**输出说明性 `obj.indexes.unused_standby` `WARN` finding 且顶层 `verdict` 恒为 `UNKNOWN`（退出码 `3`）；无效索引将总体提升为 `WARN` 仅适用于 `--exact` 精确测量不完整等其他缺口，不适用于备库 `--unused`。
> - **`object partition --bounds` 按窗口加载**：仅在 `--limit` 展示窗口内通过 `pg_get_expr(c.relpartbound, 0::oid)` 零 OID 解码边界（避免逐表加锁），且 `object partition` 不接受 `--exact`。
> - **序列权限与备库**：`sys_monitor` 不含序列 `SELECT` 权限。权限遮蔽按 `has_sequence_privilege(..., 'SELECT, USAGE')`（`Readable`）判定，而非仅凭 `last_value` 为 NULL：可读但尚未调用的序列可判 `OK`；不可读且无其他异常时判 `UNKNOWN`；不可读的同时存在已耗尽序列时总体判 `FAIL`。备库不判定序列耗尽（WAL 预记账最多提前 32 个值）。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag object`、`kbdiag object summary` | `obj.summary` |
| `kbdiag object table` | `obj.tables` |
| `kbdiag object table <name>` | `table` |
| `kbdiag object partition` | `obj.partition` |
| `kbdiag object index` | `obj.indexes` |
| `kbdiag object seq` | `seq` |

## 相关排查剧本 {#scenarios}

- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}})
- [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}})
- [`space` 手册]({{< relref "/docs/reference/space" >}}) — 先定位占用磁盘的大库再切换 `-d`
- [`maint` 手册]({{< relref "/docs/reference/maint" >}}) — 排查死元组积压与表级冻结年龄
