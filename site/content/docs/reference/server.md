---
title: "server: instance summary, parameters and license"
linkTitle: "server"
description: "Inspect full KES version/mode, changed and pending_restart parameters, and license expiry, MAC, and max connections."
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

Covers instance summary (`server`), non-default / `pending_restart` settings (`server params`), and license validity/binding (`server license`). Read-only: never modifies parameters, reloads configs, or restarts the instance.

## Usage

```bash
kbdiag server
kbdiag server params
kbdiag server params --name work_mem
kbdiag server license
kbdiag server --json
```

## Subcommands & Options

| Command / Option | Effect |
|---|---|
| `server` | Instance identity, connections summary, license summary, and non-default parameter preview |
| `server params` | Full non-default and `pending_restart` parameter list with source files and line numbers |
| `server params --name <name>` | Look up an exact parameter name, including defaults. Blank names return 64. |
| `server license` | License expiry countdown, path, bound MAC, and license connection limit |
| `--json` | Emit structured JSON (`inst.identity`, `inst.info`, `params.changed`, `license.info`) |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)**: `license.expired` (instance keeps running, next restart fails; check primary and standby separately) or `inst.connections` (ordinary-user connection headroom exhausted on `kbdiag server`).
- **WARN (1)** covers `license.expiring` (0–30 days remaining, −2 means perpetual) and `params.pending_restart`. Rollback SQL requires an unmasked value. For masked values the next step is verification only.
- **UNKNOWN (3)** covers probe failure or incomplete settings access, even with no visible changes. Check the available `sys_read_all_settings` or `pg_read_all_settings` role.
- **Privacy note**: `license.dat` path and `mac` print verbatim (`not redacted`); scrub before external sharing.

## Examples (KES V9R2 Primary, excerpt, `COLUMNS=80`)

```text
server  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:52Z)

INST.IDENTITY
-------------
  ok, 1 rows
  full_version=KingbaseES V009R002C016 | server_version_num=120001 |
    database_mode=oracle | role=primary

INST.INFO
---------
  ok, 1 rows
  version=V009R002C016 | start_time=2026-12-06T15:17:09Z | uptime_s=43.4 |
    connections=4 | max_connections=100 | superuser_reserved_connections=3 |
    data_directory=/data/kingbase/data | port=54321 | usable_connections=97
...
```

```text
server params  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:53Z)

PENDING RESTART
---------------
  count : 0

CHANGED
-------
  count : 45 parameters not at their default (sources other than default,
    override and this connection)
  row 1
    name    : archive_command
    setting : exit 0
    source  : configuration file
    file    : kingbase.conf:236
  row 2
    name    : archive_mode
    setting : always
    source  : configuration file
    file    : kingbase.conf:234
  ...
```

```text
server license  OK  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:54Z)

LICENSE
-------
  left            : 168 days
  file            : /data/kingbase/app/KESRealPro/V009R002C016/Server/bin/../../
    license.dat
  product         : KingbaseES
  edition         : -
  version         : V009
  produced on     : 2026-01-14
  validity        : 180
  floating base   : -
  mac             : 00:00:00:00:00:00
  max connections : 0
  KES checks the license only when the instance starts
  note: file path and MAC are shown verbatim (not redacted); scrub before
    sharing
```

## Related Commands

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — run ten-domain patrol including connections and license
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect active backends against `max_connections`
- [`kbdiag status`]({{< relref "/docs/reference/status" >}}) — check instance uptime, primary/standby role, and hosts
