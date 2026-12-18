---
title: "check: ten-domain health patrol"
linkTitle: "check"
description: "Run a bounded read-only ten-domain health check and export a self-contained offline HTML report."
weight: 20
---

## Purpose {#purpose}

`kbdiag check` executes a bounded, read-only ten-domain health patrol without scanning user table sizes, sorting `FAIL` findings to the top and explicitly reporting per-domain coverage. It can also export an offline, zero-JS static HTML report (`--html`).

## Common commands {#commands}

```bash
# Run the bounded ten-domain health check
kbdiag check

# Export a zero-JS offline HTML patrol report (SQL redacted by default)
kbdiag check --html ./patrol.html

# Export HTML with raw SQL included (credentials and secret GUCs still redacted)
kbdiag check --html ./patrol-raw.html --html-raw-sql

# Emit JSON to stdout and write HTML from the same snapshot
kbdiag check --json --html ./patrol.html
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag check` | `--html` | — | Write an offline zero-JS static HTML report (`0600` atomic write; rejects symlinks and directories; SQL redacted by default). |
| `kbdiag check` | `--html-raw-sql` | `false` | Include raw SQL in `--html` output (still redacts credentials and secret GUCs). Ignored when `--html` is not set (no HTML written). |

## Ten bounded domains {#domains}

| # | Domain | Probes | Drill-down command |
|---|---|---|---|
| 1 | `connections` | `inst.info` | `kbdiag session` |
| 2 | `license` | `license.info` | `kbdiag server license` |
| 3 | `disk` | `space.disk`, `space.wal` | `kbdiag space` |
| 4 | `replication` | `inst.downstreams`, `inst.upstream`, `repl.sync`, `repl.replay` | `kbdiag ha repl` |
| 5 | `slots` | `slot.list` | `kbdiag ha slots` |
| 6 | `archive` | `archive.status`, `archive.ready` | `kbdiag wal archive` |
| 7 | `freeze` | `freeze.databases`, `freeze.limits` | `kbdiag maint freeze` |
| 8 | `locks` | `lock.list` | `kbdiag lock` |
| 9 | `txn` | `session.activity`, `txn.prepared` | `kbdiag txn` |
| 10 | `indexes` | `obj.indexes` (`LIMIT 1` single witness across all schemas) | `kbdiag object index --invalid --all-schemas` |

## Real output and field guide {#output}

```text
check FAIL  primary  system@local  2026-09-27 21:20:09+08
FAIL  the license has expired: the instance keeps running, but it will not start again after a restart
WARN  PID 7 reached the lock wait threshold

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 1 FAIL, 1 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing

DOMAIN MATRIX
  DOMAIN       STATUS  VERDICT  DRILLDOWN
  connections  ok      OK       kbdiag session
  license      ok      FAIL     kbdiag server license
    the license has expired: the instance keeps running, but it will not start again after a restart
  disk         ok      OK       kbdiag space
  replication  ok      OK       kbdiag ha repl
  slots        ok      OK       kbdiag ha slots
  archive      ok      OK       kbdiag wal archive
    archive.ready=0
  freeze       ok      OK       kbdiag maint freeze
  locks        ok      WARN     kbdiag lock
    session 7 has waited 25s for AccessExclusiveLock on public.orders, blocked by 8
  txn          ok      OK       kbdiag txn
  indexes      ok      OK       kbdiag object index --invalid --all-schemas

NEXT
  kbdiag server license
  kbdiag session 8  # what the blocking session is doing
  kbdiag lock
  SELECT sys_reload_license('<new license.dat>')
    # do not restart this instance before the new license is loaded; the license itself comes from the vendor's sales;
    # or sys_ctl reload_license <file> (V8R6) / sys_ctl -D <data> reload_license -L <file> (V9); the KES FAQ says no
    # restart is needed, not tried by kbdiag: check with the verify step
  SELECT get_license_validdays()  # after the new license.dat is in place: -2 is permanent, else the days left
```

- **`recovery : unverified`**: reminds operators that `check` inspects live instance evidence only and does not prove backup restorability.
- **`NEXT`**: mixes read-only verification commands/SQL (`kind: "verify"`) and manual remediation SQL (`kind: "fix"`) — `kbdiag` never executes them automatically.

## Verdict rules and thresholds {#rules}

- Evaluates each domain with its respective rule module (`inst.connections`, `license`, `space.disk_full` `< 1 WAL segment`, `repl`, `slots`, `archive`, `freeze.database_age`, `lock.waiting`, `txn.long`/`txn.prepared` + `session.idle_in_txn`, and `obj.index_invalid`).
- Final report verdict obeys `FAIL > WARN > UNKNOWN > OK`. Findings are sorted with `FAIL` first; any domain lacking required evidence sets `UNKNOWN` without masking confirmed `FAIL`/`WARN`.
- **`indexes` single-witness bound**: `check` queries `not indisvalid or not indisready` with `LIMIT 1` across all schemas to stay fast. When `indexes` reports `WARN`, run `kbdiag object index --invalid --all-schemas` for the full list.

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] Remote TCP, HTML export, and timeout behavior
> - **Remote TCP / loopback (`disk` domain)**: `space.disk` is `not_applicable` over TCP, so `check` always marks the `disk` domain `UNKNOWN` on remote connections (including `localhost`/`127.0.0.1`/`::1`).
> - **`--html` write failure**: stdout output is written first; if `--html <file>` fails (symlink, directory, permission denied, disk full), `kbdiag` prints an error to stderr and exits with code **`3`** (`UNKNOWN`).
> - **`--html-raw-sql` alone**: passing `--html-raw-sql` without `--html <file>` writes no HTML file.
> - **Combining `--json --html <file>`**: outputs JSON to stdout and writes the HTML file from the same collected snapshot.
> - **Deadline stop**: if `--total-timeout` expires mid-patrol, `kbdiag` stops launching new probes and marks unrun domains `UNKNOWN`.

## JSON operation ID {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag check` | `check` |

## Related playbooks {#scenarios}

- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [Lock waits & blocking chains]({{< relref "/docs/scenarios/lock-waits" >}})
- [Slow SQL & workload analysis]({{< relref "/docs/scenarios/slow-sql" >}})
- [Disk growth & WAL buildup]({{< relref "/docs/scenarios/disk-and-wal" >}})
