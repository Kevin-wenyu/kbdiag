---
title: "status：实例概况与短窗采样"
linkTitle: "status"
description: "查看实例版本、角色、复制、会话活跃度、授权、本机磁盘概况与有界短窗采样（status sample）。"
weight: 10
aliases: ["/docs/reference/profile/"]
---

登机后的第一条命令，一屏确认实例当前角色、连接余量、会话活跃度、授权期限、主备复制延迟和本机数据盘空间。只读安全：不修改任何会话、参数或数据。

## 用法

```bash
kbdiag status                                   # 本机 socket（含磁盘）
kbdiag status sample --duration=10s             # 有界增量采样（WAL 速率、库统计、等待事件）
kbdiag -h 10.10.10.22 -p 54321 -U system status # 远程 TCP 连接
kbdiag status --json                            # JSON 输出
```

## 常用参数

| 参数 | 说明 |
|---|---|
| `-h <host>` | 主机地址或 Unix socket 目录（默认 `/tmp`）；远程 TCP 跳过本机磁盘 |
| `-p <port>`、`-d <db>`、`-U <user>` | 端口（默认 `54321`）、库（`test`）与用户名（`system`） |
| `status sample --duration <d>` | 有界增量负载采样（`1s..60s`，默认 `10s`）：WAL 生成/回放速率、`sys_stat_database` 增量与每秒等待事件采样（`profile.window`、`profile.db_delta`、`profile.waits`） |
| `--json` | 输出结构化 JSON（`inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk`、`license.info`、`wait.summary`、`repl.downstreams`、`repl.replay`、`status.wal_disk`、`status.lock_wait`、`repl.sync`、`slot.list`、`archive.status`） |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：普通用户连接耗尽、本机数据盘已用 `>= 95%` 或授权已过期。
- **`WARN`（`exit=1`）**：本机数据盘 `>= 90%`、授权剩余 `<= 30` 天，或备库 WAL receiver 缺失、非 streaming、消息超时或回放暂停。
- **`UNKNOWN`（`exit=3`）**：探针失败或字段被遮蔽；非监控账号看不到他人会话时通过 `UNKNOWN` 明确标出，不伪报 `0` 活跃。
- **备库视角**：`receiver` 展示上游信息，`replay` 展示回放是否暂停及本机已接收与已回放 WAL 之间的字节差。

## 如何核对会话数

连接占用包含 kbdiag 自身（incl self）。活动快照排除自身（excl self），只把客户端计入 clients。状态可见时，每个客户端只计一次，分为 `active`、`idle-in-txn`（含 `idle in transaction` 与 `idle in transaction (aborted)`）、`idle` 和 `other`（含 `fastpath function call` 等）。

只对 `active` 按原生 `wait_event_type` 和 `no_wait` 细分，合计等于 active。`no_wait` 表示采样时未见等待事件，不能据此判断 CPU 占用。用 `kbdiag session waits` 查看事件明细。

备库接收异常只反映这台备库的观测。到主库执行 `kbdiag ha repl` 核对其他下游，再判断是否有备库可接管。

## v2.5 新增检查

**升级后，原来返回 OK 的监控可能改变退出码。** 必需证据缺失时返回 UNKNOWN，已有 WARN 或 FAIL 时保留最高告警。

- **长事务**。查看 `wait.summary.meta` 下的 `oldest_xact_s` 和 `oldest_xact_state`。仅统计可见客户端，权限受限时可能还有更老的事务。满 300 秒触发 `status.oldest_xact`（WARN），用 `kbdiag txn` 定位。
- **锁等待**。仅当内核支持 `waitstart` 且有活跃客户端等锁时查询 `status.lock_wait`。部分时间缺失时 `max_observed` 仅表示可见最大值，全缺时长未知，两者都记为 UNKNOWN。用 `kbdiag lock` 查阻塞链。
- **WAL 盘**。`status.wal_disk` 仅检查本机独立 WAL 文件系统，已用达 90% 报 WARN，达 95% 报 FAIL。与数据目录同盘时只判一次，远程连接跳过本机磁盘。
- **复制与归档**。同步候选不足、非活跃槽、最近一次归档失败或识别到空操作命令（如 `true`）可触发 WARN。用 `kbdiag ha repl`、`kbdiag ha slots` 或 `kbdiag wal archive` 核实。`status` 输出中 `archive_command` 固定为 `null`，不能据此推断配置为空。此命令不扫描 `.ready` 队列或 WAL 文件。

## 输出示例

回归测试夹具 `internal/scenario/testdata/status_primary.txt.golden`

```text
status OK  primary  system@local:54321  2026-09-26 18:28:09+08
KES V008R006C009B0014  up=5d20h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data

connections  6/97 (max 100, reserved 3, incl self)
clients      0 (excl self)
replication  node2  192.168.105.11  streaming  quorum  replay_gap=0 B
data_disk    7% used  185 GB avail
databases    5  total=382 MB
```

## 关联命令

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — 十域健康巡检并导出离线 HTML 报告
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 查看活跃、等锁或事务未提交会话
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) / [`kbdiag server`]({{< relref "/docs/reference/server" >}}) — 排查磁盘挂载余量或授权与参数细节
