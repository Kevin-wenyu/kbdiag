---
title: "check：十域健康巡检与离线 HTML 报告"
linkTitle: "check"
description: "单次有界只读巡检十个健康域，并可原子导出无脚本静态 HTML 报告。"
weight: 20
---

在单个只读连接内完成十个健康域巡检（`connections`、`license`、`disk`、`replication`、`slots`、`archive`、`freeze`、`locks`、`txn`、`indexes`），默认总预算有界且不扫描业务表体积。只读安全：不修改会话、参数或任何对象。

`indexes` 域只检查是否存在异常索引，用 `kbdiag object index --invalid --all-schemas` 钻取。17 个底层证据条目组成 1 个派生矩阵。即使覆盖完整，仍为 `recovery: unverified`。

## 用法

```bash
kbdiag check
kbdiag check --json
kbdiag check --html ./patrol.html
kbdiag check --html ./patrol.html --html-raw-sql
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `--html <file>` | 原子写入离线静态 HTML（权限 `0600`，严格 CSP，零 JS/外链） |
| `--html-raw-sql` | 显式保留原始 SQL（默认隐私模式把 SQL 列与字段替换为 `<redacted>`） |
| `--json` | 输出 `check.domains` 十域矩阵、全部 17 项底层证据及 `redacted[]` 元数据 |

## 判定与输出解读

- **`FAIL`（`exit=2`）** / **`WARN`（`exit=1`）**：任一域命中异常规则；`NEXT` 优先排入 `FAIL`、其次 `WARN`，再补缺失域提示，避免已确认故障被缺覆盖条目挤掉。
- **`UNKNOWN`（`exit=3`）**：无更高严重度告警但存在未采集/权限遮蔽；顶部 `COVERAGE` 列出异常/跳过探针，受影响域汇总于 `SUMMARY`（`Missing domains`）下，矩阵在窄终端自动换行。
- **`--html` 安全边界**：完全静态（`script-src 'none'`），非 SQL 探针列完整保留，且会单独列出权限遮蔽字段（`Redacted fields`）。

## 关联命令

- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — 展开各文件系统余量、库体积与表空间明细
- [`kbdiag ha repl`]({{< relref "/docs/reference/ha" >}}) / [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — 下钻排查备库流复制链路与复制槽保留
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) / [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — 下钻定位活动会话、等待事件与锁阻塞树
