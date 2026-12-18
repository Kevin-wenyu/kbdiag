---
title: "check: ten-domain health patrol"
linkTitle: "check"
description: "Run a bounded read-only ten-domain health check and export a self-contained offline HTML report."
weight: 20
---

Use this ten-domain check for routine inspections or an offline HTML report without scanning user table sizes.

## Common commands

```bash
kbdiag check
kbdiag check --json
kbdiag check --html ./patrol.html
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/check_ok.txt.golden`

```text
check OK  primary  system@local  2026-09-27 21:20:09+08

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing
```

## Key signals and next steps

- Follow `NEXT` in order. Confirmed FAIL and WARN findings take priority over missing evidence.
- For UNKNOWN, read the reasons at the top and use `DOMAIN MATRIX` to find missing probes and drilldown commands.
- Even 10/10 `coverage` measures evidence only. Verify recovery separately.
- `--html` writes a static file atomically with mode `0600`. SQL is hidden unless you pass `--html-raw-sql`. Check `redacted[]` in JSON for privilege gaps.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
