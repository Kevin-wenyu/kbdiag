---
title: "排查场景"
description: "沿锁链深钻，区分实时 SQL 与累计负载。"
weight: 40
---

先运行 `kbdiag status` 和 `kbdiag check`，核对目标、覆盖与节点角色，再沿一条证据链排查。

- [锁等待：`` `lock --tree` `` → `` `session <pid>` `` → `` `txn` ``]({{< relref "/docs/scenarios/lock-waits" >}})
- [慢 SQL：`` `session waits` `` → `` `sql top` `` → `` `sql show --id=<int64>` ``]({{< relref "/docs/scenarios/slow-sql" >}})

存储与视界问题继续查 `space`、`wal archive`、`ha slots`、`maint vacuum`、`maint freeze`、`object table [name]`；所有场景流程均只读，不自动执行变更。
