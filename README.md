# kbdiag

Read-only CLI diagnostics and baseline inventory for **KingbaseES (KES V8R6 + V9R2)** — one static binary, 12 canonical commands: a verdict, the evidence, and the next step.

**English** | [简体中文](README.zh-CN.md)

[![CI](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/ci.yml/badge.svg)](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/ci.yml)
[![Docs](https://github.com/Kevin-wenyu/kbdiag/actions/workflows/github-pages.yaml/badge.svg)](https://kevin-wenyu.github.io/kbdiag/)
[![Go](https://img.shields.io/badge/Go-1.27.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![KingbaseES](https://img.shields.io/badge/KingbaseES-V8R6%20%7C%20V9R2-1f6feb)](docs/queries.md)

> **Full Documentation & Field Guides**: **[https://kevin-wenyu.github.io/kbdiag/](https://kevin-wenyu.github.io/kbdiag/)**

## Why kbdiag

- **Single static binary, zero host dependencies**: Speaks the KingbaseES wire protocol directly — no `ksql`, Python, or runtime required. Copy one binary to the DB host and run.
- Diagnostics never write to the database. Default inventory uses catalog estimates to avoid taking size-measurement locks on every table. `--exact` and individual object lookups can acquire relation locks. Each connection sets `lock_timeout=500ms`.
- **KES V8R6 & V9R2 adaptive**: Probes server capabilities instead of guessing versions; handles 32-bit/64-bit XIDs, standalone nodes, and `repmgr` primary/standby clusters with honest `UNKNOWN`/`redacted` degradation.

The primary/standby matrix used KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`). Other compatibility modes have not had equivalent matrix testing.

## Install & Quick Start

Download a prebuilt Linux static binary (`linux/amd64` or `linux/arm64`) from [GitHub Releases](https://github.com/Kevin-wenyu/kbdiag/releases), or build from source:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o kbdiag ./cmd/kbdiag
```

Build with Go 1.27.1+ and set `GOARCH=arm64` for Linux ARM64. Check `./kbdiag --version` on the target host. This build prints `dev` without a version injected via `-ldflags`.

Copy `kbdiag` to the database host and run as the `kingbase` OS user (local `/tmp/.s.KINGBASE.54321` socket by default):

```bash
./kbdiag status                                                       # first look: role, connections (incl self), client activity (excl self), lag, local disk
./kbdiag lock --tree                                                  # blocking chains and root blockers
./kbdiag object partition -d app sales.trade --tree --bounds          # catalog-based composite partition tree & bounds
./kbdiag wal retention                                                # slots, archive backlog, and WAL retention
./kbdiag check --html ./patrol.html                                   # bounded 10-domain patrol + zero-JS offline HTML
```

**Exit codes (Nagios convention)**: `0` OK · `1` WARN · `2` FAIL · `3` UNKNOWN · `64` Usage error · `69` Unreachable

In v2.5, `status` also checks long transactions, lock wait duration, a separate WAL filesystem, synchronous replication, slots and archiving. New alerts or missing evidence can change exit codes. Review `status --json` when upgrading monitoring scripts.

## Minimum access

Start with a dedicated read-only login and `CONNECT` on the target database. A name such as `kbdiag_ro` grants no special access. Review the gaps in `redacted[]` and skipped probes before requesting additional access.

- For other users’ activity, consider `sys_monitor`. For restricted settings, check `sys_read_all_settings` or `pg_read_all_settings` where available.
- Request `SELECT` only on required sequences. For repmgr, check access to its database, schema, `repmgr.nodes` and `repmgr.events`.
- Check execution rights on `sys_ls_waldir()` and `sys_ls_archive_statusdir()` separately. Accept partial coverage when access is unnecessary.

Avoid `SUPERUSER` and write privileges. This is a permission checklist. No grant script has been retested for this release.

## Real Output Preview

Captured on KES V9R2 (`kbdiag object partition -d kbdiag_lab_shop xpart_p.audit24_trade --tree --bounds --group-by schema`):

```text
object partition  OK  (primary, system@local, endpoint=/tmp/.s.KINGBASE.54321,
    db=kbdiag_lab_shop, 2026-12-16T04:49:32Z)

PARTITION SUMMARY
-----------------
  roots=1  branches=2  leaves=5  scope=non-system  descendants=all schemas
  Leaf heap estimates only (relpages). Parent/branch pages, indexes and TOAST excluded.
  xpart_p.audit24_trade [root] RANGE (trade_day)
  depth=2 direct=3 level2=4 branches=2 leaves=5 default=true cross_schema=true
  tree=0 bytes  in_scope=0 bytes

PARTITION TREE
--------------
  xpart_p.audit24_trade [root] RANGE (trade_day) direct=3 level2=4 branches=2 leaves=5
    xpart_c.audit24_default [leaf] 0 bytes  DEFAULT
    xpart_c.audit24_feb [branch] LIST (region) direct=2 level2=0 branches=0 leaves=2  FOR VALUES FROM (20260201) TO (20260301)
      xpart_c.audit24_east [leaf] 0 bytes  FOR VALUES IN (1, 2)
      xpart_p.audit24_other [leaf] 0 bytes  DEFAULT
    xpart_p.audit24_jan [branch] HASH (account_id) direct=2 level2=0 branches=0 leaves=2  FOR VALUES FROM (20260101) TO (20260201)
      xpart_c.audit24_h1 [leaf] 0 bytes  FOR VALUES WITH (modulus 2, remainder 1)
      xpart_p.audit24_h0 [leaf] 0 bytes  FOR VALUES WITH (modulus 2, remainder 0)

CAPACITY BY LEAF SCHEMA
-----------------------
  xpart_c  leaves=3  heap=0 bytes
  xpart_p  leaves=2  heap=0 bytes
```

## Commands

<!-- GENERATED:CLI-COMMANDS-EN:START -->
**12** canonical top-level commands across 6 groups (matching `kbdiag --help`):

| Command | Subcommands & Scope | Docs |
|---|---|---|
| `status` | `sample` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/status/) |
| `check` | Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/check/) |
| `session` | `[pid]`, `waits`, `progress` · Triage | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/session/) |
| `lock` | `[pid]` · Triage | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/lock/) |
| `txn` | Triage | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/txn/) |
| `sql` | `top`, `show [signed-int64]` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/sql/) |
| `space` | `db [name]`, `tablespace [name]` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/space/) |
| `object` | `summary`, `table [name]`, `partition [name]`, `index [name]`, `seq [name]` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/object/) |
| `maint` | `summary`, `vacuum`, `freeze` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/maint/) |
| `wal` | `archive`, `checkpoint`, `retention` · Triage | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/wal/) |
| `ha` | `summary`, `repl`, `slots [name]`, `cluster` · Both | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/ha/) |
| `server` | `params`, `license` · Inventory | [Guide](https://kevin-wenyu.github.io/kbdiag/docs/reference/server/) |
<!-- GENERATED:CLI-COMMANDS-EN:END -->

- **Full flags, connection options & compatibility aliases**: [CLI Reference](https://kevin-wenyu.github.io/kbdiag/docs/cli-reference/) · [Command Matrix](https://kevin-wenyu.github.io/kbdiag/docs/command-matrix/)
- **Query catalog, safety red lines & security policy**: [docs/queries.md](docs/queries.md) · [SECURITY.md](SECURITY.md) · [MIT License](LICENSE)
