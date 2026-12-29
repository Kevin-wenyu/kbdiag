---
title: "v2.5.1 失效边界实测体检（4 类坏场景）"
description: "在不改代码前提下用 4 类真实坏场景敲打 kbdiag，建立真实失效体感并沉淀后续修复单。"
weight: 10
draft: false
---

- **状态**：`open`
- **负责人 / 当前棒次**：`Kevin`（执行前可派发 `AGY` / `Codex` 接棒）
- **关联分支 / 基线 SHA**：`chore/spec-oink-site`（基于 `main@56435d3`，合入后回填实际 merge SHA）

## 1. 现象 / 目标

当前 `kbdiag` 已通过 `v2.5.0` 发布与 `barn` 320/320 回归，但对真实生产环境中的**失效边界**仍缺乏体感。本单只做只读摸底，不改功能代码，重点回答：**在什么情况下 `kbdiag` 会误报、漏报、满屏 `UNKNOWN`、卡超时或给出误导建议？**

## 2. 影响面与边界

- 涉及命令面：`status`、`check`、`session`、`lock`、`txn`、`space`、`wal`、`ha`、`server`
- 4 类必测坏场景：
  1. **最小权限 / 缺 `sys_monitor` 只读账号**：核查 `redacted[]` / `skipped` 是否诚实、是否掩盖真 `FAIL`/`WARN`。
  2. **锁竞争 / 长事务 / 超短 `--total-timeout`**：核查 `lock_timeout=500ms` 与总预算耗尽后的降级输出是否可理解。
  3. **非 `oracle` 兼容模式或另一 KES 小版本**：核查视图列、函数签名、OID 与 `interval` 格式是否触发报错。
  4. **备库 / 异常复制拓扑**：多备库、无槽备库、非 `repmgr` 部署下 `ha` 与 `wal` 判断是否准确。
- 非目标 / 禁止触碰项：本单阶段不新增命令、不改动生产库配置、不执行写修复或 `EXPLAIN ANALYZE`。

## 3. Spec 锚点与 Output-First 样本

- 关联规格：[CLI 与输出契约]({{< relref "/specs/cli-and-contracts" >}})、[探针矩阵与 SQL 四关]({{< relref "/specs/queries-and-probes" >}})
- 记录口径：每个翻车点记录 5 项——**复现命令 + 退出码 + 目标环境 + 实际误导输出 + 预期正确行为**。

## 4. 验证证据与 NOT RUN 项

- 实跑命令与结果：`NOT RUN`（待合入 `chore/spec-oink-site` 后在真实 KES 测试/实验环境执行）
- 回填要求：每个确认缺陷另开独立 `issues/YYYY-MM-DD-<slug>.md` 走修复 + 回归测试闭环；本单收口时写入 `spec/content/verifications/`。

## 5. 跨 Agent 交接摘要

- 当前最新 SHA 与改动文件：`main@56435d3` + `chore/spec-oink-site`（未合入；无功能代码改动）
- 已验证项：无（体检尚未启动）
- 未验证项 / 待批门槛：待先修复本分支复核阻塞项并合入 `main`
- 下一棒直接入口：阅读本页 §2，先执行场景 1 与场景 2 并回填真实输出摘要与退出码
