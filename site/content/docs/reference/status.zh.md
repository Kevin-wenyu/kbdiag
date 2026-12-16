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
| `-h <host>` | 主机地址或 Unix socket 目录（默认 `/tmp`）；远程 TCP 跳过本机磁盘并在 `COVERAGE` 注明 |
| `-p <port>`、`-d <db>`、`-U <user>` | 端口（默认 `54321`）、库（`test`）与用户名（`system`） |
| `status sample --duration <d>` | 有界增量负载采样（`1s..60s`，默认 `10s`）：WAL 生成/回放速率、`sys_stat_database` 增量与每秒等待事件采样（`profile.window`、`profile.db_delta`、`profile.waits`） |
| `--json` | 输出结构化 JSON（`inst.info`、`inst.downstreams`、`inst.upstream`、`inst.databases`、`inst.disk`） |

## 判定与输出解读

- **`FAIL`（`exit=2`）**：普通用户连接耗尽、本机数据盘已用 `>= 95%` 或授权已过期。
- **`WARN`（`exit=1`）**：本机数据盘 `>= 90%`、授权剩余 `<= 30` 天，或备库 WAL receiver 缺失/断开/回放暂停。
- **`UNKNOWN`（`exit=3`）**：探针失败或字段被遮蔽；非监控账号看不到他人会话时通过 `REDACTED` 明确标出，不伪报 `0` 活跃。
- **备库视角**：`REPLICATION` 展示上游地址、槽位名、WAL 回放状态（`active`/`paused`）与回放延迟。

## 实测示例（KES V9 主库）

```text
status  OK  (KingbaseES V009R002C016, primary, oracle, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T12:20:44Z)

INSTANCE
--------
  uptime      : 4h 35m  (since 2026-12-06 07:45:31)
  data_dir    : /data/kingbase/data  (port 54321)
  connections : 24 / 97  (max 100, reserved 3)
  activity    : 6 active, 6 waiting, 3 idle-in-txn
  license     : 168d remaining

REPLICATION
-----------
  downstreams : 1
  name   address      state      sync   replay_lag
  -----  -----------  ---------  -----  ----------
  node2  10.10.10.22  streaming  async     0 bytes

STORAGE
-------
  databases   : 7, total 26 GB  (largest: oneta_demo 26 GB)
  data_disk   : 31 GB / 128 GB used (24%), 97 GB free
```

## 关联命令

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — 九域健康巡检并导出离线 HTML 报告
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — 查看活跃、等锁或事务未提交会话
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) / [`kbdiag server`]({{< relref "/docs/reference/server" >}}) — 排查磁盘挂载余量或授权与参数细节
