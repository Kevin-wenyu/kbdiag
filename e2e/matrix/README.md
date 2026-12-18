# kbdiag E2E Matrix & Fault-Injection Guide

> **Scope & honesty notice**: `e2e/matrix/run.py` (lines 19–81) is wired specifically to our isolated 4-node `barn` lab (`kes8-node1` / `kes8-node2` at standby `10.10.10.12`, `kes9-node1` / `kes9-node2` at standby `10.10.10.22`), `barn exec ... sudo -iu kingbase`, lab accounts (`kbdiag_lab_order` ordinary non-monitor workload role with business-table DML grants, see `cmd/kbdiag-lab/init_clean.go:208,241`; `kbdiag_lab_mon` `sys_monitor` role; and `system` privileged role; credentials injected by `e2e/matrix/run.py:132`), and the `/home/kingbase/kbdiag` (`linux/arm64`) deployment path.
>
> **Do not expect out-of-the-box execution on arbitrary customer or self-hosted KingbaseES instances**, and **never run `kbdiag-lab` or `e2e/inject/` against production**. Adaptation and reruns are permitted **only** in an isolated lab environment running KES V8R6 (`V008R006C009B0014`) or V9R2 (`V009R002C016`) in Oracle mode (`database_mode=oracle`) with explicit written authorization for write operations.

---

## 1. Prerequisites & Pre-Flight Checks

Before running either the MECE matrix or fault injections:

1. **Tooling on the controller host**: Go 1.27.1+, Python 3, `barn` CLI (or your adapted isolated-lab SSH wrapper if porting `run.py`), and `ksql` on the database VMs.
2. **Lab fixtures initialized**: `kbdiag-lab` binary present on each primary (`/home/kingbase/kbdiag-lab`) with `kbdiag_lab_shop` and `kbdiag_lab_crm` initialized (`kbdiag-lab init`). `run.py` starts `kbdiag-lab run --mode=incident` automatically if it is not already active.
3. **4-node clock & connectivity check**: Confirm every VM responds and its wall clock is sane (a drifted VM clock such as `2100-*` will trigger false license-expiry failures):
   ```bash
   for n in kes8-node1 kes8-node2 kes9-node1 kes9-node2; do
     printf '%s: ' "$n"
     barn exec "$n" -- sudo -iu kingbase bash -lc \
       "date -u '+%Y-%m-%dT%H:%M:%SZ'; ksql 'host=/tmp port=54321 dbname=test user=system' -Atc 'select case when sys_is_in_recovery() then '\''standby'\'' else '\''primary'\'' end'"
   done
   ```
4. **No pre-existing `kbdiag_inj_*` conflicts**: Before any fault injection, verify no leftover `kbdiag_inj_*` sessions, 2PCs, roles, databases, tables, or replication slots exist (see §4).

---

## 2. Running the MECE Command Matrix (`e2e/matrix/run.py`)

`e2e/matrix/cases.json` defines **175 cases** (`30 host + 120 primary + 25 standby`), expanding across the 4-node lab to **320 executions** (`30 host + 145 v8 + 145 v9`).

### Binary SHA-256 verification

