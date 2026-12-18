---
title: "maint：清理、冻结与维护健康"
linkTitle: "maint"
description: "查看维护综合摘要、死元组与 autovacuum 积压以及 XID/MXID 冻结年龄。"
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

## 用途定位 {#purpose}

`kbdiag maint`（与 `kbdiag maint summary`）把 autovacuum 健康度、全实例库级 + 当前库表级冻结年龄与检查点概况汇聚在同一维护视图中。`kbdiag maint vacuum` 聚焦死元组积压与表级清理阈值；`kbdiag maint freeze` 检查 XID 与 MultiXact ID 回绕余量。

## 常用命令 {#commands}

```bash
# 维护综合摘要（表默认范围 public；库级冻结年龄恒为全实例）
kbdiag maint
kbdiag maint summary --schema public
kbdiag maint summary --all-schemas

# 检查死元组与 autovacuum 积压（默认非系统 schema）
kbdiag maint vacuum --limit 20
kbdiag maint vacuum --schema app --limit 50
kbdiag maint vacuum --all-schemas

# 检查 XID / MXID 冻结年龄（默认当前库全 schema，避免隐藏 pg_toast/pg_temp 阻塞）
kbdiag maint freeze --limit 20
kbdiag maint freeze --schema public
kbdiag maint freeze --all-schemas
```

## 子命令与局部参数 {#flags}

以下覆盖全部 4 条规范路径与 10 项局部路径参数（`--schema` 与 `--all-schemas` 互斥）：

| 作用域路径 | 本地参数 | 默认值 | 说明 |
|---|---|---|---|
| `kbdiag maint` | `--all-schemas` | `false` | 摘要中纳入当前库全部 schema 的表（默认仅检查 `public`）。 |
| `kbdiag maint` | `--schema` | — | 指定维护摘要纳入的 schema（可重复传入）。 |
| `kbdiag maint summary` | `--all-schemas` | `false` | 摘要中纳入当前库全部 schema 的表。 |
| `kbdiag maint summary` | `--schema` | — | 指定维护摘要纳入的 schema（可重复传入）。 |
| `kbdiag maint vacuum` | `--all-schemas` | `false` | 纳入系统 schema 的死元组与清理检查（默认排除系统 schema）。 |
| `kbdiag maint vacuum` | `--limit` | `20` | 最多展示表数量（`0` 为不限制），不缩小规则判定范围。 |
| `kbdiag maint vacuum` | `--schema` | — | 按 schema 过滤清理检查表范围（可重复传入）。 |
| `kbdiag maint freeze` | `--all-schemas` | `false` | 纳入当前库全部 schema 的表级冻结年龄（也是 `maint freeze` 的默认行为）。 |
| `kbdiag maint freeze` | `--limit` | `20` | 最多展示表数量（`0` 为不限制），不缩小规则判定范围。 |
| `kbdiag maint freeze` | `--schema` | — | 仅过滤当前库表级冻结展示范围；**库级冻结年龄始终覆盖全实例**。 |

## 真实输出与字段解读 {#output}

