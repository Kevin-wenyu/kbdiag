---
title: "ADR-001：生产只读、lock_timeout 与三层预算"
description: "确立单连接只读、lock_timeout=500ms、三层边界分离与不假装 OK 的不可妥协生产安全铁律。"
weight: 10
---

- **状态**：Accepted（永久生效）
- **锚定来源**：`AGENTS.md §2`、`docs/PLAN.md §1`、`docs/PRD.md §3 & §5`

## 决策内容

1. **生产只读与零修复**：
   - 所有诊断连接强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`、单并发连接。
   - 诊断路径（`cmd/kbdiag`、`internal/conn`、`internal/probe`）严禁写/修复操作，包括 `pg_terminate_backend`、`pg_cancel_backend`、`EXPLAIN ANALYZE` 或配置修改。
   - 全生命周期受 `--total-timeout`（默认 30s）与 `signal.NotifyContext` 取消闭环保护；单条 SQL 受 `--timeout`（默认 10s）限制。
2. **三层边界严格分离**：
   - **采集预算**（`--timeout` / `--total-timeout` / `--exact-budget` / `lock_timeout`）与**显示上限**（`--limit` + `truncated`）和**判定范围**（`internal/rule`）彻底解耦。
   - 默认禁止全库逐对象加 `AccessShareLock` 或 `COUNT(*)`；精确大小测量仅在显式 `--exact` 时按 `--exact-budget` 执行。
3. **不假装 OK**：
   - `skipped` / `error` 或判定依赖列被 `redacted` 时绝不判 `OK`，无 `FAIL`/`WARN` 则强制降级 `UNKNOWN`。
   - 角色或环境不适用的探针标 `not_applicable`（不参与 verdict）。
   - 局部缺失绝不覆盖同报告中已确认的 `FAIL`/`WARN`（严格保持 `FAIL > WARN > UNKNOWN > OK`）。

## 凭据与离线产物红线

- `--debug` 仅允许输出元信息白名单（`probe_id` / `variant` / SQL 模板与 hash / 耗时 / 行数 / SQLSTATE / 剩余预算），绝不输出密码、DSN、绑定参数或业务结果行。
- 离线 HTML（`check --html`）及未来取证归档严格零 JS、强 CSP、`0600` 原子落盘。
