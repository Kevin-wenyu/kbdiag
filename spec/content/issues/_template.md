---
title: "问题单模板"
description: "需求与疑难 Bug 闭环单极简模板：现象/目标 → 影响面 → Spec 锚点 → 验证证据 → 交接摘要。"
weight: 99
draft: false
---

> 复制本模板新建 `spec/content/issues/YYYY-MM-DD-<slug>.md`，填写后按状态推进（`open` → `in-progress` → `verified` → `closed`）。

- **状态**：`open`
- **负责人 / 当前棒次**：`AGY` / `Codex` / `Devin` / `Claude Code`
- **关联分支 / 基线 SHA**：`main@<sha>`

## 1. 现象 / 目标

用 2–4 句话描述问题现象（附可复现命令与退出码）或需求目标。

## 2. 影响面与边界

- 涉及包：`internal/probe` / `internal/rule` / `internal/report` / `cmd/kbdiag` / `site/`
- 非目标 / 禁止触碰项：

## 3. Spec 锚点与 Output-First 样本

- 关联规格：`specs/cli-and-contracts.md`、`specs/queries-and-probes.md`
- 4 态输出样本（健康 / 异常 / 权限遮蔽 / 超时部分）：新命令或 L2 钻取必填，单点 Bug 可写预期修复后输出。

## 4. 验证证据与 NOT RUN 项

- 实跑命令与结果：
  - `go vet ./...`
  - `go test -race -count=1 ./...`
  - `barn` V8/V9R2 实测或明确标注 `NOT RUN` 原因

## 5. 跨 Agent 交接摘要

- 当前最新 SHA 与改动文件：
- 已验证项：
- 未验证项 / 待批门槛：
- 下一棒直接入口：