```text
maint WARN  primary  system@local  db=test  2026-09-27 22:50:00+08
WARN table public.orders has 300 dead tuples, past its autovacuum threshold 150, but autovacuum is off for it
  (autovacuum_enabled=off): nothing will clean it
WARN database archive is 210000000 xids old, past autovacuum_freeze_max_age 200000000 (1936483647 xids left before new
  transaction IDs are refused): the anti-wraparound autovacuum is due or cannot finish

VACUUM
  Scope     : db=test  schemas=public
  Settings  : autovacuum=on  workers=3  naptime=1m 0s  track_counts=on
  Running   : 0
  Selection : tables=2
  Queue     : due=1  table_disabled=1
  top_dead  : public.orders  dead=300

FREEZE
  db-level freeze is instance-wide
  freeze_max_age          : 200000000
  mxid_freeze_max_age     : 400000000
  vacuum_freeze_table_age : 150000000
  stop_limit              : 32-bit XID: 2146483647
  oldest_db               : archive  xid_age=210000000  mxid_age=0
  oldest_table            : public.events  xid_age=500  mxid_age=0

CHECKPOINT
  Last checkpoint : 2026-09-27T22:47:34+08:00 (2m 26s ago)  checkpoint_tli=3
  Since reset     : timed=1309  requested=0
  max_wal_size    : 1024 MB

NEXT
  kbdiag maint vacuum --schema 'public'
  kbdiag maint freeze --schema 'public'
  kbdiag wal checkpoint
  kbdiag -d archive maint freeze  # its oldest tables
  VACUUM (FREEZE, VERBOSE) <table>
    # connected to database archive, oldest tables first; requires table owner or superuser
  VACUUM public.orders
    # connected to database test; requires table owner or superuser; turn autovacuum back on with ALTER TABLE ... RESET
    # (autovacuum_enabled) unless it was turned off on purpose
  # More guidance in --json
```

## 判定规则与阈值 {#rules}

| Finding ID | 级别 | 触发条件 |
|---|---|---|
| `freeze.database_age` | `FAIL` | 32 位 XID 内核（KES V8R6）上，库级 `xid_age >= 2,146,483,647`（`2^31 - 1 - 1,000,000`）或 `mxid_age >= 2,147,483,547`（`2^31 - 1 - 100`）；64 位 XID 内核（V9）跳过 32 位停写线以避免误报 `FAIL`。 |
| `freeze.database_age` | `WARN` | 库级 `xid_age >= autovacuum_freeze_max_age` 或 `mxid_age >= autovacuum_multixact_freeze_max_age`（V8R6 与 V9 均生效）。 |
| `vacuum.disabled` | `WARN` | 主库 `autovacuum != on` 或 `track_counts != on`。 |
| `vacuum.table_disabled` | `WARN` | 主库单表设置 `autovacuum_enabled=off` 且 `n_dead_tup > threshold`，其中 `threshold = float32(base + scale_factor * max(0, reltuples))`（按表级 `reloptions` 精确计算）。 |

## 权限、主备、版本与边界 {#boundaries}

> [!IMPORTANT] 死元组积压与物理膨胀区别、全实例冻结与备库口径
> - **死元组积压不等于物理膨胀率**：`maint vacuum` 基于统计视图测量 `n_dead_tup` 与清理触发阈值，**不会**扫描堆页计算真实物理空间膨胀率。
> - **库级冻结年龄不随 `--schema` 缩小**：`freeze.databases` 始终覆盖实例内**全部数据库**（`sys_database`）。若最老库不是当前 `-d`，按 `NEXT` 提示用 `kbdiag -d <db> maint freeze` 切库查看最老表；禁止连接的库（如 `template0`，`datallowconn=false`）不输出 `VACUUM` 修复 SQL。
> - **备库不运行 autovacuum**：`vacuum.disabled` 与 `vacuum.table_disabled` 仅在**主库**判定（备库上仅缺失 `vacuum.settings` 会判 `UNKNOWN`）。
> - **默认 schema 范围差异**：`maint`/`maint summary` 默认查 `public`；`maint vacuum` 默认查非系统 schema；`maint freeze` 默认查**全部 schema**，避免隐藏 `pg_toast`/`pg_temp`/`pg_catalog` 冻结阻塞。

## JSON 操作 ID {#json}

| 命令路径 | JSON `command` |
|---|---|
| `kbdiag maint`、`kbdiag maint summary` | `maint.summary` |
| `kbdiag maint vacuum` | `vacuum` |
| `kbdiag maint freeze` | `freeze` |

## 相关排查剧本 {#scenarios}

- [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}})
- [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [`txn` 手册]({{< relref "/docs/reference/txn" >}}) — 排查拖住清理视界的长事务、2PC 与非活跃复制槽
- [`wal` 手册]({{< relref "/docs/reference/wal" >}}) — 核查检查点频率与 WAL 刷盘压力
