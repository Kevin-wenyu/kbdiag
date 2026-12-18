---
title: "排查场景"
description: "面向 KingbaseES V8R6 与 V9R2 的症状驱动排障剧本：锁阻塞、慢 SQL、磁盘与 WAL、主备复制、清理与冻结、连接打满及日常巡检。"
weight: 30
---

每次排障都建议先用 `kbdiag status` 或 `kbdiag check` 核对目标实例、节点角色与采集覆盖，再按现场症状进入对应剧本。全部剧本均严格只读（强制 `default_transaction_read_only = on`、`lock_timeout = 500ms`），并将只读核验与人工处置明确分离。

## 症状路由表 {#symptom-routing}

| 现场症状 | 对应排障剧本 | 起点命令 |
|---|---|---|
| SQL 长时间卡住、DDL 排队阻塞或 `Lock` 等待飙升 | [锁等待与阻塞链]({{< relref "/docs/scenarios/lock-waits" >}}) | `kbdiag lock --tree` |
| 接口变慢、CPU/IO 飙高或热点 SQL 拖慢实例 | [慢 SQL 与负载分析]({{< relref "/docs/scenarios/slow-sql" >}}) | `kbdiag session waits` |
| 磁盘告警、`sys_wal` 暴涨或归档积压 | [磁盘暴涨与 WAL 堆积]({{< relref "/docs/scenarios/disk-and-wal" >}}) | `kbdiag space` |
| 主备延迟、复制中断、槽位滞留或 repmgr 拓扑异常 | [主备复制、复制槽与集群状态]({{< relref "/docs/scenarios/ha-and-replication" >}}) | `kbdiag ha` |
| 死元组积压、autovacuum 进度慢或冻结年龄告警 | [表清理、膨胀与冻结水位]({{< relref "/docs/scenarios/vacuum-and-freeze" >}}) | `kbdiag maint` |
| 连接池打满、`idle in transaction` 堆积或长事务拖库 | [连接打满与会话排查]({{< relref "/docs/scenarios/connections-and-sessions" >}}) | `kbdiag status` |
| 日常巡检、短时基线采样或接管陌生库首次摸底 | [日常巡检与基线盘点]({{< relref "/docs/scenarios/patrol-and-inventory" >}}) | `kbdiag check` |

> [!IMPORTANT] 始终以顶层 verdict 与退出码为准
> 自动化脚本与值班手册必须读取顶层 `verdict`（`OK` / `WARN` / `FAIL` / `UNKNOWN`）与进程退出码（`0` / `1` / `2` / `3` / `64` / `69`），不要用 `findings[].level` 的最大值反推总体结论。已确认运行告警按 `FAIL > WARN > UNKNOWN > OK` 汇总，但特定覆盖缺口（如备库执行 `object index --unused`）会故意保持顶层 `verdict = UNKNOWN`。详见 [读懂结果]({{< relref "/docs/get-started/reading-results" >}})。
