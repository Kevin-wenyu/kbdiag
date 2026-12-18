---
title: "status: instance overview and short-window sampling"
linkTitle: "status"
description: "Check instance version, role, replication, activity, license, connections, local disk, and bounded workload sampling (status sample)."
weight: 10
aliases: ["/docs/reference/profile/"]
---

Start here to check the instance role, connection headroom and replication before investigating a slowdown.

## Common commands

```bash
kbdiag status
kbdiag status sample --duration=10s
kbdiag -h db.example.com -p 54321 -U kbdiag_ro -W status
kbdiag status --json
```

## Example output

Regression fixture excerpt · `internal/scenario/testdata/status_primary.txt.golden`

```text
connections  6/97 (max 100, reserved 3, incl self)
clients      0 (excl self)
replication  node2  192.168.105.11  streaming  quorum  replay_gap=0 B
data_disk    7% used  185 GB avail
databases    5  total=382 MB
```

## Key signals and next steps

- `connections` includes kbdiag, while `clients` excludes it. Exhausted ordinary connections or an expired license trigger FAIL. Check `kbdiag session` or `kbdiag server`.
- Local data and separate WAL filesystems warn at 90% used and fail at 95%. TCP skips both. Run `kbdiag space` locally.
- The oldest visible transaction warns at 300s. Masking can hide older transactions. Check `kbdiag txn`.
- With active lock waiters on servers supporting `waitstart`, missing timestamps make coverage UNKNOWN. `max_observed` includes measured waits only. Run `kbdiag lock`.
- Check replication warnings with `kbdiag ha repl` on the primary and inactive slots with `kbdiag ha slots`. Use `kbdiag wal archive` for failed or no-op archiving. `status --json` always returns `null` for `archive_command`.

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
