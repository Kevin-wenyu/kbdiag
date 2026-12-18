---
title: "check: ten-domain health patrol"
linkTitle: "check"
description: "Run a bounded read-only ten-domain health check and export a self-contained offline HTML report."
weight: 20
---

Patrols ten bounded domains in one connection (`connections`, `license`, `disk`, `replication`, `slots`, `archive`, `freeze`, `locks`, `txn`, `indexes`) without scanning user table sizes. Read-only: never modifies sessions, parameters, or objects.

The `indexes` domain checks for the existence of an invalid index. Inspect details with `kbdiag object index --invalid --all-schemas`. The 17 evidence entries feed one derived matrix. Even full coverage leaves `recovery: unverified`.

## Usage

```bash
kbdiag check
kbdiag check --json
kbdiag check --html ./patrol.html
kbdiag check --html ./patrol.html --html-raw-sql
```

## Key Options

| Option | Effect |
|---|---|
| `--html <file>` | Write a static offline HTML report atomically (`0600`, strict CSP, no scripts/CDNs) |
| `--html-raw-sql` | Opt in to raw SQL inside HTML (default redacts SQL columns/fields to `<redacted>`) |
| `--json` | Emit `check.domains` matrix plus all 17 underlying evidence entries and `redacted[]` metadata |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)** / **`WARN` (`exit=1`)**: Any domain triggers a rule finding; `NEXT` prioritizes `FAIL` then `WARN` drilldowns ahead of missing-coverage items so confirmed incidents are never crowded out.
- **`UNKNOWN` (`exit=3`)**: Missing/skipped/error/redacted coverage without a higher-severity finding; failed/skipped probes are listed in top `COVERAGE` and affected domains are summarized under `SUMMARY` (`missing` / `Missing domains`) and wrapped cleanly inside `DOMAIN MATRIX`.
- **`--html` security**: Zero JavaScript/external resources (`script-src 'none'`); HTML preserves non-SQL cells alongside `<redacted>` SQL placeholders and renders `redacted[]` privilege gaps.

## Related Commands

- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — inspect full filesystem mounts and database/tablespace sizes
- [`kbdiag ha repl`]({{< relref "/docs/reference/ha" >}}) / [`kbdiag ha slots`]({{< relref "/docs/reference/ha" >}}) — drill into standby streaming links and slot retention
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) / [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — inspect active sessions, waits, and lock trees
