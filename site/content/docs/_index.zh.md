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
| **排障** | [排查场景]({{< relref "/docs/scenarios" >}}) | 7 篇面向现场症状的排障剧本，覆盖锁阻塞、慢 SQL、磁盘与 WAL、主备复制、清理冻结、连接打满及日常巡检。 |
| **手册** | [命令手册]({{< relref "/docs/reference" >}}) · [命令与参数速查]({{< relref "/docs/cli-reference" >}}) · [命令矩阵]({{< relref "/docs/command-matrix" >}}) | 查阅全部 12 个规范命令、36 条路径、84 项局部参数、兼容迁移表与 175 条实测矩阵用例。 |
| **边界** | [关于 kbdiag]({{< relref "/docs/about" >}}) | 了解支持版本、证据语义与只读安全红线。 |

## 按现场症状快速进入剧本 {#symptoms}

| 现场症状 | 排障剧本 | 起点命令 |
|---|---|---|
| SQL 卡住或 DDL 排队阻塞 | [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}}) | `kbdiag lock --tree` |
| 接口变慢或 CPU/缓冲读飙高 | [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}}) | `kbdiag session waits` |
| 磁盘告警或 `sys_wal` 暴涨 | [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}}) | `kbdiag space` |
| 主备延迟、复制槽滞留或 repmgr 告警 | [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}}) | `kbdiag ha` |
| 死元组积压、autovacuum 滞后或冻结告警 | [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}) | `kbdiag maint` |
| 连接打满或 `idle in transaction` 堆积 | [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}}) | `kbdiag status` |
| 日常巡检、基线采样或陌生库摸底 | [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}}) | `kbdiag check` |

> [!NOTE] 已实测版本范围
> 四节点主备验证矩阵覆盖 KES V8R6（`V008R006C009B0014`）与 V9R2（`V009R002C016`），均为 Oracle 兼容模式（`database_mode=oracle`）。
