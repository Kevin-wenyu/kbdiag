---
title: "Your first check"
description: "Install kbdiag, run a ten-domain patrol over Unix socket or TCP, read exit codes, and troubleshoot connection errors."
weight: 10
---

Start with `kbdiag status` to verify the target instance, then run `kbdiag check` to inspect ten bounded operational domains in one pass.

{{% steps %}}

### Install `kbdiag` {#install}

Download the static Linux `amd64` or `arm64` binary from [GitHub Releases](https://github.com/Kevin-wenyu/kbdiag/releases), rename it to `kbdiag`, mark it executable, and place it on your `PATH`.

Or build from source on Linux/macOS with Go 1.27.1+:

```bash
CGO_ENABLED=0 go install ./cmd/kbdiag
kbdiag --version
```

Use a dedicated read-only database user with `CONNECT` on the target database. Grant `sys_monitor` so other sessions' SQL and wait details are not masked as `<insufficient privilege>`.

<a id="connection"></a>

### Connect and run your first patrol {#run-check}

{{< tabs group="connect" default="socket" >}}
{{< tab label="Local Unix socket" value="socket" >}}
On the database host, connect through `/tmp/.s.KINGBASE.<port>` so host-local filesystem checks also run:

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test status
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test check
echo $?
```
{{< /tab >}}
{{< tab label="Remote TCP" value="tcp" >}}
From a jump host or workstation, specify the server address and pass `-W` for an interactive password prompt (or set `KINGBASE_PASSWORD` in scripts):

```bash
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W status
kbdiag -h 10.0.0.12 -p 54321 -U kbdiag_ro -d test -W check --html ./patrol.html
echo $?
```

> [!NOTE] Remote TCP skips host-local disk checks
> TCP connections (including `localhost`, `127.0.0.1`, and `::1`) cannot read host filesystems, so `check` marks the `disk` domain `UNKNOWN`.
{{< /tab >}}
{{< /tabs >}}

Check the header first (role, endpoint, database, timestamp), then scan `DOMAIN MATRIX` for alerts and coverage gaps.

### Read the exit code and follow `NEXT` {#exit-codes}

`kbdiag` follows Nagios exit code conventions so scripts and cron jobs can branch cleanly:

| Exit code | Verdict / state | Meaning |
|---|---|---|
| `0` | `OK` | All collected probes passed with no alerts or coverage gaps (also `--help` / `--version`). |
| `1` | `WARN` | At least one warning finding was confirmed (no `FAIL`). |
| `2` | `FAIL` | At least one fatal or critical finding was confirmed. |
| `3` | `UNKNOWN` | No `WARN`/`FAIL`, but evidence is incomplete, masked, timed out, canceled, or `--html` write failed. |
| `64` | Usage error | Invalid command, flag, value range, or `-W` invoked without an interactive TTY. |
| `69` | Connection failure | Could not connect or authenticate (network error, wrong port/password, or unsupported `SCRAM-SM3`). |

Review every command or SQL listed under `NEXT` before running it — `kbdiag` never auto-executes repairs. For example, when `check` flags lock waits, expand the blocking tree and inspect the root blocker:

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test lock --tree
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test session <pid>
```

> [!WARNING] Terminal output vs offline HTML privacy
> Terminal output may display active SQL statements and literals. `kbdiag check --html ./patrol.html` writes a zero-JS, `0600` file with SQL redacted by default — review it before sharing outside your team.

### Troubleshoot connection failures (exit `69` / `64`) {#troubleshoot-connect}

- **Default socket missing (`54321`)**: if you omitted `-p` and `KINGBASE_PORT`/`PGPORT` while connecting to `/tmp`, `kbdiag` prints up to 5 unverified `/tmp/.s.KINGBASE.<port>` candidates and never auto-connects — re-run with `-p <port>`.
- **`-W` in scripts fails with exit `64`**: `-W` requires an interactive TTY; use `KINGBASE_PASSWORD`, `PGPASSWORD`, or `~/.pgpass` instead.
- **`SCRAM-SM3` auth error (exit `69`)**: this build does not include `SCRAM-SM3`; configure `MD5` / `SCRAM-SHA-256` or local `peer`/`trust` for the read-only account.
- See [Connection & authentication]({{< relref "/docs/connection" >}}) for the complete precedence table, `.pgpass` socket matching, and timeout guardrails.

{{% /steps %}}

## Where to go next {#next-check}

- [Read results]({{< relref "/docs/get-started/reading-results" >}}) — JSON envelope, verdict precedence, HTML privacy, `--debug`, and all 34 JSON operation IDs.
- [Connection & authentication]({{< relref "/docs/connection" >}}) — `KINGBASE_*` / `PG*` precedence, timeouts, and safety guardrails.
- [Command reference]({{< relref "/docs/reference" >}}) — All 12 canonical commands across 6 groups, scope rules, and compatibility migrations.
- [Troubleshooting scenarios]({{< relref "/docs/scenarios" >}}) — Step-by-step guides for lock waits and slow SQL.
- [Queries & privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [Security](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)

> [!TIP] Verified KES matrix
> Primary/standby validation covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`).
