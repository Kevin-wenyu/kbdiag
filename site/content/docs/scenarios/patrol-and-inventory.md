---
title: "Routine patrol & baseline inventory"
description: "Run bounded daily health patrols, generate zero-JS HTML reports, sample short activity baselines, and inventory unfamiliar databases with low lock risk."
weight: 70
---

Use this playbook for scheduled daily/pre-change patrols, short workload baseline sampling, license audits, or taking over an unfamiliar KingbaseES instance for the first time.

## Symptoms & prerequisites {#symptoms}

- **Typical use cases**: daily/weekly patrol reports, pre-release baseline capture, unfamiliar database handover inventory, and cross-node license expiration checks.
- **Bounded & low-lock posture**:
  - `kbdiag check` runs 10 bounded domains on a single read-only connection (`default_transaction_read_only = on`, `lock_timeout = 500ms`, `--timeout 10s`, `--total-timeout 30s`).
  - `kbdiag object` list and summary modes default to low-lock catalog estimates rather than scanning every user relation with `AccessShareLock`.
- **Critical verdict & environment boundaries**:
  - **Read top-level `verdict` and exit code (`0`/`1`/`2`/`3`/`64`/`69`)**, never infer overall status from the maximum `findings[].level`.
  - Running `kbdiag check` over TCP (including `localhost`) marks the `disk` domain `not_applicable` (`UNKNOWN` if no `WARN`/`FAIL` dominates). Run locally via Unix socket whenever host disk checks are required.
  - On a **standby**, `kbdiag object index --unused` **always** emits an explanatory `WARN` finding (`obj.indexes.unused_standby`) with top-level `verdict = UNKNOWN` (exit `3`) because standby scan counts do not prove primary-side disuse.
  - `kbdiag object seq` checks `has_sequence_privilege(..., 'SELECT, USAGE')`; `sys_monitor` does **not** grant `SELECT` on sequences, so unreadable sequences are recorded in `redacted[]` (`UNKNOWN` if no other failure, `FAIL` if another readable sequence is exhausted).

## Decision workflow {#workflow}

```mermaid
flowchart TD
  A["Step 1: kbdiag check --json --html ./patrol.html"] --> B{"Top-level verdict?"}
  B -- "FAIL / WARN" --> C["Pivot to matching incident playbook"]
  B -- "OK / UNKNOWN (review gaps)" --> D["Step 2: kbdiag status sample --duration 10s"]
  D --> E["Step 3: kbdiag server & kbdiag server license (every node)"]
  E --> F["Step 4: kbdiag space & kbdiag object"]
```

## Step-by-step patrol & inventory {#steps}

{{% steps %}}

### Run the bounded ten-domain patrol

Start with `kbdiag check`. Combine `--json` and `--html` in a single pass when archiving patrol evidence for automation and human review.

```bash
kbdiag check
kbdiag check --json --html ./patrol.html
```

- `--html` writes a zero-JavaScript static HTML report declaring Content-Security-Policy via a `<meta>` tag, saved atomically with `0600` permissions; SQL text is redacted by default (`--html-raw-sql` includes SQL text while still redacting credentials and secret GUCs; passing `--html-raw-sql` alone without `--html` writes no file; HTML write failures return exit `3`).
- `check`'s `indexes` domain fetches a single invalid-index witness (`LIMIT 1`); if flagged, switch to the target database and run `kbdiag -d <db> object index --invalid --all-schemas --limit 0` to enumerate the full invalid-index list (the default `--limit=20` truncates both text and JSON output), and inspect any reported coverage gaps.
- Inspect `NEXT` carefully: it can contain **both** manual fix suggestions (such as `SELECT sys_reload_license(...)`) and read-only verification SQL—`kbdiag` never runs either automatically.

### Capture a short workload baseline

Take a bounded activity sample to record per-database counter deltas, WAL rate, and wait-event distribution during normal traffic.

```bash
kbdiag status sample --duration 10s
kbdiag --total-timeout 65s status sample --duration 60s
```

