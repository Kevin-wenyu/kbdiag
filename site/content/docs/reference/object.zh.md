---
title: "object：对象盘点、表、索引与序列检查"
linkTitle: "object"
description: "按 schema 盘点当前库对象，并钻取表、索引与序列。"
weight: 90
aliases: ["/docs/reference/obj/", "/docs/reference/table/", "/docs/reference/top-objects/", "/docs/reference/seq/"]
---

先用 `object` / `object summary` 盘点当前库对象分布，再通过 `object table [name]`、`object index [name]`、`object seq [name]` 深入检查。默认排除系统内置 schema（含 `sys_hm` 与 `kdb_schedule`），同时在摘要中统计对象总数并列出空 schema；可重复指定 `--schema`，或用 `--all-schemas` 包含系统 schema。只读安全：绝不执行 `VACUUM` 或 `DROP INDEX`。

## 用法

```bash
kbdiag object                                     # 按 schema/类型汇总（低锁估算 + 总计）
kbdiag object summary --schema app --exact        # 有限预算内开启精确测量
kbdiag object table --schema app --by=dead        # size | rows | dead | seq_scan
kbdiag object table app.orders                    # 单表 6 维线索与索引明细
kbdiag object table app.orders --catalog-only     # 低锁逃生阀：纯目录估算单表诊断（跳过用户表大小测量）
kbdiag object partition --by=size                 # 低锁分区根表总览
kbdiag object partition app.trade --tree --bounds --group-by schema # 复合分区树、低锁边界与按 schema 叶容量
kbdiag object index app.idx_orders_created        # 单索引薄画像（扫描、定义、所属父表）
kbdiag object index --schema app --unused         # 零扫描索引列表（仅供排查参考）
kbdiag object seq --schema app                    # 按已用比例降序
```

## 子命令与参数

| 命令 / 参数 | 说明 |
|---|---|
| `object` / `object summary` | 按 schema 与对象类型统计数量和估算体积，并汇总对象总数与空 schema |
| `object table [name]` | 按维度排序表（`--by=size\|rows\|dead\|seq_scan`、`--limit N` 默认 `20` / `0` 不限、`--partitioned`）或 6 维钻取单表（`--catalog-only` 跳过触发 `AccessShareLock` 的大小函数与 `pg_get_indexdef`，仅走纯目录 `relpages` 估算；传 `[name]` 时传入列表专用参数返回退出码 `64`） |
| `object partition [name]` | 低锁目录分区拓扑（别名 `partitions`/`part`）：严格区分 `root`/`branch`/`leaf` 三层、根/中间分区 `relpages` 零重复计容、跨 schema 缺失叶子强制标缺口并降级 `UNKNOWN`；支持 `--by=leaves\|size`、`--limit`、`--tree`、`--bounds`（低锁 `pg_get_expr(..., 0::oid)`）与 `--group-by=schema` |
| `object index [name]` | 排序索引（`--by=size\|scans`、`--limit N` 默认 `20` / `0` 不限、`--unused`、`--invalid`）或按作用域唯一解析单索引明细（`obj.index.detail`；传目标名时不可混用 `--unused`/`--invalid`，退出码 `64`） |
| `object seq [name]` | 检查序列数据类型上限与剩余可分配容量（`--limit N` 默认 `20` / `0` 不限） |
| `--schema` / `--all-schemas` | 可重复指定 schema，不能与全部 schema 同用。 |
| `--exact` / `--exact-budget=20` | 适用于 `object`、`object summary`、表列表和索引列表或详情。预算默认 20 个对象，必须为正。具名表默认测量大小，可用 `--catalog-only` 跳过。分区和序列不接受精确测量参数。 |

## 判定与输出解读

- **FAIL（2）** 主库非循环序列已不足一个完整步长时触发 `seq.exhausted`。`cache_size > 1` 时既有会话可能仍有缓存值。备库不判耗尽。
- **WARN（1）** 索引列表检查失效或未就绪，具名详情还检查 live 状态。单表 `freeze.table_age` 达 max 告警，达 stop 为 FAIL。主库全局统计和自动清理开启时，单表禁用且死元组超阈值触发 `vacuum.table_disabled`。
- **`UNKNOWN`（`exit=3`）**：`--exact` 超出预算或加锁超时、目标索引未找到或跨 schema 同名歧义（`obj.index_not_found` / `obj.index_ambiguous`，即使 `--all-schemas` 也不自动猜测）、备库查 `--unused`、受限序列无权读取或部分探针缺失。

## 输出示例

回归测试夹具 `internal/scenario/testdata/table_primary.txt.golden`

```text
object table OK  primary  system@local  db=test  2026-09-27 22:42:52+08

TABLE
  Relation : public.kbdiag_inj_tbl (table, permanent) oid=117580
  Estimate : rows=15000 pages=308
  Storage  : total=3472 kB heap=2488 kB indexes=976 kB TOAST=8192 bytes

HEALTH
  Tuples    : live=10000 dead=5000 dead ratio=33.3% modified since analyze=5000
  Last run  : vacuum=never auto=never analyze=59s ago auto=never
  Runs      : vacuum=0 auto=0 analyze=1 auto=0
  Block I/O : heap hit=26427 read=310 (98.8%); index hit=79376 read=122 (99.8%)
  Updates   : no updates recorded; HOT ratio is undefined (not 0%)
  Scans     : seq_scan=3 idx_scan=1; cumulative since unknown reset
  Freeze : frozen XID age=5 MXID age=0 (autovacuum_freeze_max_age=200000000,
    autovacuum_multixact_freeze_max_age=400000000)

INDEXES  (2, cumulative node-local counters)
  INDEX                  SIZE  SCANS  VALID  FLAGS
  kbdiag_inj_tbl_n     520 kB      1  true   -
  kbdiag_inj_tbl_pkey  456 kB      0  true   PK,UNIQUE
  definitions:
    kbdiag_inj_tbl_n    : CREATE INDEX kbdiag_inj_tbl_n ON public.kbdiag_inj_tbl USING btree (n)
    kbdiag_inj_tbl_pkey : CREATE UNIQUE INDEX kbdiag_inj_tbl_pkey ON public.kbdiag_inj_tbl USING btree (id)
  PK/UNIQUE may enforce integrity even at zero scans.
  Node-local counts since unknown reset. No standby counters.

NEXT
  kbdiag maint vacuum --schema 'public'
  kbdiag maint freeze --schema 'public'
```

## 关联命令

- [`kbdiag maint vacuum`]({{< relref "/docs/reference/maint" >}}) — 排查当前库死元组与 autovacuum 禁用情况
- [`kbdiag maint freeze`]({{< relref "/docs/reference/maint" >}}) — 检查当前库表与全实例库龄冻结余量
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — 查看数据库总体占盘、WAL 与文件系统余量
