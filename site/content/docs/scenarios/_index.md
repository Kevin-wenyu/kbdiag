---
title: "Troubleshooting scenarios"
description: "Follow lock chains and distinguish active SQL from cumulative workload."
weight: 30
---

Start with `kbdiag status` and `kbdiag check`. Verify target identity, coverage and node role, then follow one diagnostic chain.

- [Lock waits: `` `lock --tree` `` → `` `session <pid>` `` → `` `txn` ``]({{< relref "/docs/scenarios/lock-waits" >}})
- [Slow SQL: `` `session waits` `` → `` `sql top` `` → `` `sql show --id=<int64>` ``]({{< relref "/docs/scenarios/slow-sql" >}})

Storage and horizon investigations continue through `space`, `wal archive`, `ha slots`, `maint vacuum`, `maint freeze` and `object table [name]`. No scenario triggers automatic repair.
