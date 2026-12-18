---
title: "txn: open transactions, 2PC and XID horizons"
linkTitle: "txn"
description: "Inspect open transactions, prepared 2PC transactions, and oldest xmin/xid vacuum horizon holders."
weight: 50
---

Investigate long transactions, unfinished two-phase commits and what may be holding back vacuum.

## Common commands

```bash
kbdiag txn
kbdiag txn --xid=6175
kbdiag txn --gid='kbdiag_inj_2pc'
kbdiag txn --json
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/txn_prepared.txt.golden` · `--xact-warn 1 --prepared-warn 1`

```text
txn WARN  primary  system@local  2026-09-26 19:42:53+08
WARN  two-phase transaction kbdiag_inj_2pc prepared 2s ago and not finished, holding back the vacuum horizon
UNKNOWN  repl_feedback, slots: horizon not collected (older horizon holder may exist)

HORIZON
  WARN primary_cleanup  oldest=6175 user_table=6175 catalog=-
  xid=6175 owner 2PC kbdiag_inj_2pc
  Candidates do not prove tuple retention.
```

## Key signals and next steps

- Open transactions warn at 300s and prepared transactions at 900s. The fixture lowers both to 1s. Confirm the outcome with the 2PC coordinator.
- Use either a positive `--xid` or an exact `--gid` including whitespace. Missing targets and ambiguous 2PC blockers can yield UNKNOWN.
- `backend_xid` and 2PC identify owners. Snapshot and slot references alone do not prove ownership or tuple retention. Check user and catalog horizons separately.
- An inactive slot referencing an ownerless target via `xmin` or `catalog_xmin` warns immediately. Check `kbdiag ha slots` for standby feedback even if replication `backend_xmin` is null.
- On standbys, UNKNOWN under `HORIZON` leaves the local summary verdict intact. Check the full horizon and prepared transactions on the primary.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
