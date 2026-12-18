---
title: "使用文档"
description: "面向 KES V8R6 + V9R2 的只读命令行诊断与基线摸底完整说明书。"
weight: 10
type: docs
menus:
  main:
    identifier: docs
    weight: 20
cascade:
  type: docs
---

`kbdiag` 是面向 KingbaseES V8R6 与 V9R2 的只读命令行诊断与基线摸底工具。先用 `kbdiag status` 确认实例身份与基础状态，再用 `kbdiag check` 执行有界十域巡检。

## 阅读路径 {#reading-path}

| 层级 | 文档入口 | 适用场景 |
|---|---|---|
| **上手** | [第一次检查]({{< relref "/docs/get-started" >}}) · [读懂结果]({{< relref "/docs/get-started/reading-results" >}}) | 安装二进制、完成首次巡检，并读懂退出码、JSON 契约与 HTML 报告。 |
| **连接** | [连接与认证]({{< relref "/docs/connection" >}}) | 本地 Unix 套接字与 TCP 回环区别、`KINGBASE_*`/`PG*` 优先级、密码来源与只读护栏。 |
| **排障** | [排查场景]({{< relref "/docs/scenarios" >}}) | 按真实证据链排查锁阻塞与慢 SQL。 |
| **手册** | [命令手册]({{< relref "/docs/reference" >}}) · [命令与参数速查]({{< relref "/docs/cli-reference" >}}) · [命令矩阵]({{< relref "/docs/command-matrix" >}}) | 查阅全部 12 个规范命令、36 条路径、84 项局部参数、兼容迁移表与 175 条实测矩阵用例。 |
| **边界** | [关于 kbdiag]({{< relref "/docs/about" >}}) | 了解支持版本、证据语义与只读安全红线。 |

> [!NOTE] 已实测版本范围
> 四节点主备验证矩阵覆盖 KES V8R6（`V008R006C009B0014`）与 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。
