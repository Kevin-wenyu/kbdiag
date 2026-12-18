# kbdiag

Check **KingbaseES (KES V8R6 + V9R2)** from one read-only CLI and trace a warning to the session behind it.

[![Go](https://img.shields.io/badge/Go-1.27.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![KingbaseES](https://img.shields.io/badge/KingbaseES-V8R6%20%7C%20V9R2-1f6feb)](docs/queries.md)

**English** | [简体中文](README.zh-CN.md) · [Quick start](https://kevin-wenyu.github.io/kbdiag/docs/get-started/)

## Install

Linux (amd64/arm64) — download the matching [release](https://github.com/Kevin-wenyu/kbdiag/releases), rename it `kbdiag` and run `chmod +x kbdiag`.

macOS or Linux — from the repository root with Go 1.27.1+, run `CGO_ENABLED=0 go build -o kbdiag ./cmd/kbdiag`.

Verify with `./kbdiag --version`. Local builds default to `dev`.

## First check

On the database host, check the instance, review ten health domains and list sessions.

```bash
./kbdiag status
./kbdiag check
./kbdiag session
```

`10/10` means all domains have evidence. Recovery remains unverified.

Regression fixture excerpt · [check_ok.txt.golden](internal/scenario/testdata/check_ok.txt.golden)

```text
check OK  primary  system@local  2026-09-27 21:20:09+08

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing
```

## Commands

<!-- GENERATED:CLI-COMMANDS-EN:START -->
| Command | Subcommands and mode | Guide |
|---|---|---|
| `status` | `sample` · Both | [Instance health](https://kevin-wenyu.github.io/kbdiag/docs/reference/status/) |
| `check` | Both | [Health report](https://kevin-wenyu.github.io/kbdiag/docs/reference/check/) |
| `session` | `[pid]`, `waits`, `progress` · Triage | [Active sessions](https://kevin-wenyu.github.io/kbdiag/docs/reference/session/) |
| `lock` | `[pid]` · Triage | [Blockers](https://kevin-wenyu.github.io/kbdiag/docs/reference/lock/) |
| `txn` | Triage | [Long transactions](https://kevin-wenyu.github.io/kbdiag/docs/reference/txn/) |
| `sql` | `top`, `show [signed-int64]` · Both | [Costly SQL](https://kevin-wenyu.github.io/kbdiag/docs/reference/sql/) |
| `space` | `db [name]`, `tablespace [name]` · Both | [Disk usage](https://kevin-wenyu.github.io/kbdiag/docs/reference/space/) |
| `object` | `summary`, `table [name]`, `partition [name]`, `index [name]`, `seq [name]` · Both | [Tables and indexes](https://kevin-wenyu.github.io/kbdiag/docs/reference/object/) |
| `maint` | `summary`, `vacuum`, `freeze` · Both | [Vacuum and freeze](https://kevin-wenyu.github.io/kbdiag/docs/reference/maint/) |
| `wal` | `archive`, `checkpoint`, `retention` · Triage | [WAL retention](https://kevin-wenyu.github.io/kbdiag/docs/reference/wal/) |
| `ha` | `summary`, `repl`, `slots [name]`, `cluster` · Both | [Replication](https://kevin-wenyu.github.io/kbdiag/docs/reference/ha/) |
| `server` | `params`, `license` · Inventory | [Settings and license](https://kevin-wenyu.github.io/kbdiag/docs/reference/server/) |
<!-- GENERATED:CLI-COMMANDS-EN:END -->

## Verification & privilege overview

Automated verification runs against KingbaseES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle mode (`database_mode=oracle`). The table below combines two evidence sources: overall V8R6/V9R2 status from [`docs/queries.md`](docs/queries.md) (Column 2) and current role coverage strictly within the MECE matrix (`e2e/matrix/cases.json`) plus the permission-injection suite (`e2e/inject/permissions.sh` / `e2e/v202_test.go`) (Columns 3–5):

- **Ordinary non-monitor (no `sys_monitor`)**: `kbdiag_lab_order` in `e2e/matrix/cases.json` (carries business-table DML grants per `cmd/kbdiag-lab/init_clean.go:208,241`); `kbdiag_inj_ro` in `e2e/inject/permissions.sh:7-11` (dedicated read-only role with explicit `default_transaction_read_only=on`).
- **Monitor (`sys_monitor`)**: `kbdiag_lab_mon` in `e2e/matrix/cases.json`; `kbdiag_inj_monitor` in `e2e/inject/permissions.sh`.
- **Privileged**: `system` (primary and standby where applicable).

In Columns 3–5, `not_run` means **not covered within this `cases.json` + `permissions.sh` scope** (rather than assuming full coverage). Historical VM tests (`e2e/*_test.go`) and [`docs/queries.md`](docs/queries.md) also contain earlier runs using the lab role `kbdiag_ro`.

| Command | V8R6 / V9R2 (`docs/queries.md`) | Ordinary non-monitor (`cases.json`: `kbdiag_lab_order` / `permissions.sh`: `kbdiag_inj_ro`) | Monitor (`cases.json`: `kbdiag_lab_mon` / `permissions.sh`: `kbdiag_inj_monitor`) | Privileged (`cases.json` & `permissions.sh`: `system`) | Privilege & boundary notes |
|---|---|---|---|---|---|
| `status` | `passed` / `passed` | Matrix: `status sample` (`kbdiag_lab_order`, primary); `status` matrix `not_run` | Matrix: `status` (`kbdiag_lab_mon`, standby) | Matrix: `status` (primary), `status sample` (primary/standby) | Local disk/WAL statfs Unix socket only; non-monitor account redacts others' activity |
| `check` | `passed` / `passed` (`disk_full`/freeze stop-line `L1/L2_only`) | Matrix: `not_run`; Inject: `kbdiag_inj_ro` (primary/standby) | Matrix: `kbdiag_lab_mon` (standby); Inject: `kbdiag_inj_monitor` (primary/standby) | Matrix: primary; Inject: primary/standby | Non-monitor account redacts activity & skips `archive.ready`; remote TCP marks disk `not_applicable` |
| `session` | `passed` (`session`, `waits`); `smoke_ok` (`progress`) | Matrix: `session <pid>` (`kbdiag_lab_order`, primary); `waits`/`progress` `not_run` | Matrix: `session`, `waits`, `progress` (`kbdiag_lab_mon`, primary) | Matrix: `session`, `progress` (primary); `waits`, `progress` (standby) | Cross-user SQL/waits/progress need `sys_monitor`; non-monitor account records `redacted[]` |
| `lock` | `passed` / `passed` | `not_run` | Matrix: `lock <pid> --tree` (`kbdiag_lab_mon`, primary) | Matrix: `lock` (primary) | V8 `wait_s` needs `sys_monitor`; V9R2 reads `waitstart`; edge probe caps at 50 waiters |
| `txn` | `passed` / `passed` (V9R2 slotless `backend_xmin` unit-test only) | `not_run` | Matrix: `txn --gid` (`kbdiag_lab_mon`, primary) | Matrix: `txn` (primary/standby) | Standby `txn.prepared` is `not_applicable`; non-monitor account hides others' SQL/state |
| `sql` | `passed` / `passed` | Matrix: `sql top`, `sql show` (`kbdiag_lab_order`, primary); Inject: `sql show` (`kbdiag_inj_ro`, primary/standby) | Matrix: `not_run`; Inject: `sql show` (`kbdiag_inj_monitor`, primary/standby) | Matrix: `sql`, `sql top`, `sql show` (primary); Inject: primary/standby | Needs `sys_stat_statements`; non-monitor account hides others' query text and active SQL |
| `space` | `passed` / `passed` (`disk_full` `L1/L2_only`) | `not_run` | `not_run` | Matrix: `space`, `db`, `tablespace` (primary) | Local disk Unix socket only; `sys_ls_waldir()` & tablespace size degrade on missing grants |
| `object` | `passed` (`summary`/`table`/`partition`/`index`); `smoke_ok` (`seq`) | Matrix: `not_run`; Inject: `object` (`kbdiag_inj_ro`, primary/standby) | Matrix: `not_run`; Inject: `object` (`kbdiag_inj_monitor`, primary/standby) | Matrix: all subcommands (primary), `index`/`partition`/`seq` (standby); Inject: primary/standby | Catalog estimates by default; `--exact` & named lookups may take `AccessShareLock`; `seq` checks `SELECT`/`USAGE` |
| `maint` | `passed` (`vacuum`); `smoke_ok` (`freeze`, stop-line `L1/L2_only`) | Matrix: `maint vacuum` (`kbdiag_lab_order`, primary); `summary`/`freeze` `not_run` | `not_run` | Matrix: `maint`, `summary`, `vacuum`, `freeze` (primary); `vacuum`, `freeze` (standby) | Standby `vacuum` tables/progress `not_applicable`; freeze stop-line `L1/L2_only` |
| `wal` | `smoke_ok` / `smoke_ok` | `not_run` | `not_run` | Matrix: `wal`, `archive`, `checkpoint`, `retention` (primary); `wal`, `archive`, `checkpoint` (standby) | `sys_ls_waldir()`, `sys_ls_archive_statusdir()`, `sys_control_checkpoint()` skip on `42501` |
| `ha` | `passed` (`repl`/`slots`); `smoke_ok` (`cluster`) | Matrix: `ha repl`, `ha slots` (`kbdiag_lab_order`, primary); `summary`/`cluster` `not_run` | `not_run` | Matrix: `ha`, `summary`, `repl`, `slots`, `cluster` (primary); `repl`, `slots`, `cluster` (standby) | `ha cluster` needs `esrep` / `repmgr.*` read privileges and primary local `repmgr.conf` |
| `server` | `smoke_ok` / `smoke_ok` (license expiry `L1/L2_only`) | Matrix: `server params` (`kbdiag_lab_order`, primary); `server`/`license` `not_run` | `not_run` | Matrix: `server`, `params`, `license` (primary) | Restricted params need `sys_read_all_settings`/`pg_read_all_settings` or superuser; license expiry `L1/L2_only` |

Details and harness guides: [Query & verification ledger](docs/queries.md) · [Command matrix (EN)](https://kevin-wenyu.github.io/kbdiag/docs/command-matrix/) · [命令矩阵 (ZH)](https://kevin-wenyu.github.io/kbdiag/zh/docs/command-matrix/) · [Lab matrix runner guide](e2e/matrix/README.md) · [Post-v2.5.0 regression report](e2e/matrix/post-v250-report.md)

## Scope and safety

Use a read-only login with `CONNECT`. The CLI can show SQL and literals your account can read. `check --html` hides SQL by default. Inventory uses catalog estimates, but `--exact` and single-object lookups may take relation locks.

The primary/standby matrix covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle mode (`database_mode=oracle`) only.

[Queries and privileges](docs/queries.md) · [Security](SECURITY.md) · [Read results](https://kevin-wenyu.github.io/kbdiag/docs/get-started/reading-results/) · [All flags](https://kevin-wenyu.github.io/kbdiag/docs/cli-reference/)
