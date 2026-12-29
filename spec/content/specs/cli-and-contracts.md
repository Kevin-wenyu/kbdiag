---
title: "CLI 与输出契约"
description: "v2.5 规范命令树、Nagios 退出码、Report JSON 稳定性、三层预算与 Output-First 契约（抽自 docs/PRD.md §3–§5）。"
weight: 20
---

> 锚定数据源：`docs/PRD.md §3–§5` 与 `cmd/kbdiag/testdata/cli-manifest.json`。涉及命令/参数/JSON/文本变更前先核对本页。

## 1. v2.5 规范命令树（6 组 12 个顶层命令）

| 帮助分组 | 规范入口与主要子命令 / 标志 |
|---|---|
| **总入口** | `status [sample --duration]`、`check [--html <file> --html-raw-sql]` |
| **运行与并发** | `session [pid \| waits \| progress]`、`lock [pid] [--tree --table]`、`txn [--xid --gid --limit]` |
| **工作负载** | `sql top [--by --limit --sql-db --sql-user]`、`sql show [<id> \| --id]` |
| **存储、对象与维护** | `space [db \| tablespace]`、`object [summary \| table \| partition \| index \| seq]`、`maint [summary \| vacuum \| freeze]` |
| **持久化与刷盘** | `wal [archive \| checkpoint \| retention]` |
| **复制与实例** | `ha [summary \| repl \| slots \| cluster]`、`server [params \| license]` |

- **公开别名**：`sessions`、`locks`、`trx`、`obj`、`object tables`、`object partitions`、`object part`、`object indexes`、`object sequence`、`ha replication`。
- **隐藏兼容入口**：`inst params/license`、`profile`、`progress`、`vacuum`、`freeze`、`checkpoint`、`repl`、`slots`、`cluster`、`top`、`top-objects`、`archive`、`params`、`license`、`waits`、`table`、`seq` 继续解析但不显示在帮助中。

## 2. 唯一输出结构与 JSON 稳定性

所有命令共享 `Report` 结构，文本、`--json` 与离线 HTML 只是同一数据的不同渲染：

- **顶层字段**：`command`、`verdict`（`OK | WARN | FAIL | UNKNOWN`）、`context`（`version`、`role`、`location`、`user`、`database`、`collected_at`）、`data`（`probe_id -> {status, reason, columns[], rows[][], truncated}`）、`findings[]`（`id`、`level`、`symptom`、`evidence[]`、`cause`、`next[]`）、`redacted[]`。
- **只增不改**：JSON 字段、`probe_id`、`finding.id`、operation ID 与 `columns` 顺序一经发布绝不改名或删除；时长统一秒（`*_s`），大小统一字节（`*_bytes`），时间用带时区 ISO 8601。
- **全英文输出**：工具所有文本、help、`symptom`、`reason`、`note` 统一英文，不提供 `--lang`。
- **stdout / stderr 分离**：结果只写 stdout；日志、进度与 `--debug` 元信息白名单只写 stderr。

## 3. Verdict 优先级与 Nagios 退出码

- **优先级**：`FAIL > WARN > UNKNOWN > OK`。
- **不假装 OK**：`skipped`/`error` 或判定依赖列被 `redacted` 时，无 `FAIL`/`WARN` 则降级 `UNKNOWN`；`not_applicable`（如备库 2PC、远程磁盘）不参与 verdict；局部缺失绝不覆盖已确认的 `FAIL`/`WARN`。
- **退出码（全命令统一）**：
  - `0` = `OK`
  - `1` = `WARN`
  - `2` = `FAIL`
  - `3` = `UNKNOWN`
  - `64` = 用法/参数错误（覆盖 cobra 默认的 1，防与 WARN 撞码）
  - `69` = 数据库连接失败

## 4. 三层边界分离与 Output-First 门禁

1. **三层边界严格分离**：
   - **采集预算**：`--timeout`（默认 10s 单条 SQL）、`--total-timeout`（默认 30s 全生命周期 + `signal.NotifyContext`）、`lock_timeout = 500ms`、`--exact-budget`（默认 20）。
   - **显示上限**：`--limit` 仅裁展示并输出 `truncated` 计数，绝不把 `--limit` 下推到判定 SQL。
   - **判定范围**：`internal/rule` 基于全判定域做 verdict；预算或锁超时导致未覆盖全判定域时保留已采事实并降级 `UNKNOWN`。
2. **Output-First 铁律**：新增命令或 L2 实体钻取，写 Go/SQL 代码前须先产出 1 屏 4 态输出样本（健康 / 异常 / 权限遮蔽 / 超时部分）+ KES 数据源可行性核对，经用户拍板后开工。
3. **默认文本排版**：去装饰横线、相邻块最多 1 空行、前三行可见最高级别告警、自适应 100–120 列不静默截断 IP/节点名/路径/报错原因；离线 HTML 严格零 JS、CSP、`0600` 原子落盘。
