---
title: "架构决策"
description: "核心架构决策台账（ADR）与已否决/淘汰方案记录，防止跨会话重复踩坑。"
weight: 30
type: docs
menus:
  main:
    identifier: adr
    weight: 30
cascade:
  type: docs
---

本栏目沉淀 `kbdiag` 的不可妥协架构决策与已否决方案，供所有 Agent 在规划与审查前快速对齐边界。

- [ADR-001：生产只读、lock_timeout 与三层预算]({{< relref "/adr/001-readonly-and-budget" >}})
- [ADR-002：单事实源 Manifest 与双语 CI 门禁]({{< relref "/adr/002-single-manifest-and-ci" >}})
- [ADR-003：已否决与淘汰方案台账]({{< relref "/adr/003-rejected-approaches" >}})
