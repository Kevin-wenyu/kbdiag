---
title: "session: active sessions, PID detail and wait summary"
linkTitle: "session"
description: "List active and blocking sessions, inspect one PID's SQL and locks, or group current wait events."
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

Use this when connections pile up to identify active clients, blockers and their waits.

## Common commands

```bash
kbdiag session
kbdiag session --all --wide
kbdiag session 795860
kbdiag session waits
kbdiag session progress
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/sessions_primary_injected.txt.golden` · `--idle-in-txn-warn 1`

```text
session WARN  primary  system@local  2026-09-26 19:26:45+08
WARN  session 795860 has been idle in transaction for 1s
clients      5 (excl self)  active=1  idle-in-txn=1  idle=3
active_wait  no_wait=0  Timeout:PgSleep=1
other        walsenders=1  background=7
```

## Key signals and next steps

- `--app` and `--state` filter displayed rows only. The summary and JSON still cover the instance. Masked activity can yield UNKNOWN.
- The fixture lowers the idle-in-transaction warning from 300s to 1s. In PID detail, `LAST SQL` shows the previous statement.
- PID detail warns at 10s of lock wait. Follow the blocker PID or run `kbdiag lock --tree`. For idle transactions, follow `txn --xid` only for the owner’s `backend_xid`, never `backend_xmin`.
- `session waits` separates background and idle WAL sender loops from active waits. Use `session progress` to check maintenance jobs.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
