---
title: "Documentation"
description: "Start, connect safely, diagnose incidents, and look up all 12 canonical commands on KES V8R6 + V9R2."
weight: 10
type: docs
menus:
  main:
    identifier: docs
    weight: 20
cascade:
  type: docs
---

`kbdiag` is a read-only CLI diagnostic and inventory tool for KingbaseES V8R6 and V9R2. Start with `kbdiag status` for an instant instance overview, then run `kbdiag check` for a bounded ten-domain health patrol.

## Reading path {#reading-path}

| Layer | Guide | Best for |
|---|---|---|
| **Start** | [Your first check]({{< relref "/docs/get-started" >}}) · [Read results]({{< relref "/docs/get-started/reading-results" >}}) | Installing `kbdiag`, running your first patrol, and reading JSON / HTML / exit codes. |
| **Connect** | [Connection & authentication]({{< relref "/docs/connection" >}}) | Unix socket vs TCP loopback, `KINGBASE_*`/`PG*` precedence, `.pgpass`, and read-only guardrails. |
| **Triage** | [Troubleshooting scenarios]({{< relref "/docs/scenarios" >}}) | Step-by-step incident chains for lock waits and slow SQL. |
| **Reference** | [Command reference]({{< relref "/docs/reference" >}}) · [CLI reference]({{< relref "/docs/cli-reference" >}}) · [Command matrix]({{< relref "/docs/command-matrix" >}}) | All 12 canonical commands, 36 routes, 84 scoped flags, compatibility migrations, and 175 verified matrix cases. |
| **Boundaries** | [About kbdiag]({{< relref "/docs/about" >}}) | Supported builds, evidence semantics, and safety red lines. |

> [!NOTE] Supported builds
> The 4-node primary/standby validation matrix covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`).
