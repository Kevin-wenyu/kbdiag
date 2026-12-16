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
| `--app`, `--session-user`, `--session-db` | Narrow displayed rows (`OVERVIEW` and JSON remain instance-wide) |
| `--state`, `--wait-type`, `--min-xact-age` | Filter by session state (`active`/`idle`/`idle-in-txn`/`waiting`), wait type, or txn age |
| `--sort xact\|query`, `--limit N`, `--wide` | Control row sorting, display cap, and client/queryid columns |

## Verdict & Reading Output

- **`WARN` (`exit=1`)**: Open `idle in transaction` session `>= 300s` (`--idle-in-txn-warn`), or wait `>= 10s` (`--lock-wait-warn`) on `session <pid>`.
- **`OK` (`exit=0`)**: All visible sessions within configured thresholds.
- **`UNKNOWN` (`exit=3`)**: Non-monitoring roles unable to read other sessions' SQL/waits see `REDACTED` and visible counts rather than fake `0` activity.
- **`session <pid>` / `session waits`**: `session <pid>` labels `idle in transaction` queries `LAST SQL` and prints blocker jump commands; `session waits` separates idle background/`walsender` loops from active waits.

## Example (KES V9 Primary, excerpt)

```text
session  WARN  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    2026-12-06T12:20:44Z)

OVERVIEW
--------
  connected   : 23 client sessions (not counting kbdiag), 1 walsender, 7 background
  states      : active=7, idle-in-txn=3, idle=13
  wait events : Lock=6, Client=3 (excl. idle Client/Activity)
  blocking    : 2 direct blockers -> 5 waiting sessions; 1 session waiting on 2PC
                (sessions verdict judges idle-in-txn only)

BLOCKING FOCUS
--------------
  PID 62626  flyway-migrate     active         (9m 28s) -> blocking 4 (62629,62631,62633,62634) [blocked by 62620]
  PID 62620  bi-export          idle in txn    (9m 28s) -> blocking 1 (62626)
  2PC: 1 session is directly blocked by prepared transaction(s) (run kbdiag txn)

ACTIVE & IN-TXN SESSIONS (10)
-----------------------------
  PID    APP              STATE        XACT    QUERY   STATE_AGE  WAIT                BLOCK
  -----  ---------------  -----------  ------  ------  ---------  ------------------  --------------------
  62620  bi-export        idle in txn  9m 28s  9m 28s  9m 28s     Client:ClientRead   blocking 1
    kbdiag_lab_bi/kbdiag_lab_shop | SELECT count(*) FROM orders WHERE id <= 100
  62626  flyway-migrate   active       9m 28s  9m 28s  9m 28s     Lock:relation       blocking 4; by 62620
    system/kbdiag_lab_shop | ALTER TABLE orders ADD COLUMN IF NOT EXISTS kbdiag_lab_col int
  ...
```

## Related Commands

- [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — expand the full blocking hierarchy and DDL queue predecessors
- [`kbdiag txn`]({{< relref "/docs/reference/txn" >}}) — inspect long open transactions and prepared `2PC` horizons
- [`kbdiag sql`]({{< relref "/docs/reference/sql" >}}) — trace a `queryid` from `session --wide` into cumulative statistics
