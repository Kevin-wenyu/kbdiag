---
title: "Your first check"
description: "Build, connect, patrol and follow a canonical command."
weight: 30
---

## 1. Prepare and install {#install}

The primary/standby matrix used KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`). Other compatibility modes have not had equivalent matrix testing.

Build with Go 1.27.1+ and use `GOARCH=arm64` for Linux ARM64.

```bash
git clone https://github.com/Kevin-wenyu/kbdiag.git
cd kbdiag
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --match 'v2*' --always)" -o kbdiag ./cmd/kbdiag
scp kbdiag kingbase@db-host:~/kbdiag
```
On the host, use your approved OS account and `chmod +x ~/kbdiag`. Run `~/kbdiag --version` to confirm the binary (builds without `-ldflags "-X main.version=..."` print `dev`).

## 2. Connect {#connection}

Defaults: `-h /tmp`, `-p 54321`, `-d test`, `-U system` (Unix socket `/tmp/.s.KINGBASE.54321`). Precedence is explicit CLI flag > `KINGBASE_*` > `PG*` > default (`KINGBASE_HOST`/`PGHOST`, `KINGBASE_PORT`/`PGPORT`, `KINGBASE_DATABASE`/`PGDATABASE`, `KINGBASE_USER`/`PGUSER`, `KINGBASE_PASSWORD`/`PGPASSWORD`, `PGSSLMODE`). Use `-h <hostname>` for TCP connections, `-W`/`--password` for no-echo TTY password prompts, `--sslmode` to set SSL mode, and `--help` for command help. Passwords are also read from `KINGBASE_PASSWORD`, `PGPASSWORD`, or `~/.pgpass`. `--timeout` bounds each query and `--total-timeout` bounds the whole command. If the server requires `scram-sm3` authentication, kbdiag reports guidance to use a local Unix socket or a compatible authentication channel.

Use an approved monitoring account. `sys_monitor` can reveal fields hidden from ordinary users; a missing privilege is reported, not silently treated as empty. TCP cannot provide local database-host filesystem measurements.

### Minimum access

Start with a dedicated read-only login and `CONNECT` on the target database. A name such as `kbdiag_ro` grants no special access. Review the gaps in `redacted[]` and skipped probes before requesting additional access.

- For other users’ activity, consider `sys_monitor`. For restricted settings, check `sys_read_all_settings` or `pg_read_all_settings` where available.
- Request `SELECT` only on required sequences. For repmgr, check access to its database, schema, `repmgr.nodes` and `repmgr.events`.
- Check execution rights on `sys_ls_waldir()` and `sys_ls_archive_statusdir()` separately. Accept partial coverage when access is unnecessary.

Avoid `SUPERUSER` and write privileges. This is a permission checklist. No grant script has been retested for this release.

## 3. Run {#run-check}

```bash
~/kbdiag status
~/kbdiag check --html ./patrol.html
echo $?
~/kbdiag session
~/kbdiag lock --tree
~/kbdiag sql top
```
The HTML report omits raw SQL and configuration credentials (passwords, connection URIs, env secrets) by default and writes atomically with `0600` permissions. Review it before sharing. See [Read results]({{< relref "/docs/get-started/reading-results" >}}) for output format and exit code details.

## 4. Read exit codes {#exit-codes}

| Code | Meaning |
|---|---|
| 0 | OK within collected scope |
| 1 | WARN: investigate the finding |
| 2 | FAIL: urgent finding in visible evidence |
| 3 | UNKNOWN: required evidence missing or masked |
| 64 | Invalid command or flags |
| 69 | Could not connect |

Read `$?` immediately after the command. WARN/FAIL can coexist with missing coverage; inspect both. Scope and permission gaps remain meaningful even when the exit code is 1 or 2.

## 5. Drill down {#next-check}

Use `lock --tree` then `session <pid>` for blockers; `session waits` for wait distributions; `sql top` then `sql show --id=<int64>` for cumulative workload. `object table [name]`, `maint vacuum` and `maint freeze` inspect the selected database; switch with `-d` for another database.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [All 12 command cards]({{< relref "/docs/reference" >}})
