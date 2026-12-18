---
title: "ha：流复制、复制槽与 repmgr 集群"
linkTitle: "ha"
description: "查看高可用综合摘要、内核流复制延迟、复制槽 WAL 保留与 repmgr 集群拓扑。"
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

在一个命令族内查看高可用与复制状态：`ha`（默认综合摘要）、`ha repl`（内核流复制、同步状态与字节/时间延迟）、`ha slots [name]`（复制槽 WAL 保留、`xmin`/`catalog_xmin` 与消费状态）、`ha cluster`（外部 `repmgr` 集群拓扑与事件，默认连接 `esrep` 库）。只读安全：绝不删槽、暂停回放或改动 `repmgr`。

## 用法

```bash
kbdiag ha                                   # 高可用综合摘要（复制、槽、WAL、归档）
kbdiag ha repl                              # 主库下游列表或备库上游/回放延迟
kbdiag ha slots                             # 列出全量复制槽与 WAL 保留量
kbdiag ha slots repmgr_slot_2               # 定点钻取单个复制槽明细
kbdiag ha cluster -d esrep                  # repmgr 集群节点、事件与同步配置核对
kbdiag ha --json
```

## 子命令与常用参数

| 命令 / 参数 | 说明 |
|---|---|
| `kbdiag ha` | 高可用综合摘要（汇总复制、槽、WAL 与归档状态） |
| `kbdiag ha repl` | 主库下游流复制状态（`sys_stat_replication`）或备库接收/回放状态（`sys_stat_wal_receiver`） |
| `kbdiag ha slots [name]` | 复制槽 `restart_lsn` 保留 WAL 体积、`xmin`/`catalog_xmin`、活跃状态及 V9R2 `wal_status`（V8 按版本能力说明） |
| `kbdiag ha cluster` | `repmgr` 节点拓扑、最近事件（`--events-limit`，默认 `20`）与本机 `repmgr.conf` 同步核对（默认 `-d esrep`） |
| `--json` | 输出结构化 JSON（`repl.*`、`slot.list`、`slot.detail`、`cluster.*`） |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：集群节点离线/脑裂、复制槽失效或同步复制中断。
- **`WARN`（`exit=1`）**：`slot.inactive`（非活跃槽滞留 WAL 或拖住 `xmin`）、流复制延迟/回放暂停或 `repmgr` 同步配置漂移。
- **`OK`（`exit=0`）**：流复制正常、复制槽活跃且集群拓扑一致。
- **`UNKNOWN`（`exit=3`）**：`ha cluster` 缺少 `repmgr` 元数据、远程跳过本机 `repmgr.conf`，或 `ha slots <name>` 指定槽位不存在。

## 下一步

- 非活跃复制槽滞留 WAL 或拖住 `xmin`：运行 `kbdiag wal retention` 与 `kbdiag txn --xid=<xmin>`。
- 备库回放暂停或断开：在备库执行 `kbdiag status` 核对上游连接与回放状态。
