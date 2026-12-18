---
title: "server: instance summary, parameters and license"
linkTitle: "server"
description: "Inspect full KES version/mode, changed and pending_restart parameters, and license expiry, MAC, and max connections."
weight: 170
aliases: ["/docs/reference/inst/", "/docs/reference/params/", "/docs/reference/license/"]
---

Before a restart, check the instance version, pending settings and license on each node.

## Common commands

```bash
kbdiag server
kbdiag server params
kbdiag server params --name work_mem
kbdiag server license
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/inst_summary_primary.txt.golden`

`mode=pg` is fixture data. The primary/standby matrix used Oracle mode.

```text
server UNKNOWN  primary  system@local  2026-09-27 21:20:09+08
UNKNOWN  parameters: masked=1

INSTANCE
  version     : KingbaseES V009R002C016
  mode        : pg
  role        : primary
```

## Key signals and next steps

- Expired licenses trigger `FAIL` and can prevent restart. Remaining days from 0 through 30 warn. A value of `-2` means permanent.
- The overview also fails when ordinary users run out of connections. Check available slots.
- For `params.pending_restart` warnings, check the source file and line. Rollback SQL requires visible values.
- Masked settings can yield `UNKNOWN` even with no visible changes. Check whether `sys_read_all_settings` or `pg_read_all_settings` is available.
- Redact the license path and MAC before sharing. Both appear in plain text.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
