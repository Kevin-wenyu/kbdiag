---
title: "maint：清理、冻结与维护健康"
linkTitle: "maint"
description: "查看维护综合摘要、死元组与 autovacuum 积压以及 XID/MXID 冻结年龄。"
weight: 100
aliases: ["/docs/reference/vacuum/", "/docs/reference/freeze/"]
---

在一个命令族内查看数据库维护健康：`maint`（默认综合摘要，合并 vacuum 与 freeze）、`maint vacuum`（死元组、autovacuum 阈值与正在运行的清理进度）、`maint freeze`（全实例库级年龄与当前库表级冻结年龄）。只读安全：绝不执行 `VACUUM` 或修改 `autovacuum` 配置。

## 用法

```bash
kbdiag maint                                # 维护综合摘要
kbdiag maint vacuum                         # 当前库死元组与 autovacuum 状态
kbdiag maint vacuum --schema app            # 按 schema 缩小表级检查范围
kbdiag maint freeze                         # 全实例库龄 + 当前库表龄
kbdiag maint freeze --schema app            # 仅缩小表龄范围（库龄始终覆盖全实例）
kbdiag maint --json
```

## 子命令与常用参数

| 命令 / 参数 | 说明 |
|---|---|
| `kbdiag maint` | 维护综合摘要（汇总 `vacuum.*` 与 `freeze.*` 探针） |
| `kbdiag maint vacuum` | 死元组与自动清理阈值对比、禁用 autovacuum 检出与当前清理进度 |
| `kbdiag maint freeze` | 全实例库级 XID/MXID 年龄与当前库表级冻结年龄（对比 `autovacuum_freeze_max_age`） |
| `--schema <name>` | 可重复指定 schema 过滤表级检查（库级冻结始终全实例） |
| `--all-schemas` | 包含系统 schema（与 `--schema` 互斥，冲突退出 `64`） |
| `--limit <n>` | 仅适用于 `maint vacuum` 和 `maint freeze`，默认 20 行，0 不限。 |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：库或表 XID/MXID 年龄逼近回卷停止线（KES V8 32 位 XID；KES V9R2 64 位 XID 自动跳过 32 位停止线误报）。
- **`WARN`（`exit=1`）**：`vacuum.disabled`（实例级关闭 autovacuum/track_counts）、`vacuum.table_disabled`（表级关闭 autovacuum 且死元组超阈值）或 `freeze.table_age` / `freeze.db_age` 超过 `autovacuum_freeze_max_age`。
- **`OK`（`exit=0`）**：自动清理开启，死元组与冻结年龄均在阈值内。
- **`UNKNOWN`（`exit=3`）**：探针缺失或备库运行表级统计（`vacuum.tables` 在备库为 `not_applicable`，请在主库运行 `maint vacuum`）。

## 下一步

- 冻结年龄偏高或死元组无法回收：运行 `kbdiag txn` 定位最老事务/xmin 持有者，并运行 `kbdiag ha slots` 检查复制槽 `xmin`。
- 钻取单张死元组表：运行 `kbdiag object table <table>`。
