---
title: "check: nine-domain health patrol"
linkTitle: "check"
description: "Run a bounded read-only nine-domain health check and export a self-contained offline HTML report."
weight: 20
---

Patrols nine bounded domains in one connection (`connections`, `license`, `disk`, `replication`, `slots`, `archive`, `freeze`, `locks`, `txn`) without scanning user table sizes. Read-only: never modifies sessions, parameters, or objects.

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
| `--json` | Emit `check.domains` matrix plus all 16 domain probes and `redacted[]` metadata |

## Verdict & Reading Output

- **`FAIL` (`exit=2`)** / **`WARN` (`exit=1`)**: Any domain triggers a rule finding; `NEXT` prioritizes `FAIL` then `WARN` drilldowns ahead of missing-coverage items so confirmed incidents are never crowded out.
- **`UNKNOWN` (`exit=3`)**: Missing/skipped/error/redacted coverage without a higher-severity finding; failed/skipped probes are listed in top `COVERAGE` and affected domains are summarized under `SUMMARY` (`missing` / `Missing domains`) and wrapped cleanly inside `DOMAIN MATRIX`.
- **`--html` security**: Zero JavaScript/external resources (`script-src 'none'`); HTML preserves non-SQL cells alongside `<redacted>` SQL placeholders and renders `redacted[]` privilege gaps.

## Example (KES V9R2 Primary, excerpt, `COLUMNS=80`)

```text
check  WARN  (KingbaseES V009R002C016, primary, system@local,
    endpoint=/tmp/.s.KINGBASE.54321, 2026-12-06T15:17:48Z)

SUMMARY
-------
  findings : 0 FAIL, 1 WARN
  coverage : 9/9 covered, 0 missing

DOMAIN MATRIX
-------------
  row 1
    DOMAIN    : connections
    STATUS    : ok
    VERDICT   : OK
    SUMMARY   : within collected thresholds
    DRILLDOWN : kbdiag session
  ...
  row 5
    DOMAIN    : slots
    STATUS    : ok
    VERDICT   : WARN
    SUMMARY : replication slot repmgr_slot_2 is inactive, retaining 5670 kB WAL,
                xmin 77390 holding back the vacuum horizon
    DRILLDOWN : kbdiag slots
  ...
  row 9
    DOMAIN    : txn
    STATUS    : ok
    VERDICT   : OK
    SUMMARY   : within collected thresholds
    DRILLDOWN : kbdiag txn

FINDINGS
--------
  [WARN] slot.inactive replication slot repmgr_slot_2 is inactive, retaining
    5670 kB WAL, xmin 77390 holding back the vacuum horizon

NEXT
----
  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' slots
    # slots: investigate WARN finding
```

## Related Commands

- [`kbdiag space`]({{< relref "/docs/reference/space" >}}) — inspect full filesystem mounts and database/tablespace sizes
- [`kbdiag repl`]({{< relref "/docs/reference/ha" >}}) / [`kbdiag slots`]({{< relref "/docs/reference/ha" >}}) — drill into standby streaming links and slot retention
- [`kbdiag session`]({{< relref "/docs/reference/session" >}}) / [`kbdiag lock`]({{< relref "/docs/reference/lock" >}}) — inspect active sessions, waits, and lock trees
