---
title: "现场观察清单"
description: "独立承载原 docs/PLAN.md §4 的 6 类长期现场反馈信号（无复选框，永不阻塞新需求）。"
weight: 20
---

> 本页仅用于持续沉淀真实 KingbaseES 现场与测试环境的观察信号，**不设任务复选框，永不阻塞新需求立项或规划**。收集到明确案例后再转入 `spec/content/issues/` 或 `roadmap/releases.md` 排期。

## 6 类长期现场观察信号

- **KES 构建与小版本差异**：除已实测的 `V008R006C009B0014`（V8R6）与 `V009R002C016`（V9R2）之外，其他构建的视图列、函数签名、OID 或 `interval` 返回差异。
- **非 Oracle 兼容模式反馈**：PG / MySQL / SQLServer 模式下的 SQL 兼容行为与实际需求优先级。
- **大规模实例与预算调优**：高对象数/多 schema 实例下默认 `--timeout`（10s）、`--total-timeout`（30s）、`--exact-budget`（20）与目录估算耗时表现。
- **最小权限与遮蔽体验**：现场只读账号实际授权集合下，`redacted[]` / `skipped` 提示是否清晰、是否存在误判或可避免的权限降级。
- **输出可读性与离线 HTML**：窄屏终端对齐、`[NEXT]` 跳转准确性与 `check --html` 脱敏/分享体验。
- **高可用与拓扑边界**：多备库、级联备库、无槽备库、`synchronous_standby_names` 多种写法及非 `repmgr` 部署形态。
