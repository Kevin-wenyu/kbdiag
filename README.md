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

## Scope and safety

Use a read-only login with `CONNECT`. The CLI can show SQL and literals your account can read. `check --html` hides SQL by default. Inventory uses catalog estimates, but `--exact` and single-object lookups may take relation locks.

The primary/standby matrix covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle mode (`database_mode=oracle`) only.

[Queries and privileges](docs/queries.md) · [Security](SECURITY.md) · [Read results](https://kevin-wenyu.github.io/kbdiag/docs/get-started/reading-results/) · [All flags](https://kevin-wenyu.github.io/kbdiag/docs/cli-reference/)
