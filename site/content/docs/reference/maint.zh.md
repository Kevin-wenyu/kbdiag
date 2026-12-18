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
| `kbdiag maint` | 汇总 vacuum、freeze、checkpoint 和 `maint.scope`。默认仅看 public 下的表。 |
| `kbdiag maint vacuum` | 死元组与自动清理阈值对比、禁用 autovacuum 检出与当前清理进度 |
| `kbdiag maint freeze` | 全实例库龄，独立运行默认列出当前库全部 schema 的表龄。 |
| `--schema <name>` | 可重复指定 schema 过滤表级检查（库级冻结始终全实例） |
| `--all-schemas` | 包含系统 schema（与 `--schema` 互斥，冲突退出 `64`） |
| `--limit <n>` | 仅适用于 `maint vacuum` 和 `maint freeze`，默认 20 行，0 不限。 |

## 判定与输出解读

- `freeze.database_age` 判定库龄。达到适用的 32 位 XID 或 MXID 停止线为 **FAIL（2）**。64 位 XID 内核跳过这些停止线。此处表龄仅作证据，`object table <name>` 才判 `freeze.table_age`。
- **WARN（1）**：XID 或 MXID 分别达到 `autovacuum_freeze_max_age` 或 `autovacuum_multixact_freeze_max_age`。主库关闭 autovacuum 或 track_counts 触发全局告警。表级禁用且死元组严格超过阈值才触发表级告警。
- **OK（0）** 仍可包含正常待清理队列。备库不执行自动清理，设置采集完整时 `maint vacuum` 可为 OK。
- **UNKNOWN（3）**：缺少必要证据且无更高优先级告警。

`AUTO` 的 `table-off`、`global-off`、`no-counts`、`on` 分别表示表级关闭、全局关闭、计数关闭、开启。可对照手工和自动清理次数。`MAX%` 取两种年龄相对各自上限的较大比例。`TO MAX` 为对应余量，比例相同取较小余量。`TO STOP` 取适用停止线的较小余量。余量最低显示零。

## 下一步

- 冻结年龄偏高或死元组无法回收：运行 `kbdiag txn` 定位最老事务/xmin 持有者，并运行 `kbdiag ha slots` 检查复制槽 `xmin`。
- 钻取单张死元组表：运行 `kbdiag object table <table>`。
