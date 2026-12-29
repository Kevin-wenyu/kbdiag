---
title: "DS 故障场景对照"
description: "34 个 DBA 故障场景（DS-01~34）与 8 项旧版能力缺口（GAP-1~8）的命令覆盖索引（抽自 docs/PRD.md §11）。"
weight: 40
---

> 锚定数据源：`docs/PRD.md §11`。每个新命令或能力必须追溯到明确 DS 场景；新增场景须同步登记在 `docs/PRD.md §11`。

## 1. 运行、并发与锁场景（DS-01 ~ DS-15）

| DS | 场景 | 当前对应入口与覆盖边界 |
|---|---|---|
| 01–03 | 连接正常 / 接近 / 打满 FAIL | `status`（`inst.connections` FAIL，满连接下 `system` 走保留连接）、`session`；80% WARN 已取消 |
| 04 | 大量 `idle in transaction` | `session`、`txn`（只读报告，不提供 `kill` 终止） |
| 05–07 | 普通锁等待 / 长事务阻塞 / 多级锁链 | `lock --tree`（10s 下限、多级阻塞链、环路回边、DDL 队列提示）、`txn`、`session <pid>` |
| 08 | 死锁 | 窗口增量统计见 `status sample`（`profile.deadlocks`），历史死锁明细未覆盖 |
| 09 | DDL 被业务事务阻塞 | `lock --tree`（等待中 `AccessExclusiveLock` 标注 DDL 队列） |
| 10–11 | 单条 / 多条并发慢 SQL | `session`、`sql top`（截断提示 `truncated` 修 GAP-4）、`sql show` |
| 12 | 缓存命中率异常 | 累计值见 `table`/`sql top`，增量窗口命中率见 `status sample`（`profile.db_delta`） |
| 13–14 | IO 等待 / CPU 负载异常 | 需本机 OS `/proc` 指标（GAP-8，列入 `v2.6` 候选 `server host`） |
| 15 | 临时文件溢出 | 累计见 `sql top --by temp`，窗口增量见 `status sample`（`profile.temp_spill`）；实时临时文件待 `v2.6` |

## 2. WAL、维护、复制与实例场景（DS-16 ~ DS-34）

| DS | 场景 | 当前对应入口与覆盖边界 |
|---|---|---|
| 16, 22 | WAL 暴涨 / 复制槽堵塞 | `wal`、`wal retention`、`wal archive`、`ha slots`、`space` |
| 17–19 | 死元组 / autovacuum 停滞 / 冻结年龄 | `maint vacuum`、`maint freeze`、`object table`（`[NEXT]` 指向 `txn` / `ha slots`）；纯目录膨胀估算待 `v2.6` |
| 20–21 | 备库复制延迟 / 备库断连 | `ha repl`、`status`（`inst.upstream`）；进程崩溃 vs 网络分区区分（GAP-7）未覆盖 |
| 23–24 | `repmgrd` 异常 / 备库 promote 就绪度 | `ha cluster` 核对 repmgr 元数据与 `repmgr.conf`；`repmgrd` 进程存活与完整 promote 预检未覆盖 |
| 25 | 磁盘或表空间快满 | `space`（可用空间 `< 1 WAL 段` 报 `space.disk_full` FAIL，`L1/L2_only`） |
| 26 | 归档失败 | `wal archive`、`status`（`archive.failing` / `archive.noop`） |
| 27 | 待重启参数 | `server params`（`params.pending_restart`） |
| 28 | 同步备库候选不足 | `ha repl`、`status`（`repl.sync_short` WARN） |
| 29–30 | 对象空间占用 / 单表体检 | `object summary` / `table` / `partition` / `index` |
| 31–33 | 长操作进度 / Checkpoint 过频 / 序列耗尽 | `session progress`、`wal checkpoint`、`object seq`（`seq.exhausted` FAIL） |
| 34 | KES 授权到期 | `server license`、`status`、`check`（到期 FAIL、≤30 天 WARN，`L1/L2_only`） |

## 3. 旧版 8 项能力缺口（GAP）收敛状态

- **已解决**：GAP-1（`lock --tree` 多级阻塞链与 `txn`/`slots` 关联）、GAP-2（锁等待 10s 下限）、GAP-3（DDL 队列标注）、GAP-4（`truncated` 截断提示）、GAP-5（`status sample` 区分窗口增量与累计值）、GAP-6（冻结阈值统一取服务器配置）。
- **待后续版本评估**：GAP-7（备库失联区分进程崩溃与网络分区）、GAP-8（本机 OS `/proc` 实时 CPU/IO 指标，见 `v2.6` 候选）。
