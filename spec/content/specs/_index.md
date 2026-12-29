---
title: "模块规格"
description: "按模块拆分的 3–6 KiB 活规格索引，冷启动 Agent 直奔目标模块，不必通读 82 KiB 全文。"
weight: 20
type: docs
menus:
  main:
    identifier: specs
    weight: 20
cascade:
  type: docs
---

本栏目将 `docs/PRD.md`（82 KiB）、`docs/engineering.md` 与 `docs/queries.md` 按研发模块拆为轻量活索引页，方便 Agent 在读取预算内快速定位契约边界；`docs/` 顶层 4 文件原位保留作为全量基准与 CI 守门数据源。

- **包边界与能力探测**：[架构与包边界]({{< relref "/specs/architecture" >}})（锚定 `docs/engineering.md`）
- **命令树与输出契约**：[CLI 与输出契约]({{< relref "/specs/cli-and-contracts" >}})（抽自 `docs/PRD.md §3–§5`）
- **探针与 SQL 规范**：[探针矩阵与 SQL 四关]({{< relref "/specs/queries-and-probes" >}})（锚定 `docs/queries.md`）
- **场景追溯**：[DS 故障场景对照]({{< relref "/specs/ds-scenarios" >}})（抽自 `docs/PRD.md §11`）
