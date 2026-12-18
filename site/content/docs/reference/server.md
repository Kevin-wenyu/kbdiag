---
title: "server: instance summary, parameters and license"
linkTitle: "server"
description: "Inspect full KES version/mode, changed and pending_restart parameters, and license expiry, MAC, and max connections."
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

## Purpose {#purpose}

`kbdiag server` summarizes instance identity (version, `database_mode`, uptime), connection capacity, non-default/pending-restart parameters, and license status in one inventory view. Subcommands focus on `server params` (configuration drift & pending restarts) and `server license` (expiration countdown and binding metadata).

## Common commands {#commands}

```bash
# Instance inventory summary (identity, connections, changed params, license)
kbdiag server

# List all non-default parameters and highlight pending_restart drift
kbdiag server params

# Inspect one exact parameter by name (even if it is currently at its default value)
kbdiag server params --name max_connections

# Check license expiry days, bound MAC, and max connection allowance
kbdiag server license
```

## Subcommands and local flags {#flags}

| Command route | Local flag | Default | Description |
|---|---|---|---|
| `kbdiag server` | — | — | Combined instance identity, connection check, changed parameters, and license inventory (`inst.summary`). |
| `kbdiag server params` | `--name` | — | Query one exact parameter name (including parameters at default values; empty/whitespace-only values rejected with exit `64`). |
| `kbdiag server license` | — | — | Report `get_license_validdays()`, expiration status, and license metadata (`license`). |

## Real output and field guide {#output}

```text
server params WARN  primary  system@local  2026-09-27 21:20:09+08
WARN parameter max_connections was changed (kingbase.auto.conf:9) but the instance still runs with 100: the new value
  takes effect only after a restart, the next one included

PARAMETERS  changed=5  pending_restart=1
  Non-default settings visible to this role and database. Session overrides hide configured application_name,
    default_transaction_read_only, lock_timeout and statement_timeout.
  NAME              SETTING      SOURCE                FILE                  PENDING
  max_connections   100          configuration file    kingbase.auto.conf:9  true
    context=kingbase  boot_val=-  reset_val=-
  search_path       app, public  database              -                     false
    context=user  boot_val=-  reset_val=-
  work_mem          64 MB        user                  -                     false
    context=user  boot_val=-  reset_val=-

NEXT
  select sourcefile, sourceline, setting, applied, error from sys_file_settings where name = 'max_connections'
    # the value waiting in the file (needs a superuser)
```

- **Effective session value vs config file value vs `pending_restart`**:
  - `SETTING` shows the **currently active** value in the diagnostic session (`sys_settings`).
  - `PENDING=true` means a configuration file (`kingbase.conf` or `kingbase.auto.conf`) was changed for a restart-only parameter (`context=kingbase` / `postmaster`), so the running instance still uses `SETTING` while the **new** file value will take effect on the next restart.
  - Because `kbdiag` enforces session-level `application_name`, `default_transaction_read_only`, `lock_timeout`, and `statement_timeout`, those four session overrides mask their configured defaults in `sys_settings` (noted directly in the header).

## Verdict rules and thresholds {#rules}

| Finding ID | Level | Trigger condition |
|---|---|---|
| `params.pending_restart` (`server params`, `server`) | `WARN` | Any visible parameter has `pending_restart = true`. |
| `license.expired` (`server license`, `server`) | `FAIL` | `get_license_validdays()` returns `< 0` and `!= -2` (for example `-1`): instance continues running, but the **next restart will fail**. |
| `license.expiring` (`server license`, `server`) | `WARN` | `get_license_validdays()` returns `0..30` (`0` = today, `1` = 1 day, `2..30` = N days). |
| License `OK` | `OK` | `get_license_validdays()` returns **`-2`** (permanent license) or **`> 30`** days. |
| `inst.connections` (`server`) | `FAIL` | `connections >= max_connections - superuser_reserved_connections` (when `usable > 0`). |

## Boundaries and edge cases {#boundaries}

> [!IMPORTANT] Privacy redaction, superuser-only settings, and per-node license checks
> - **Credential redaction in `server params`**: private GUC values and embedded credentials (`password`, `secret`, `token`, `api_key`, URI passwords) are automatically redacted to `<redacted>`. When a parameter's running value is redacted, `kbdiag` omits `ALTER SYSTEM SET` rollback SQL from `NEXT` so no secret placeholder is ever written back.
> - **Restricted-parameter visibility**: roles without superuser or `sys_read_all_settings` / `pg_read_all_settings` privileges cannot see superuser-only parameters (`sourcefile` / `setting` masked in `sys_settings`), recording `redacted[]` and degrading verdict to `UNKNOWN` when no `WARN` exists; querying an invisible parameter by `--name` may return `skipped`. Inspecting waiting file values in `sys_file_settings` requires superuser privileges.
> - **Check license on EVERY node**: license validity is judged independently on **both primary and standby** nodes; always verify `kbdiag server license` on every cluster member before a planned restart or switchover.
> - **Missing license function / NULL value**: if `get_license_validdays()` is unavailable or returns NULL, verdict degrades cleanly to **`UNKNOWN`**.

## JSON operation IDs {#json}

| CLI path | JSON `command` |
|---|---|
| `kbdiag server` | `inst.summary` |
| `kbdiag server params` | `params` |
| `kbdiag server license` | `license` |

## Related playbooks {#scenarios}

- [Routine patrol & baseline inventory]({{< relref "/docs/scenarios/patrol-and-inventory" >}})
- [Connections & session pressure]({{< relref "/docs/scenarios/connections-and-sessions" >}})
- [HA, replication & slots]({{< relref "/docs/scenarios/ha-and-replication" >}})
- [Connection & authentication]({{< relref "/docs/connection" >}}) — understand the four session-level guardrails forced at connect time
- [`check` reference]({{< relref "/docs/reference/check" >}}) — license and connection checks are also included in the ten-domain patrol
