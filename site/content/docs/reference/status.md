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
| `-h <host>` | Target host IP/DNS or Unix socket directory (default `/tmp`); TCP skips local disk checks with `COVERAGE` |
| `-p <port>`, `-d <db>`, `-U <user>` | Target port (default `54321`), database (`test`), and user (`system`) |
| `status sample --duration <d>` | Bounded incremental workload sample (`1s..60s`, default `10s`): WAL rate, `sys_stat_database` deltas, and 1s wait-event samples (`profile.window`, `profile.db_delta`, `profile.waits`) |
| `--json` | Emit structured JSON (`inst.info`, `inst.downstreams`, `inst.upstream`, `inst.databases`, `inst.disk`) |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: Ordinary-user connections exhausted, data filesystem `>= 95%` used (`statfs` over local Unix socket), or expired license.
- **`WARN` (`exit=1`)**: Data filesystem `>= 90%`, license `<= 30` days remaining, or standby WAL receiver missing/disconnected/replay paused.
- **`UNKNOWN` (`exit=3`)**: Required probes failed or masked—non-monitoring users who cannot read other sessions see `REDACTED` instead of false `0` activity; remote TCP runs skip local disk cleanly.
- **Standbys**: `REPLICATION` shows upstream host/slot, WAL replay state (`active`/`paused`), and byte lag.

## Example (KES V9 Primary)

```text
status  OK  (KingbaseES V009R002C016, primary, oracle, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T12:20:44Z)

INSTANCE
--------
  uptime      : 4h 35m  (since 2026-12-06 07:45:31)
  data_dir    : /data/kingbase/data  (port 54321)
  connections : 24 / 97  (max 100, reserved 3)
  activity    : 6 active, 6 waiting, 3 idle-in-txn
  license     : 168d remaining

REPLICATION
-----------
  downstreams : 1
  name   address      state      sync   replay_lag
  -----  -----------  ---------  -----  ----------
  node2  10.10.10.22  streaming  async     0 bytes

STORAGE
-------
  databases   : 7, total 26 GB  (largest: oneta_demo 26 GB)
  data_disk   : 31 GB / 128 GB used (24%), 97 GB free
```

## Related Commands

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — run the bounded nine-domain health patrol and offline HTML export
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect active, waiting, or `idle in transaction` connections
- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) / [`kbdiag server`]({{< relref "/docs/reference/server" >}}) — inspect host disk mounts or license/parameter details
