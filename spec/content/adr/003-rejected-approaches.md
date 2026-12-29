---
title: "ADR-003：已否决与淘汰方案台账"
description: "集中记录已否决的架构与产品方案，避免跨 Agent 或跨会话重复提出并踩坑。"
weight: 30
---

- **状态**：Accepted（持续追加）
- **锚定来源**：`AGENTS.md §2`、`docs/PLAN.md §1`、`docs/PRD.md §4 & §8`、`docs/engineering.md §3`

## 已否决 / 淘汰方案总表

| 否决方案 | 否决原因 | 现行替代方案 |
|---|---|---|
| **早期场景族草案 + `diagnose` + `kill`**（原 `PRD §4.1`） | `kill` 违反“全程只读、绝不自动写修复”铁律；场景族与早期 7 条单次查询目标冲突，容易过度设计 | 冻结为 6 组 12 个规范命令；只输出 `verify`/`fix` 建议由 DBA 确认执行 |
| **`ptrace` / `pstack` / `gdb` 进程追踪** | 会短暂暂停目标数据库后端进程，对高并发生产库造成二次伤害 | 未来 `trace <pid>` 仅允许无暂停 `/proc` 采样 + 显式 `--perf` |
| **将 `--limit` 下推至判定 SQL** | 导致 `rule` 层只看到前 N 行而漏判全局异常，制造“假 OK” | `--limit` 仅作用于展示截断并输出 `truncated`，判定覆盖全采集域 |
| **默认全库逐对象 `pg_relation_size` / `COUNT(*)`** | 对大量用户表加 `AccessShareLock` 或全表扫描，触发锁等待与 IO 抖动 | 默认纯系统目录 `relpages` 估算；仅显式 `--exact` 在 `--exact-budget` 与 `lock_timeout=500ms` 内测量 |
| **使用 mock 数据库驱动替代真机 SQL 验证** | 无法暴露 KES V8R6/V9R2 `database_mode=oracle` 的 `''`、`interval`、OID、`sys_` 视图与权限遮蔽真实行为 | 规则层（`internal/rule`）纯函数跑 L1 单测；SQL 与 KES 语义必须过 `barn` 四节点 L3–L5 实测 |
| **提供 `--lang` 双语 CLI 输出** | 帮助、列名、状态值与 finding 混排不协调，且测试维护成本翻倍 | CLI 全英文统一输出，面向 DBA 的中文实战卡与手册沉淀在 `site/` 双语文档站 |
| **在根目录或 `docs/` 下新建 `SPEC.md`、`tasks/`、`docs/adr/`** | 违反 `ci.yml` 的 `Doc hygiene` 精确 4 文件门禁，导致 CI 直接红灯 | 统一沉淀在隔离的伴生研发站 `spec/content/{roadmap,specs,adr,issues,verifications}/` |
