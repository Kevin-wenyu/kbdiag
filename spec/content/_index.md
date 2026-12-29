---
title: "kbdiag 研发黑板"
description: "Spec-Anchored 伴生研发站：Kevin 本地监工与 AGY / Codex / Devin / Claude Code 共享的结构化研发黑板。"
weight: 0
---

本站点是 `kbdiag` 的**本地伴生研发黑板**（`make spec-serve`，默认监听 `http://127.0.0.1:1314/`），与对外用户站 `site/` 完全物理隔离，绝不接入公网发布流水线。

## 当前基线与活跃焦点

- **发布基线**：`v2.5.0` 已发布（`049cca56`），站点与信任包收口已合入 `main@56435d37`。
- **验证环境**：`barn` 双版本 4 节点（KES V8R6 `V008R006C009B0014` + V9R2 `V009R002C016`，`database_mode=oracle`，`linux/arm64`），post-v2.5.0 回归 **320/320 PASS**。
- **当前优先级**：真实生产/测试 KES 现场反馈优先（缺陷修复高于新功能）→ `v2.5.1` 微修队列 → `v2.6` 候选范围经 Output-First 拍板后立项。

## 五块核心黑板

| 栏目 | 入口 | 唯一职责 |
|---|---|---|
| **路线图** | [Roadmap]({{< relref "/roadmap" >}}) | 当前基线、`v2.5.1` 微修队列、`v2.6` 待立项候选，以及独立承载长期现场观察（永不阻塞新需求） |
| **模块规格** | [Specs]({{< relref "/specs" >}}) | 按模块拆分的 3–6 KiB 活索引：包架构、CLI 与输出契约、探针矩阵、DS 故障场景 |
| **架构决策** | [ADR]({{< relref "/adr" >}}) | 只读与预算铁律、单 Manifest CI 门禁、已否决/淘汰方案台账 |
| **问题闭环** | [Issues]({{< relref "/issues" >}}) | 活跃需求与疑难 Bug 闭环单（`open` / `in-progress` / `verified` / `closed`）与跨 Agent 交接凭证 |
| **验证台账** | [Verifications]({{< relref "/verifications" >}}) | L1–L6 测试分层、发布实测矩阵与回归证据沉淀 |

## Agent 冷启动速查与 4 技能分工

冷启动进入本仓，先读本页（或已构建的 `spec/public/llms.txt`），再按任务直奔目标模块；严格遵守首轮读取预算（**单点缺陷排查 ≤ 10 次读取先出首轮假设；跨模块规划 ≤ 15 次读取先出核心决策或主干方案**）。

| 本地技能 | 适用场景 | 核心边界 |
|---|---|---|
| `kbdiag-spec-plan` | 需求澄清、跨模块规格与任务拆解 | 日常只写 `spec/content/`（仅发版/契约变更/归档回刷 `docs/{PLAN,PRD}.md`）；Mode C 只看 `roadmap/releases.md`，忽略长期观察 |
| `kbdiag-debugging` | Go 单测、CI 门禁、KES 探针故障排查 | 单点 Bug 只读本技能（不顺带读 `kbdiag-spec-plan`）；≤ 10 次读取先出假设；禁止共享工作树 `git bisect` |
| `kbdiag-tdd` | 单元测试、回归护栏与真实 KES 验证 | 对齐 L1–L6 分层，禁止 mock DB 替代真机 SQL 核验 |
| `kbdiag-review` | 只读代码审查与高风险红队 | 默认严格只读；守住 `AGENTS.md` 红线与 6 段 PR 任务卡 |
