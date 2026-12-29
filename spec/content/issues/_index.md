---
title: "问题闭环"
description: "活跃需求与疑难 Bug 闭环看板及跨 Agent 交接唯一凭证。"
weight: 40
type: docs
menus:
  main:
    identifier: issues
    weight: 40
cascade:
  type: docs
---

任何新需求、契约变更、跨模块重构或疑难 Bug 修复，动手改代码前须先在本目录新建问题单（参考 [问题单模板]({{< relref "/issues/_template" >}})），并在完成验证或跨 Agent 交接时写回最新状态。

## 状态约定

| 状态 | 含义 |
|---|---|
| `open` | 已定界、待排期或待开工 |
| `in-progress` | 正在实施或排查，须注明当前分支/SHA 与下一步 |
| `verified` | 已完成代码修改与验证证据回填，待合入或发布 |
| `closed` | 已合入 `main` 且完成闭环归档 |

- 活跃问题单：[v2.5.1 失效边界实测体检（4 类坏场景）]({{< relref "/issues/2026-12-28-v251-failure-mode-audit" >}})（`open`）

> 新建问题单请复制 `_template.md` 并以 `YYYY-MM-DD-<slug>.md` 命名。
