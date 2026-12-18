---
title: "status：实例概况与短窗采样"
linkTitle: "status"
description: "查看实例版本、角色、复制、会话活跃度、授权、本机磁盘概况与有界短窗采样（status sample）。"
weight: 10
aliases: ["/docs/reference/profile/"]
---

实例变慢时，先确认主备角色、连接余量和复制状态。

## 常用命令

```bash
kbdiag status
kbdiag status sample --duration=10s
kbdiag -h db.example.com -p 54321 -U kbdiag_ro -W status
kbdiag status --json
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/status_primary.txt.golden`

```text
connections  6/97 (max 100, reserved 3, incl self)
clients      0 (excl self)
replication  node2  192.168.105.11  streaming  quorum  replay_gap=0 B
data_disk    7% used  185 GB avail
databases    5  total=382 MB
```

## 关键信号与下一步

- `connections` 包含自身，`clients` 排除自身。普通连接耗尽或授权过期报 FAIL，用 `kbdiag session` 或 `kbdiag server` 核查。
- 本机数据盘和独立 WAL 盘已用达 90% 报 WARN，95% 报 FAIL。TCP 跳过磁盘检查，改在本机运行 `kbdiag space`。
- 可见最老事务满 300 秒报 WARN，权限遮蔽可能隐藏更老的事务，用 `kbdiag txn` 复查。
- 内核支持 `waitstart` 且有活跃会话等锁时，起点缺失会使覆盖标为 UNKNOWN。`max_observed` 只含已测等待，用 `kbdiag lock` 追查。
- 复制告警到主库查 `kbdiag ha repl`，非活跃槽查 `kbdiag ha slots`。归档失败或空操作查 `kbdiag wal archive`，`status --json` 的 `archive_command` 固定为 `null`。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
