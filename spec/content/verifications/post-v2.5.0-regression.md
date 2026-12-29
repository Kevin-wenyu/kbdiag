---
title: "post-v2.5.0 回归验证台账"
description: "提炼自 e2e/matrix/post-v250-report.md 的 main@be0a5e61 四节点 320/320 全量回归摘要。"
weight: 20
---

> 原始报告路径：`e2e/matrix/post-v250-report.md`（已纳入 Git 跟踪，原位保留）；关联归档见 `docs/chronicle/2026-12-18.md`。

## 1. 基线与指纹

- **验证范围**：post-v2.5.0 回归（验证 `main@be0a5e611f8b38c4c7c34f36667f857b92064349` 于隔离 4 节点 `barn` 实验集群；注：非 `v2.5.0@049cca5` tag 发布当刻证据）
- **生成时间（UTC）**：`2026-12-18T16:06:25Z`（总耗时 `137.7s`）
- **远端二进制（`linux/arm64` SHA-256）**：`307ac6490cf8dbdf499e70df61b93b5857514073200803c03895a4cf0aa6911c`
- **用例指纹（`cases.json` SHA-256）**：`22bcbf4a920b564614ea81da93c4555fa8adabef5c2e8c151d59fc343ad85839`

## 2. MECE 矩阵实测结果（320 / 320 PASS）

| 目标节点 | 通过 | 失败 | KES 构建与架构 |
|---|---:|---:|---|
| `host` | 30 | 0 | 本机 CLI / 参数校验 |
| `v8-primary` (`kes8-node1`) | 120 | 0 | `KingbaseES V008R006C009B0014` (`aarch64`) |
| `v8-standby` (`kes8-node2`) | 25 | 0 | `KingbaseES V008R006C009B0014` (`aarch64`) |
| `v9-primary` (`kes9-node1`) | 120 | 0 | `KingbaseES V009R002C016` (`aarch64`) |
| `v9-standby` (`kes9-node2`) | 25 | 0 | `KingbaseES V009R002C016` (`aarch64`) |
| **合计** | **320** | **0** | Missing: `0` \| Duplicates: `0` \| Unexpected: `0` |

## 3. 伴随收口与 `NOT RUN` 边界

- **伴随验证**：同批 PR #45 同步完成 5 项 V8/V9 故障注入与 7 点零残留校验（见 `docs/chronicle/2026-12-18.md`）。
- **`NOT RUN` 边界（诚实保留）**：
  - `linux/amd64` 真机运行未执行（`barn` 4 节点均为 `aarch64` / `linux/arm64`，`amd64` 经 `GOOS=linux GOARCH=amd64 go vet ./...` 与单测守门）。
  - 破坏性集群停止线分支（`space.disk_full` 真实磁盘打满、`freeze` 2^31 XID 回卷停写线、真实授权过期）按 `docs/PLAN.md` 安全红线继续保持 `L1/L2_only`。
