---
title: "status: instance overview and short-window sampling"
linkTitle: "status"
description: "Check instance version, role, replication, activity, license, connections, local disk, and bounded workload sampling (status sample)."
weight: 10
aliases: ["/docs/reference/profile/"]
---

First command to run on an instance: one screen showing role, connection headroom, active/waiting sessions, license validity, replication lag and local data-directory disk usage. Read-only: never modifies sessions, settings or data.

## Usage

```bash
kbdiag status                                   # local Unix socket (with disk)
kbdiag status sample --duration=10s             # bounded delta sampling (WAL, DB stats, waits)
kbdiag -h 10.10.10.22 -p 54321 -U system status # remote TCP connection
kbdiag status --json                            # JSON output
```

## Key Options

| Option | Effect |
|---|---|
| `-h <host>` | Target host IP/DNS or Unix socket directory (default `/tmp`); TCP skips local disk checks |
| `-p <port>`, `-d <db>`, `-U <user>` | Target port (default `54321`), database (`test`), and user (`system`) |
| `status sample --duration <d>` | Bounded incremental workload sample (`1s..60s`, default `10s`): WAL rate, `sys_stat_database` deltas, and 1s wait-event samples (`profile.window`, `profile.db_delta`, `profile.waits`) |
| `--json` | Emit structured JSON (`inst.info`, `inst.downstreams`, `inst.upstream`, `inst.databases`, `inst.disk`, `license.info`, `wait.summary`, `repl.downstreams`, `repl.replay`) |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: Ordinary-user connections exhausted, data filesystem `>= 95%` used (`statfs` over local Unix socket), or expired license.
- **`WARN` (`exit=1`)**: Data filesystem `>= 90%`, license `<= 30` days remaining, or standby WAL receiver missing, not streaming, past its message timeout, or replay paused.
- **`UNKNOWN` (`exit=3`)**: Required probes failed or masked—non-monitoring users who cannot read other sessions see `UNKNOWN` instead of false `0` activity; remote TCP runs skip local disk cleanly.
- **Standbys**: `receiver` shows upstream details. `replay` shows whether replay is paused and the local receive-to-replay gap in bytes.

## Reconciling session counts

Connection usage includes kbdiag (incl self). The activity snapshot excludes it (excl self). With full visibility, each client belongs to one state group, `active`, `idle in transaction`, `idle`, or `other`. The last group includes `idle in transaction (aborted)` and `fastpath function call`. Background processes are counted separately.

Only active clients are broken down by native `wait_event_type` and `no_wait`. These counts add up to active. A sample with `no_wait` shows no recorded wait event and says nothing about CPU usage. Run `kbdiag session waits` for event details.

A receiver warning describes this standby only. Run `kbdiag ha repl` on the primary to check other downstreams before assessing failover options.

## Example (KES V8R6 Primary)

```text
status OK  primary  system@local:54321  2026-09-26 18:28:09+08
KES V008R006C009B0014  up=5d20h  license=permanent
data_dir     /home/kingbase/cluster/install/kingbase/data

connections  6/97 ordinary limit (incl self)  max=100 reserved=3
clients      0 (excl self)
replication  node2  streaming  quorum  replay_gap=0 B
data_disk    7% used  185 GB avail
databases    5  total=382 MB
```

## Related Commands

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — run the bounded nine-domain health patrol and offline HTML export
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect active, waiting, or `idle in transaction` connections
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) / [`kbdiag server`]({{< relref "/docs/reference/server" >}}) — inspect host disk mounts or license/parameter details
