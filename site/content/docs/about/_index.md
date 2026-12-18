---
title: "About kbdiag"
description: "Product positioning, supported KES builds, read-only guardrails, and evidence semantics."
weight: 60
---

## Positioning {#purpose}

`kbdiag` is a read-only CLI diagnostic and baseline inventory tool for KingbaseES (V8R6 and V9R2). During incidents it follows evidence chains to bottlenecks and root causes; during routine reviews it inventories capacity, configuration drift, and structural risks with low-lock defaults and bounded execution budgets.

## Runtime and verified matrix {#requirements}

- **Zero database-client dependencies**: single static Linux `amd64` or `arm64` binary connecting directly over the wire protocol — no `ksql` or host agent required (interactive `-W` password prompting invokes system `stty` to disable terminal echo).
- **Capability-driven SQL**: queries adapt to detected server capabilities (`Identify`) instead of guessing from version strings. Native streaming replication diagnostics do not require `repmgr`.
- **Verified builds**: the 4-node primary/standby matrix covers KES V8R6 (`V008R006C009B0014`) and V9R2 (`V009R002C016`) in Oracle compatibility mode (`database_mode=oracle`). Other compatibility modes have not received equivalent matrix verification.

## Operating boundaries and safety red lines {#boundaries}

> [!IMPORTANT] Strict read-only & zero auto-repair
> Every diagnostic session forces `default_transaction_read_only = on`, `lock_timeout = 500ms`, a single connection, and a full-lifecycle `--total-timeout` with `SIGINT`/`SIGTERM` cancellation. `kbdiag` never writes data, terminates or cancels backends, or runs online `EXPLAIN ANALYZE`.

- **Relation-lock boundaries on `object`**: `object` summary and list commands estimate sizes from catalogs by default without acquiring per-table locks; enabling bounded `--exact` (default budget `20`) can acquire `AccessShareLock`. As explicit exceptions, named single-table lookup (`kbdiag object table <name>`) queries exact sizes and index definitions by default (pass `--catalog-only` to skip), and named single-index lookup (`kbdiag object index <name>`) calls `pg_get_indexdef` by default — both can acquire relation locks (bounded by `lock_timeout = 500ms`). Review the [`object` reference]({{< relref "/docs/reference/object" >}}) before running these on busy systems.
- **Honest degradation**: `skipped` or `error` probes never report `OK`; role/transport mismatches use `not_applicable`; permission masking is recorded in `redacted[]`; partial gaps never hide a confirmed `WARN` or `FAIL` in the same report.
- **Three separated bounds**: collection budgets (`--timeout`, `--total-timeout`, `--exact-budget`, `lock_timeout`), display caps (`--limit` + `truncated`), and rule evaluation scopes are kept strictly separate — `--limit` never narrows rule evaluation.
- **Evidence semantics**: `point` (instant snapshot), `counter` (cumulative since reset), `delta` (short-window rate in `status sample`), and `estimate` (catalog-based size/count) are never conflated. Each run captures a point-in-time snapshot rather than acting as a daemon.
- **Offline HTML & `--debug` boundaries**: `check --html` exports a zero-JS, CSP-restricted static file (`0600` atomic write) with SQL redacted by default; `--debug` logs only a strict metadata whitelist to stderr.

## Next steps {#next}

{{< cards >}}
{{< card title="Your first check" link="/docs/get-started/" icon="fa-solid fa-rocket" >}}
Install `kbdiag` and run your first `status` and `check` patrol.
{{< /card >}}
{{< card title="Connection & authentication" link="/docs/connection/" icon="fa-solid fa-plug" >}}
Review Unix socket vs TCP rules, env var precedence, and safety guardrails.
{{< /card >}}
{{< card title="Command reference" link="/docs/reference/" icon="fa-solid fa-terminal" >}}
Inspect all 12 canonical commands, scope rules, and compatibility migrations.
{{< /card >}}
{{< /cards >}}
