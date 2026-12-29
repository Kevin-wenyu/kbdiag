---
title: "验证台账"
description: "L1–L6 测试分层与 barn 双版本 4 节点发布实测证据沉淀。"
weight: 50
type: docs
menus:
  main:
    identifier: verifications
    weight: 50
cascade:
  type: docs
---

本栏目沉淀 `kbdiag` 的测试分层口径与关键里程碑的真机实测证据，使本地黑板可直接查阅回归结果与 `NOT RUN` 边界，同时保留对 `docs/chronicle/` 与原始审计日志的追溯链。

## 测试分层速览（L1–L6）

| 层级 | 覆盖对象 | 运行位置 |
|---|---|---|
| **L1 规则单测** | `internal/rule` 纯函数表驱动（边界/极值/采集失败必 UNKNOWN）+ fuzz | 本机 / CI |
| **L2 渲染与契约** | JSON 契约、Nagios 退出码、MECE 矩阵覆盖、Manifest 一致性、golden | 本机 / CI |
| **L3 Probe 契约** | 真实 KES SQL 可执行、类型 Scan 与能力降级 | `barn` (`kes8` + `kes9`) |
| **L4 故障注入与矩阵** | `e2e/inject/*.sh` + `kbdiag-lab` + `e2e/matrix/run.py`（SHA-256 校验） | `barn` (`kes8` + `kes9`) |
| **L5 权限与角色矩阵** | 主库 / 备库 / 远程 TCP / 普通账号 / `sys_monitor` / `system` | `barn` (`kes8` + `kes9`) |
| **L6 用户验收** | Kevin 按 `site/` 实战卡抽验并留痕批准 | 用户 |

## 已归档实测台账

- [v2.4.0 发布验证台账]({{< relref "/verifications/v2.4.0-release" >}})（提炼自 `.audit/v240-release/`，320/320 PASS）
- [post-v2.5.0 回归验证台账]({{< relref "/verifications/post-v2.5.0-regression" >}})（提炼自 `e2e/matrix/post-v250-report.md`，`main@be0a5e61` 320/320 PASS）