- `--duration` accepts `1s..60s`.
- **Timeout rule**: `--total-timeout` must be **strictly greater than `duration + 2s`** (fractional seconds are accepted, e.g., `62.5s` or `63s` for `60s`; the validation message recommends `duration + 5s`, e.g., `65s`).
- WAL rate reports **WAL generation** on a primary and **WAL replay** on a standby.
- Thresholds: `profile.deadlocks` warns on `> 0`; `profile.temp_spill` warns at `>= 64 MiB` or `>= 10 MiB/s`; `profile.lock_waits` warns at `>= 3` samples and `>= 10s`.

### Audit server settings and per-node licenses

Check non-default/pending-restart parameters and verify license validity **independently on every primary and standby node**.

```bash
kbdiag server
kbdiag server params
kbdiag server license
```

- License verdict: `-2` (permanent) or `> 30` days is `OK`; `0..30` days is `WARN`; expired (`< 0` and `!= -2`) is `FAIL`.
- Restricted parameters require superuser or `sys_read_all_settings` / `pg_read_all_settings`.

### Inventory databases, tables, partitions, indexes & sequences

When onboarding an unfamiliar cluster, inspect database sizes first, then switch `-d <db>` into each business database for low-lock object inventory.

```bash
kbdiag space db --limit 20
kbdiag -d <db> object
kbdiag -d <db> object table --partitioned --all-schemas --limit 30
kbdiag -d <db> object partition --bounds --limit 30
kbdiag -d <db> object index --invalid --all-schemas --limit 0
kbdiag -d <db> object index --invalid --unused --all-schemas --limit 0
kbdiag -d <db> object seq --all-schemas
```

- `kbdiag object` (equivalent to `kbdiag object summary`) summarizes object counts and top sizes using catalog estimates.
- `object table --partitioned` retains both partitioned parent tables **and** leaf partitions.
- `object partition --bounds` decodes partition bound expressions for rows inside the `--limit` display window and does not accept `--exact`.
- `object index --invalid --unused` returns the **intersection** (indexes that are both invalid and unused). On a primary, inspect unused indexes separately via `kbdiag -d <db> object index --unused --all-schemas` only after verifying stats reset age.
- Remember named-object lock rules: `kbdiag object table <name>` acquires `AccessShareLock` unless `--catalog-only` is added, and `kbdiag object index <name>` calls `pg_get_indexdef` (lock risk).

{{% /steps %}}

## Next verification vs manual remediation {#remediation}

> [!CAUTION] Manual write boundary — patrol & inventory never modify the database
> `kbdiag` never reloads licenses, drops unused/invalid indexes, runs `ALTER SYSTEM`, or modifies partitions. Review every finding with service owners before scheduling manual changes.

| Patrol / inventory finding | Safe read-only verification | Manual DBA remediation (outside `kbdiag`) |
|---|---|---|
| License expiring (`0..30` days) or expired | Check every node individually with `kbdiag server license` | Deploy renewed `license.dat` and manually run `SELECT sys_reload_license('<path>')`, then re-verify with `kbdiag server license` |
| Invalid or unused indexes found | Run `kbdiag -d <db> object index --invalid --all-schemas --limit 0` in each target database (default `--limit=20` truncates text and JSON; check coverage gaps, and on primary verify stats reset time before trusting `--unused`) | Rebuild or drop confirmed obsolete indexes manually in an approved change window |
| Pending-restart parameters detected | Review `kbdiag server params` | Schedule a planned rolling restart (standby first, then switchover/primary) if required |
| Any `WARN` / `FAIL` domain in `kbdiag check` | Follow the domain's dedicated playbook from [Troubleshooting scenarios]({{< relref "/docs/scenarios" >}}) | Confirm root cause and impact before manual intervention |

## Related command manuals {#related}

- [check — Bounded ten-domain health patrol]({{< relref "/docs/reference/check" >}})
- [status — Instant overview & status sample]({{< relref "/docs/reference/status" >}})
- [server — Parameters, pending restarts & license]({{< relref "/docs/reference/server" >}})
- [space — Disk, database & tablespace capacity]({{< relref "/docs/reference/space" >}})
- [object — Low-lock database object inventory]({{< relref "/docs/reference/object" >}})
- [maint — Maintenance & freeze horizon baseline]({{< relref "/docs/reference/maint" >}})
