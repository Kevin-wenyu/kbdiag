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
kbdiag ha                                   # 集群、复制、槽、WAL 与归档
kbdiag ha repl                              # 主库下游列表或备库上游/回放延迟
kbdiag ha slots                             # 列出全量复制槽与 WAL 保留量
kbdiag ha slots repmgr_slot_2               # 定点钻取单个复制槽明细
kbdiag ha cluster -d esrep                  # repmgr 集群节点、事件与同步配置核对
kbdiag ha --json
```

## 子命令与常用参数

| 命令 / 参数 | 说明 |
|---|---|
| `kbdiag ha` | 汇总集群拓扑、复制、槽、WAL 和归档证据。 |
| `kbdiag ha repl` | 主库下游流复制状态（`sys_stat_replication`）或备库接收/回放状态（`sys_stat_wal_receiver`） |
| `kbdiag ha slots [name]` | 复制槽 `restart_lsn` 保留 WAL 体积、`xmin`/`catalog_xmin`、活跃状态及 V9R2 `wal_status`（V8 按版本能力说明） |
| `kbdiag ha cluster` | `repmgr` 节点拓扑、最近事件（`--events-limit`，默认 `5`）与本机 `repmgr.conf` 同步核对（默认 `-d esrep`） |
| `--json` | 总览含 `cluster.*`、`repl.*`、`slot.list`、WAL 和归档证据。具名槽使用 `slot.detail`。 |

## 判定与输出解读

- **FAIL（2）**：`ha slots <name>` 的 `wal_status=lost`。具名槽为 `unreserved` 时判 WARN。
- **WARN（1）**：槽或节点非活跃、节点脱离、活跃主库数异常、角色或同步配置不符、同步候选不足、回放暂停。疑似脑裂需逐节点核实。
- **OK（0）**：已覆盖范围内没有触发告警。普通复制延迟没有统一告警线。
- **UNKNOWN（3）**：缺少必要证据，例如具名槽未找到或集群元数据不可读。

主库的 `max_replay_lag_bytes` 与 `max_replay_lag_time` 可能来自不同备库。`ha repl` 展示发送端 PID、同步优先级和写入、刷盘延迟。槽详情将负保留字节数按零显示。即使归档状态缺失，仍展示可见的 `.ready` 队列。

## 输出示例

回归测试夹具 `internal/scenario/testdata/ha_summary_primary.txt.golden`

```text
ha OK  primary  system@local  db=esrep  2026-09-27 21:23:05+08

CLUSTER
  nodes=2  active_primaries=1  local=node1 (primary)

REPLICATION
  synchronous_standby_names=ANY 1( node2)  synchronous_commit=remote_apply
  downstreams=1  synchronous_now=1  max_replay_lag_bytes=0 bytes

SLOTS
  count=1  inactive=0  largest_slot_span=0 bytes

WAL & ARCHIVE
  lsn=0/A9128C08  file=0000000300000000000000A9  current_tli=3
  sys_wal=179 files, 2688 MB  max_wal_size=1024 MB  wal_keep=8192 MB
  archive_mode=off  .ready=0

NEXT
  kbdiag ha cluster
  kbdiag ha repl
  kbdiag ha slots
  kbdiag wal
  kbdiag wal archive
```

回归测试夹具 `internal/scenario/testdata/repl_primary.txt.golden`

```text
ha repl OK  primary  system@local  2026-09-27 21:23:05+08

SYNC
  synchronous_standby_names : ANY 1( node2)  (any 1 of node2 must confirm)
  synchronous_commit        : remote_apply
  synchronous now           : 1 (node2)

DOWNSTREAMS
  NAME   ADDRESS         STATE      SYNC       SENT  FLUSHED  REPLAYED  REPLAY_LAG  LAST_REPLY
  node2  192.168.105.11  streaming  quorum  0 bytes  0 bytes   0 bytes           -      1s ago
    pid=1084078  sync_priority=1  write_lag=-  flush_lag=-
  1 downstream; lag columns are bytes/seconds behind this node's position
```

## 下一步

- 非活跃复制槽滞留 WAL 或拖住 `xmin`：运行 `kbdiag wal retention` 与 `kbdiag txn --xid=<xmin>`。
- 备库回放暂停或断开：在备库执行 `kbdiag status` 核对上游连接与回放状态。
