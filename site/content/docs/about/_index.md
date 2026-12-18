---
title: "About kbdiag"
description: "Purpose, supported builds and operating boundaries."
weight: 10
---

## Purpose {#purpose}

kbdiag translates KingbaseES system evidence into a verdict, supporting facts and the next diagnostic command. It serves DBAs, operations teams and automation scripts handling sessions, locks, transaction horizons, workload, storage and replication.

## Runtime and requirements {#requirements}

One static Linux amd64 or arm64 binary connects directly without ksql or a host agent. SQL follows detected capabilities. repmgr is optional for native replication diagnostics.

The primary/standby matrix used KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`). Other compatibility modes have not had equivalent matrix testing.

## Operating boundaries {#boundaries}

Diagnostic connections run read-only with a 500ms lock timeout, bounded execution budget and cancellation. kbdiag never alters data, terminates sessions or runs online `EXPLAIN ANALYZE`. Bounded `--exact` object-size lookups can request relation locks; review the `object` reference before opting in.

`point`, `counter`, `delta` and `estimate` describe different evidence semantics. Missing or masked evidence is always shown explicitly; a visible `FAIL` never hides incomplete coverage. Each command captures a snapshot rather than running continuous monitoring. `check --html` exports a zero-JS, CSP-restricted static file (`0600`) with SQL redacted by default.

## Reference and next step {#next}

Use the command reference to check required privileges, standby behavior, and verdict rules before automation or incident response.

[Run your first check]({{< relref "/docs/get-started" >}})
