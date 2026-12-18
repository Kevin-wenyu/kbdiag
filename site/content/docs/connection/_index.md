---
title: "Connection & authentication"
description: "Connection precedence, Unix socket vs TCP loopback, credentials, timeouts, and safety guardrails."
weight: 20
---

`kbdiag` connects directly to KingbaseES over the wire protocol with a single read-only session. No `ksql` binary or host agent is required.

## Connection defaults and socket vs TCP {#defaults}

| Setting | Default | Behavior |
|---|---|---|
| Host / socket directory | `/tmp` | Local Unix domain socket `/tmp/.s.KINGBASE.<port>` (note `.s.KINGBASE.`, not `.s.PGSQL.`). |
| Port | `54321` | Validated in `1..65535`; invalid port values return exit code `64`. |
| User | `system` | Requires `CONNECT` on the target database; grant `sys_monitor` to remove activity/query masking. |
| Database | `test` | Exception: `kbdiag ha cluster` automatically selects `esrep` unless `-d`/`--dbname` is passed on the CLI. |
| SSL mode | `prefer` | Controlled via `--sslmode` or `PGSSLMODE`. |

> [!IMPORTANT] Local Unix socket vs TCP loopback
> `kbdiag` treats a connection as **local** (`location: "local"`) **only** when `--host` is empty (default `/tmp`) or starts with `/` (a Unix socket directory). Passing `localhost`, `127.0.0.1`, or `::1` uses TCP (`location: "remote"`) and is **never** treated as a local socket. Host-local probes (such as filesystem capacity in `status` / `space` / `check` and local `repmgr.conf` inspection in `ha cluster`) only run over Unix sockets.

## Configuration precedence {#precedence}

For every connection parameter, `kbdiag` resolves values in strict order: **explicit CLI flag > `KINGBASE_*` > `PG*` > built-in default**. Empty environment variables are skipped (first non-empty value wins).

| Parameter | 1. CLI flag | 2. `KINGBASE_*` | 3. `PG*` | 4. Default |
|---|---|---|---|---|
| Host / socket dir | `-h`, `--host` | `KINGBASE_HOST` | `PGHOST` | `/tmp` |
| Port | `-p`, `--port` | `KINGBASE_PORT` | `PGPORT` | `54321` |
| User | `-U`, `--user` | `KINGBASE_USER` | `PGUSER` | `system` |
| Database | `-d`, `--dbname` | `KINGBASE_DATABASE` | `PGDATABASE` | `test` (`esrep` on `ha cluster` when `-d` is omitted) |
| SSL mode | `--sslmode` | *(not read)* | `PGSSLMODE` | `prefer` |
| Password | `-W`, `--password` | `KINGBASE_PASSWORD` | `PGPASSWORD` | `~/.pgpass` / `PGPASSFILE` |

Allowed `--sslmode` / `PGSSLMODE` values (6 modes): `disable`, `allow`, `prefer`, `require`, `verify-ca`, `verify-full`. Any other non-empty value fails with exit code `64`.

> [!NOTE] `ha cluster` database override
> `KINGBASE_DATABASE` and `PGDATABASE` do **not** override `ha cluster`'s automatic `esrep` lookup. Pass `-d <db>` explicitly when repmgr metadata resides in a non-default database.

## Password sources {#passwords}

{{< tabs group="auth" default="tty" >}}
{{< tab label="Interactive (-W)" value="tty" >}}
Pass `-W` (or `--password`) to prompt for a password without echo:

```bash
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W status
```

- Argument and flag validation runs **before** prompting, so invalid CLI usage exits `64` without waiting for input.
- `-W` requires an interactive TTY (`stty -echo`). In non-interactive shells, cron jobs, or CI pipelines, `-W` fails immediately with exit code `64` and instructs you to use `KINGBASE_PASSWORD` or `PGPASSWORD`.
- Interrupting (`SIGINT`/`SIGTERM`) or hitting `--total-timeout` while waiting at the prompt exits with code `3` (`UNKNOWN`).
{{< /tab >}}
{{< tab label="Environment variables" value="env" >}}
For non-interactive scripts, set `KINGBASE_PASSWORD` (checked first) or `PGPASSWORD`:

```bash
KINGBASE_PASSWORD='<secret>' kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test check
```