- By default, `run.py` cross-compiles a static `linux/arm64` binary (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`), uploads it to `/home/kingbase/kbdiag` on all 4 nodes only when the remote `sha256sum` differs, and verifies the post-install `sha256sum` against the local artifact before running any case.
- To verify a prebuilt release binary instead of compiling from the current checkout, pass `--binary` and `--expected-sha256`:
  ```bash
  python3 e2e/matrix/run.py \
    --binary /path/to/kbdiag-linux-arm64 \
    --expected-sha256 <64-char-hex-sha256> \
    --out /tmp/kbdiag-matrix-report.md
  ```

### Full run & temporary `--out` report workflow

By default `run.py` writes to the gitignored scratch path `e2e/matrix/last-report.md` so day-to-day local runs never dirty the working tree or overwrite archived evidence. For auditable runs, always write to a temporary report path first (`--out /tmp/...`) and inspect the summary before promoting it to a versioned archive report (such as [`e2e/matrix/post-v250-report.md`](post-v250-report.md)):

```bash
python3 e2e/matrix/run.py --out /tmp/kbdiag-matrix-report.md
```

Promote the temporary report into a versioned archive report (e.g. `e2e/matrix/post-v250-report.md`) only after confirming all of the following:
- `Total executions: 320` (`host=30, v8=145, v9=145`)
- `Passed: 320`, `Failed: 0`
- `Missing expected pairs: 0 | Duplicates: 0 | Unexpected: 0`
- Exact `Git revision` and full 64-character `linux/arm64` SHA-256 match the tested commit/artifact (never mislabel a post-release regression as release-tag evidence).

To verify bilingual site matrix parity (`site/content/docs/command-matrix.md` and `command-matrix.zh.md`):

```bash
python3 e2e/matrix/export_docs.py --check
```

### Single-case / targeted debugging

`e2e/matrix/run.py` does not currently expose a `--case` filter flag. To rerun a single case:
- Look up the case in `e2e/matrix/cases.json` and run `./kbdiag <args>` directly on the target node (substituting live tokens `{{WAIT_PID}}`, `{{BLOCKER_PID}}`, `{{SLOT_XMIN}}`, `{{TOP_QUERYID}}` as resolved in `run.py:84-108`), or
- Run a targeted Go VM test against a single node, e.g.:
  ```bash
  KB_TEST_NODE=kes8-node1 go test -tags vm -v -run TestV202PermissionMatrix ./e2e
  ```

---

## 3. Fault-Injection Scripts (`e2e/inject/`)

Scripts in `e2e/inject/` execute **write operations** (`CREATE ROLE`, `CREATE DATABASE`, `CREATE TABLE`, `PREPARE TRANSACTION`, lock holders, and `SIGSTOP`/`SIGCONT` on standby `walreceiver`).

### Mandatory safety checks before running `up`

1. **Written write-operation authorization** on the isolated lab environment.
2. **Pre-injection name-conflict check**: Confirm zero existing `kbdiag_inj_%` sessions, 2PCs, roles, databases, tables, or replication slots on the target primary and standby so `down` cleanup cannot touch unrelated objects.

### Core fault-injection scenarios

| Scenario | Script | Target | What it injects / verifies |
|---|---|---|---|
| Lock chain | `e2e/inject/lock.sh` | Primary (table `AccessExclusiveLock`) or Standby (advisory lock `424242`) | Holder + waiter sessions (`kbdiag_inj_lock_holder`, `kbdiag_inj_lock_waiter`); verify `kbdiag lock --tree` / `kbdiag session` |
| Prepared (2PC) | `e2e/inject/prepared.sh` | Primary | Uncommitted `kbdiag_inj_2pc` transaction on `kbdiag_inj_2pc` table; verify `kbdiag txn --gid=kbdiag_inj_2pc` |
| Inactive physical slot | `e2e/inject/slot.sh` | Primary + `KB_STANDBY_NODE` | `SIGSTOP`s standby `walreceiver` until physical slot turns inactive with retained `xmin` (~30–40s); `down` sends `SIGCONT` and waits for active slot + `synchronous_standby_names` restoration |
| SQL identity & active decoys | `e2e/inject/sql_identity.sh` | Primary | Creates `kbdiag_inj_sql_user` & `kbdiag_inj_sql_db`, runs session-local `sys_stat_statements.track='all'` without mutating global config; verifies `kbdiag sql top` / `sql show` |
| 3-tier privilege matrix | `e2e/inject/permissions.sh` | Primary (replicates roles to standby) | Creates dedicated read-only non-monitor `kbdiag_inj_ro` (`default_transaction_read_only=on`, `e2e/inject/permissions.sh:7-11`) and `kbdiag_inj_monitor` (`+ sys_monitor`) without modifying any other lab role; verifies `redacted[]` / `skipped` degradation across `check`, `object`, `sql show` |

Usage pattern (always run `down` even if a check fails):

```bash
KB_TEST_NODE=kes8-node1 ./e2e/inject/lock.sh up
# ... run read-only kbdiag checks ...
KB_TEST_NODE=kes8-node1 ./e2e/inject/lock.sh down

KB_TEST_NODE=kes8-node1 KB_STANDBY_NODE=kes8-node2 ./e2e/inject/slot.sh up
# ... run read-only kbdiag ha slots / wal retention checks ...
KB_TEST_NODE=kes8-node1 KB_STANDBY_NODE=kes8-node2 ./e2e/inject/slot.sh down
```

---

## 4. Mandatory 7-Item Post-Injection Recovery Checklist

After running `down` on any injection script, independently verify all **7 recovery items** on each affected cluster (primary and standby) via read-only SQL and process inspection:

| # | Item | Verification check | Expected clean state |
|---|---|---|---|
| 1 | **Sessions** | `SELECT count(*) FROM sys_stat_activity WHERE application_name LIKE 'kbdiag\_inj\_%' ESCAPE '\';` | `0` on primary and standby |
| 2 | **Prepared (2PC)** | `SELECT count(*) FROM sys_prepared_xacts WHERE gid LIKE 'kbdiag\_inj\_%' ESCAPE '\';` | `0` on primary |
| 3 | **Roles** | `SELECT count(*) FROM sys_roles WHERE rolname LIKE 'kbdiag\_inj\_%' ESCAPE '\';` | `0` on primary and standby |
| 4 | **Databases & tables** | `SELECT count(*) FROM sys_database WHERE datname LIKE 'kbdiag\_inj\_%' ESCAPE '\';` and `SELECT count(*) FROM sys_class WHERE relname LIKE 'kbdiag\_inj\_%' ESCAPE '\';` | `0` / `0` on primary and standby |
| 5 | **Replication slots** | `SELECT slot_name, slot_type, active FROM sys_replication_slots;` | Zero `kbdiag_inj_%` slots; all cluster physical slots `active = t` (excluding intentional `kbdiag_lab_standby_slot` if `kbdiag-lab` is running) |
| 6 | **WAL receiver process** | On standby: `SELECT pid, status, received_lsn FROM sys_stat_wal_receiver;` and `ps -o pid,stat,args -p <pid>` | 1 row with `status = 'streaming'`; OS process state is not `T` (stopped) |
| 7 | **Synchronous replication config** | On primary: `SHOW synchronous_standby_names;` | Matches pre-injection baseline (restored by `repmgrd` if previously set) |

---

## 5. Honest `L1/L2_only` and `NOT RUN` Boundaries

- **Destructive stop-line branches remain `L1/L2_only`**: Real disk exhaustion (`space.disk_full`), real 2^31 XID wraparound freeze stop-line (`freeze`), and real expired licenses are never induced on live clusters; they are covered strictly by L1/L2 unit and golden tests per `docs/PLAN.md`.
- **Architecture coverage**: `barn` VMs are `linux/arm64` (`aarch64`) only. `linux/amd64` runtime execution is `NOT RUN` in this harness and is verified via `GOOS=linux GOARCH=amd64 go vet ./...` and Go unit tests.
- **Compatibility mode**: Matrix evidence covers `database_mode=oracle` only; PG/MySQL/SQLServer compatibility modes are not matrix-verified here.
