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

## Example output

`mode=pg` belongs to this fixture only. The verified matrix uses Oracle compatibility mode.

Regression fixture `internal/scenario/testdata/inst_summary_primary.txt.golden`

```text
server UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  parameters: masked=1

INSTANCE
  version     : KingbaseES V009R002C016
  mode        : pg
  role        : primary
  started     : -
  uptime      : -
  connections : 8/100
  data_dir    : -

LICENSE
  left            : permanent
  edition         : Enterprise
  file            : -
  max connections : -

PARAMETERS  changed=1  pending_restart=0
  NAME      SETTING  UNIT  PENDING
  work_mem  64MB     -     false

NEXT
  kbdiag server params
  kbdiag server license
```

## Related Commands

- [`kbdiag check`]({{< relref "/docs/reference/check" >}}) — run ten-domain patrol including connections and license
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) — inspect active backends against `max_connections`
- [`kbdiag status`]({{< relref "/docs/reference/status" >}}) — check instance uptime, primary/standby role, and hosts