Never place passwords in command-line arguments or commit them into scripts. `--debug` never prints passwords or DSNs.
{{< /tab >}}
{{< tab label=".pgpass / PGPASSFILE" value="pgpass" >}}
When neither `-W` nor a password environment variable is provided, `kbdiag` resolves credentials through `~/.pgpass` (or the file pointed to by `PGPASSFILE`; `0600` permissions are strongly recommended for security, though the underlying `pgpassfile` reader does not itself enforce the `0600` mode bit):

```text
# hostname:port:database:username:password
localhost:54321:test:kbdiag_ro:secret
10.0.0.12:54321:*:kbdiag_ro:secret
```

When connecting over a local Unix socket (`-h /tmp` or omitted `-h`), `.pgpass` matches entries whose hostname column is `localhost`.
{{< /tab >}}
{{< /tabs >}}

## Timeouts and read-only guardrails {#guardrails}

Every diagnostic connection enforces fixed safety parameters at startup:

| Guardrail | Value | Purpose |
|---|---|---|
| Dial / connect timeout | `5s` | Bounds TCP / socket handshake wait. |
| Per-query timeout (`--timeout`) | `10s` (must be `> 0`) | Sets session `statement_timeout` (sub-millisecond positive values round up to `1ms`, never `0`). |
| Overall deadline (`--total-timeout`) | `30s` (must be `> 0`) | Hard wall-clock deadline for the entire command, including prompts and local I/O. |
| Read-only enforcement | `default_transaction_read_only = on` | Prevents accidental writes at the session level. |
| Lock wait ceiling | `lock_timeout = 500ms` | Prevents metadata lookups from queuing behind busy DDL. |
| Application tag | `application_name = kbdiag` | Makes diagnostic sessions easy to identify in `sys_stat_activity`. |

In addition, `kbdiag` explicitly clears inherited `options` (`PGOPTIONS`) so environment settings cannot weaken read-only mode or timeouts, and clears `ValidateConnect` so `target_session_attrs=read-write` does not conflict with `default_transaction_read_only = on`.

## Local socket candidate hints {#socket-hints}

When a default local connection fails, `kbdiag` may display an advisory hint listing other sockets under `/tmp`:

```text
Hint: local KES socket candidates (unverified): 54322, 54323 (specify -p <port>).
```

This hint is strictly bounded by all six conditions:

1. Neither `-p`/`--port` nor `KINGBASE_PORT`/`PGPORT` was explicitly set.
2. The target port is the default `54321`.
3. The target host is the default `/tmp` (omitted or `/tmp`).
4. The failure is a local `ENOENT` or `ECONNREFUSED` dial error (not a server-side SQL error, timeout, or cancellation).
5. At most **5** unverified `/tmp/.s.KINGBASE.<port>` socket candidates are listed (ascending by port).
6. `kbdiag` **never** auto-connects to a candidate port — you must re-run with `-p <port>`.

## Authentication and signal boundaries {#limits}

> [!WARNING] SCRAM-SM3 is not supported
> This build of `kbdiag` does not include the national-cryptography `SCRAM-SM3` wire authentication protocol. Connecting to an instance that requires `SCRAM-SM3` fails with exit code `69` and prints explicit guidance. Configure MD5 or SCRAM-SHA-256 for the dedicated read-only diagnostic account, or use local `peer` / `trust` over Unix socket where policy permits.

- **Signal cancellation (`SIGINT` / `SIGTERM`)**: Pressing Ctrl+C or sending `SIGTERM` cancels in-flight diagnostic work via context (active SQL queries, password prompts, local `statfs`/file reads, and `status sample` loops, preserving already-completed samples where applicable). The final exit code depends on the interrupted stage and collected evidence rather than always returning `3`: interrupting the `-W` password prompt returns `3`, interrupting during `conn.Open` returns `69`, `conn.Identify` failure returns `3`, and interrupting after entering collection/reporting follows the report verdict and error-handling rules.

## Next steps {#next}

{{< cards >}}
{{< card title="Your first check" link="/docs/get-started/" icon="fa-solid fa-rocket" >}}
Run `status` and `check` over Unix socket or TCP and interpret exit codes.
{{< /card >}}
{{< card title="Read results" link="/docs/get-started/reading-results/" icon="fa-solid fa-file-code" >}}
Inspect JSON fields, verdict precedence, HTML privacy guarantees, and `--debug` output.
{{< /card >}}
{{< card title="Command reference" link="/docs/reference/" icon="fa-solid fa-terminal" >}}
Browse all 12 canonical commands across 6 operational groups.
{{< /card >}}
{{< /cards >}}
