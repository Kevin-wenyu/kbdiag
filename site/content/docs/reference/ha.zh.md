---
title: "ha：流复制、复制槽与 repmgr 集群"
linkTitle: "ha"
description: "查看高可用综合摘要、内核流复制延迟、复制槽 WAL 保留与 repmgr 集群拓扑。"
weight: 130
aliases: ["/docs/reference/repl/", "/docs/reference/slots/", "/docs/reference/cluster/"]
---

复制落后或角色变化时，对照实际流复制状态和 repmgr 拓扑。

## 常用命令

```bash
kbdiag ha
kbdiag ha repl
kbdiag ha slots
kbdiag ha slots repmgr_slot_2
kbdiag ha cluster -d esrep --events-limit 5
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/ha_summary_primary.txt.golden`

```text
ha OK  primary  system@local  db=esrep  2026-09-27 21:23:05+08

CLUSTER
  nodes=2  active_primaries=1  local=node1 (primary)

REPLICATION
  synchronous_standby_names=ANY 1( node2)  synchronous_commit=remote_apply
  downstreams=1  synchronous_now=1  max_replay_lag_bytes=0 bytes
```

## 关键信号与下一步

- 具名槽的 `wal_status=lost` 判 `FAIL`，`unreserved` 判 `WARN`。核实消费端与起始位点。找不到槽判 `UNKNOWN`。
- 节点离线或脱离、槽不活跃、回放暂停均告警。活跃主库数异常或角色冲突判 WARN，须逐节点核实。
- 同步配置不符或同步候选不足判 WARN。集群元数据不可读可导致 UNKNOWN。
- 普通延迟无统一告警线。即使 `OK` 也要逐个核对下游，最大字节延迟和时间延迟可能来自不同备库。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
