---
title: "session: active sessions, PID detail and wait summary"
linkTitle: "session"
description: "List active and blocking sessions, inspect one PID's SQL and locks, or group current wait events."
weight: 30
aliases: ["/docs/reference/sessions/", "/docs/reference/waits/", "/docs/reference/progress/"]
---

Inspect live instance sessions from three angles: `session` (overview and active/blocking list), `session <pid>` (one session's full SQL, waits, and locks), and `session waits` (wait-event distribution). Read-only: never terminates or cancels backends.

## Usage

```bash
kbdiag session                   # overview + active/in-txn/blocking list
kbdiag session --app order-svc   # filter table rows (excludes idle by default)
kbdiag session --all --wide      # include idle/background + client/queryid
kbdiag session 91166             # one PID's SQL, waits, and held/waiting locks
kbdiag session waits             # group active/waiting sessions by wait event
kbdiag session progress          # running VACUUM, CREATE INDEX, CLUSTER, CHECKPOINT progress
```

## Key Options

| Option | Effect |
|---|---|
| `--app`, `--session-user`, `--session-db` | Narrow displayed rows (the summary and JSON remain instance-wide) |
| `--state`, `--wait-type`, `--min-xact-age` | Filter by session state (`active`/`idle`/`idle-in-txn`/`waiting`), wait type, or txn age |
| `--sort xact\|query`, `--limit N`, `--wide` | Control row sorting, display cap, and client/queryid columns |

## Verdict & Reading Output

- **`WARN` (`exit=1`)**: Open `idle in transaction` session `>= 300s` (`--idle-in-txn-warn`), or wait `>= 10s` (`--lock-wait-warn`) on `session <pid>`.
- **`OK` (`exit=0`)**: All visible sessions within configured thresholds.
- **`UNKNOWN` (`exit=3`)**: Non-monitoring roles unable to read other sessions' SQL/waits see the reason above the visible counts.
- **`session <pid>` / `session waits`**: `session <pid>` labels `idle in transaction` queries `LAST SQL` and prints blocker jump commands; `session waits` separates idle background/`walsender` loops from active waits.

`clients` excludes the diagnostic connection. `active_wait` counts active clients by native wait event. `no_wait` means no wait was observed at sampling time. Each SQL line identifies its source as `user@client/db`, with `local` for a local connection. In `BLOCK`, `by` names the blocker and `blocking` counts direct waiters. A lock wait with unknown blockers shows `?`. A dash means no blocking relationship was observed.

`session <pid>` shows the peer application, identity and SQL under `BLOCKING` and `WAITING FOR` when visible. Hidden fields show `?`. Only a non-null `waitstart` gives an exact duration. Read `<=16s (est.)` as an upper bound estimated from `state_change`.

For `session <pid>`, `sql show --id` requires a visible, tracked signed 64-bit query ID. Idle transactions get `txn --xid` only for their own `backend_xid`. A snapshot `backend_xmin` alone cannot identify the owner. Follow `lock --tree` for a root blocker.

## Example (test fixture, `--idle-in-txn-warn 1`)

Regression fixture `internal/scenario/testdata/sessions_primary_injected.txt.golden`

```text
session WARN  primary  system@local  2026-09-26 19:26:45+08
WARN  session 795860 has been idle in transaction for 1s
clients      5 (excl self)  active=1  idle-in-txn=1  idle=3
active_wait  no_wait=0  Timeout:PgSleep=1
other        walsenders=1  background=7

ACTIVE & IN-TXN SESSIONS (2)
  PID     APP                    STATE        XACT  QUERY  STATE_AGE  WAIT               BLOCK
  795860  kbdiag_inj_idle_txn    idle in txn  3s    2s     1s         Client:ClientRead  -
    system@local/test | select txid_current() as kbdiag_last, pg_sleep(1);
  795975  kbdiag_inj_long_query  active       0s    0s     0s         Timeout:PgSleep    -
    system@local/test | select pg_sleep(3600);

TOP SOURCES (4 GROUPS)
  COUNT  ACT  TXN  USER    DB     APP                    CLIENT
  2      0    0    esrep   esrep  internal_rwcmgr        192.168.105.10
  1      1    0    system  test   kbdiag_inj_long_query  local
  1      0    1    system  test   kbdiag_inj_idle_txn    local
  1      0    0    esrep   esrep  internal_rwcmgr        192.168.105.11

NEXT
  kbdiag session 795860
```

## Related Commands

- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — expand the full blocking hierarchy and DDL queue predecessors
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — inspect long open transactions and prepared `2PC` horizons
- [`kbdiag sql`]({{< relref "/docs/reference/sql" >}}) — trace a `queryid` from `session --wide` into cumulative statistics
