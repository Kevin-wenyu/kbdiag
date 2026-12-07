# kbdiag MECE Full Regression Report (106.9s)

- Generated at (UTC): `2026-12-07T08:49:37Z`
- Git revision: `9f06fa3444124a5ab422a48f7985e65ec73cef03 (dirty)`
- Remote binary (`linux/arm64` SHA-256): `7d3df08b272586c8bdecd83e5bffb7e66ac1c9befa2cd8f7ca9c53d74c7817ea`
- Cases fingerprint (`cases.json` SHA-256): `2d557aa2f9e9d995c4ba883041857040f57aecf1a5696d999c164d39f07d6299`
- Total executions: **226** (host=22, v8=102, v9=102)
- Passed: **226**
- Failed: **0**
- Missing expected pairs: **0** | Duplicates: **0** | Unexpected: **0**

## Environment Matrix

| Node | Role | Arch | KES Version |
|---|---|---|---|
| `kes8-node1` | `primary` | `aarch64` | `KingbaseES V008R006C009B0014` |
| `kes8-node2` | `standby` | `aarch64` | `KingbaseES V008R006C009B0014` |
| `kes9-node1` | `primary` | `aarch64` | `KingbaseES V009R002C016` |
| `kes9-node2` | `standby` | `aarch64` | `KingbaseES V009R002C016` |

## Target Summary

| Target | Passed | Failed |
|---|---|---|
| `host` | 22 | 0 |
| `v8-primary` | 86 | 0 |
| `v8-standby` | 16 | 0 |
| `v9-primary` | 86 | 0 |
| `v9-standby` | 16 | 0 |

## Case Execution Detail

| Target | Case ID | Command | Expected Exits | Actual Exit | Status |
|---|---|---|---|---|---|
| `host` | `A-global-help` | `kbdiag --help` | `[0]` | `0` | PASS |
| `host` | `A-global-version` | `kbdiag --version` | `[0]` | `0` | PASS |
| `host` | `A-global-invalid-port-zero` | `kbdiag status status --port=0` | `[64]` | `64` | PASS |
| `host` | `A-global-invalid-sslmode` | `kbdiag status status --sslmode=bogus` | `[64]` | `64` | PASS |
| `host` | `A-global-timeout-zero` | `kbdiag status status --timeout=0s` | `[64]` | `64` | PASS |
| `host` | `A-global-total-timeout-zero` | `kbdiag status status --total-timeout=0s` | `[64]` | `64` | PASS |
| `host` | `A-global-unreachable-host` | `kbdiag status status --host 192.0.2.1 --port 54321 --total-timeout=2s` | `[69]` | `69` | PASS |
| `host` | `A-global-password-nontty` | `kbdiag status status -W` | `[64]` | `64` | PASS |
| `host` | `A-lock-invalid-pid` | `kbdiag lock lock abc` | `[64]` | `64` | PASS |
| `host` | `A-check-extra-arg` | `kbdiag check check unexpected` | `[64]` | `64` | PASS |
| `host` | `sql-show-conflicting-id` | `kbdiag sql show sql show --id={{TOP_QUERYID}} {{TOP_QUERYID}}` | `[64]` | `64` | PASS |
| `host` | `object-summary-scope-conflict` | `kbdiag object summary object summary --schema=kbdiag_lab_s1 --all-schemas` | `[64]` | `64` | PASS |
| `host` | `object-table-scope-conflict` | `kbdiag object table object table --schema=kbdiag_lab_s1 --all-schemas` | `[64]` | `64` | PASS |
| `host` | `object-index-target-filter-conflict` | `kbdiag object index object index --unused idx_shared` | `[64]` | `64` | PASS |
| `host` | `vacuum-scope-conflict` | `kbdiag vacuum vacuum --schema=public --all-schemas` | `[64]` | `64` | PASS |
| `host` | `freeze-scope-conflict` | `kbdiag freeze freeze --schema=kbdiag_lab_s1 --all-schemas` | `[64]` | `64` | PASS |
| `host` | `object-table-target-exact` | `kbdiag object table object table kbdiag_lab_s1.item_ref --exact` | `[64]` | `64` | PASS |
| `host` | `object-index-empty-target` | `kbdiag object index object index ` | `[64]` | `64` | PASS |
| `host` | `C-slots-empty-name` | `kbdiag slots slots ` | `[64]` | `64` | PASS |
| `host` | `C-cluster-negative-events-limit` | `kbdiag cluster cluster --events-limit=-1` | `[64]` | `64` | PASS |
| `host` | `B-profile-duration-invalid` | `kbdiag profile profile --duration=0s` | `[64]` | `64` | PASS |
| `host` | `B-profile-duration-exceeds-budget` | `kbdiag profile profile --duration=10s --total-timeout=10s` | `[64]` | `64` | PASS |
| `v8-primary` | `A-global-valid-flags` | `kbdiag status status -U system -d kbdiag_lab_shop --sslmode disable --timeout 10s --total-timeout 30s --json --debug` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `A-status-primary` | `kbdiag status status -U system -d kbdiag_lab_shop` | `[0, 1]` | `0` | PASS |
| `v8-primary` | `A-session-filter-options` | `kbdiag session session -U system -d kbdiag_lab_shop --all --wide --sort=xact --session-user=kbdiag_lab_order --session-db=kbdiag_lab_shop --app=kbdiag-lab --state=active --wait-type=Lock --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `A-session-sort-query-waiting` | `kbdiag session session -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop --sort=query --state=waiting` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `A-session-state-idle` | `kbdiag session session -U system -d kbdiag_lab_shop --state=idle` | `[0, 1]` | `0` | PASS |
| `v8-primary` | `A-session-state-idle-in-txn` | `kbdiag session session -U system -d kbdiag_lab_shop --state=idle-in-txn` | `[0, 1]` | `0` | PASS |
| `v8-primary` | `A-session-warnings-and-zero-boundaries` | `kbdiag session session -U system -d kbdiag_lab_shop --all --idle-in-txn-warn=0 --lock-wait-warn=0 --min-xact-age=0 --sql-len=0 --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `A-session-negative-min-age` | `kbdiag session session -U system -d test --min-xact-age=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-negative-idle-threshold` | `kbdiag session session -U system -d test --idle-in-txn-warn=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-negative-lock-threshold` | `kbdiag session session -U system -d test --lock-wait-warn=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-negative-limit` | `kbdiag session session -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-negative-sql-len` | `kbdiag session session -U system -d test --sql-len=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-detail-waiter` | `kbdiag session session -U system -d kbdiag_lab_shop 9289 --idle-in-txn-warn=0 --lock-wait-warn=0` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `A-session-detail-nonmonitor` | `kbdiag session session -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop 9285 --json` | `[1, 3]` | `3` | PASS |
| `v8-primary` | `A-session-invalid-pid` | `kbdiag session session -U system -d test 0` | `[64]` | `64` | PASS |
| `v8-primary` | `A-session-waits-primary` | `kbdiag session waits session waits -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `A-lock-tree-incident` | `kbdiag lock lock -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop 9289 --tree --table=public.orders --lock-wait-warn=0 --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `A-lock-table-filter` | `kbdiag lock lock -U system -d kbdiag_lab_shop --table=public.orders --tree=false` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `A-lock-negative-limit` | `kbdiag lock lock -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-lock-extra-args` | `kbdiag lock lock -U system -d test 1 2` | `[64]` | `64` | PASS |
| `v8-primary` | `A-txn-slot-horizon` | `kbdiag txn txn -U system -d kbdiag_lab_shop --xid=363330 --limit=0 --xact-warn=0 --prepared-warn=0` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `A-txn-prepared-gid` | `kbdiag txn txn -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop --gid=kbdiag_lab_2pc_shop` | `[0, 1, 3]` | `3` | PASS |
| `v8-primary` | `A-txn-xid-gid-conflict` | `kbdiag txn txn -U system -d test --xid=123 --gid=kbdiag_lab_2pc_shop` | `[64]` | `64` | PASS |
| `v8-primary` | `A-txn-zero-xid-invalid` | `kbdiag txn txn -U system -d test --xid=0` | `[64]` | `64` | PASS |
| `v8-primary` | `A-txn-negative-limit` | `kbdiag txn txn -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-txn-negative-xact-threshold` | `kbdiag txn txn -U system -d test --xact-warn=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-txn-negative-prepared-threshold` | `kbdiag txn txn -U system -d test --prepared-warn=-1` | `[64]` | `64` | PASS |
| `v8-primary` | `A-progress-primary-index` | `kbdiag progress progress -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `A-check-primary-html` | `kbdiag check check -U system -d kbdiag_lab_shop --html=/tmp/kbdiag-matrix-check.html --html-raw-sql` | `[0, 1, 2, 3]` | `1` | PASS |
| `v8-primary` | `sql-default-path` | `kbdiag sql sql -U system -d kbdiag_lab_shop --by=time --limit=20 --sql-db=kbdiag_lab_shop --sql-user=system` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `sql-top-zero-limit` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=io --limit=0` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `sql-top-limited-user` | `kbdiag sql top sql top -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --by=calls --limit=5 --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `sql-show-by-id` | `kbdiag sql show sql show -U system -d kbdiag_lab_shop --id=5222036293345782341 --sql-db=kbdiag_lab_shop --sql-user=system` | `[0, 3]` | `3` | PASS |
| `v8-primary` | `sql-show-restricted-user` | `kbdiag sql show sql show -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --id=5222036293345782341 --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `[0, 3]` | `3` | PASS |
| `v8-primary` | `space-local-host` | `kbdiag space space -U system -d test` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `object-root-all-exact` | `kbdiag object object -U system -d kbdiag_lab_shop --all-schemas --exact --exact-budget=20` | `[0, 1, 3]` | `3` | PASS |
| `v8-primary` | `object-root-schema-filter` | `kbdiag object object -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `object-summary-schema-exact` | `kbdiag object summary object summary -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --exact --exact-budget=1` | `[0, 1, 3]` | `3` | PASS |
| `v8-primary` | `object-table-zero-limit` | `kbdiag object table object table -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --by=dead --limit=0 --partitioned` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `object-table-exact` | `kbdiag object table object table -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --by=size --limit=20 --exact --exact-budget=20` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `object-index-unused-zero-limit` | `kbdiag object index object index -U system -d kbdiag_lab_shop --all-schemas --by=scans --unused --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `object-index-invalid` | `kbdiag object index object index -U system -d kbdiag_lab_shop --schema=public --by=size --invalid --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `object-index-exact-target` | `kbdiag object index object index -U system -d kbdiag_lab_shop --schema=public --exact --exact-budget=1 --by=size --limit=20 idx_orders_merchant_created` | `[0, 1, 3]` | `3` | PASS |
| `v8-primary` | `object-seq-schema-zero-limit` | `kbdiag object seq object seq -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `vacuum-schema-zero-limit` | `kbdiag vacuum vacuum -U system -d kbdiag_lab_shop --schema=public --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `vacuum-restricted-user` | `kbdiag vacuum vacuum -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --schema=public --limit=20` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `freeze-schema-zero-limit` | `kbdiag freeze freeze -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --limit=0` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `sql-top-by-temp` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=temp --sql-db=kbdiag_lab_shop --limit=5` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `sql-top-by-mean` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=mean --limit=5` | `[0, 3]` | `0` | PASS |
| `v8-primary` | `object-table-target` | `kbdiag object table object table -U system -d kbdiag_lab_shop kbdiag_lab_s1.item_ref` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `object-index-target-invalid` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_bad_unique` | `[1]` | `1` | PASS |
| `v8-primary` | `object-index-target-ambiguous` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_shared` | `[3]` | `3` | PASS |
| `v8-primary` | `C-wal-primary` | `kbdiag wal wal -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-wal-archive-primary` | `kbdiag wal archive wal archive -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-checkpoint-primary` | `kbdiag checkpoint checkpoint -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-repl-primary` | `kbdiag repl repl -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-repl-nonmonitor` | `kbdiag repl repl -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-slots-overview-primary` | `kbdiag slots slots -U system -d test` | `[0, 1]` | `1` | PASS |
| `v8-primary` | `C-slots-target-active` | `kbdiag slots slots -U system -d test repmgr_slot_2` | `[0]` | `0` | PASS |
| `v8-primary` | `C-slots-target-inactive-warn` | `kbdiag slots slots -U system -d test kbdiag_lab_standby_slot` | `[1]` | `1` | PASS |
| `v8-primary` | `C-slots-nonmonitor` | `kbdiag slots slots -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `C-cluster-default-esrep` | `kbdiag cluster cluster -U system --events-limit=5` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-cluster-explicit-non-repmgr-db` | `kbdiag cluster cluster -U system -d kbdiag_lab_shop` | `[3]` | `3` | PASS |
| `v8-primary` | `C-server-summary` | `kbdiag server server -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-server-params-primary` | `kbdiag server params server params -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-primary` | `C-server-params-nonmonitor` | `kbdiag server params server params -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `3` | PASS |
| `v8-primary` | `C-server-license` | `kbdiag server license server license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-01-sessions` | `kbdiag sessions sessions -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-02-locks` | `kbdiag locks locks -U system -d kbdiag_lab_shop --limit=5` | `[0, 1, 2, 3]` | `1` | PASS |
| `v8-primary` | `C-compat-03-waits` | `kbdiag waits waits -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-04-progress` | `kbdiag session progress session progress -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-05-top` | `kbdiag top top -U system -d test --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-06-top-objects` | `kbdiag top-objects top-objects -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-07-obj` | `kbdiag obj obj -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-08-table` | `kbdiag table table -U system -d kbdiag_lab_shop kbdiag_lab_s1.item_ref` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-09-seq` | `kbdiag seq seq -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-10-vacuum` | `kbdiag maint vacuum maint vacuum -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-11-freeze` | `kbdiag maint freeze maint freeze -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-12-checkpoint` | `kbdiag wal checkpoint wal checkpoint -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-13-archive` | `kbdiag archive archive -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-14-repl` | `kbdiag ha repl ha repl -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-15-license` | `kbdiag inst license inst license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-16-params` | `kbdiag params params -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `C-compat-17-license` | `kbdiag license license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-primary` | `B-profile-primary` | `kbdiag profile profile -U system -d kbdiag_lab_shop --duration=3s` | `[0, 1, 3]` | `1` | PASS |
| `v8-primary` | `B-profile-ro` | `kbdiag profile profile -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --duration=3s` | `[0, 1, 3]` | `1` | PASS |
| `v8-standby` | `A-status-standby-monitor` | `kbdiag status status -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_crm` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `A-session-waits-standby` | `kbdiag session waits session waits -U system -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `A-txn-standby` | `kbdiag txn txn -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-standby` | `A-progress-standby` | `kbdiag progress progress -U system -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `A-check-standby-monitor` | `kbdiag check check -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_crm` | `[0, 1, 2, 3]` | `3` | PASS |
| `v8-standby` | `object-seq-all-schemas-standby` | `kbdiag object seq object seq -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `vacuum-all-schemas-standby` | `kbdiag vacuum vacuum -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 3]` | `0` | PASS |
| `v8-standby` | `freeze-all-schemas-standby` | `kbdiag freeze freeze -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 1, 2, 3]` | `0` | PASS |
| `v8-standby` | `object-index-target-standby-null` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_orders_merchant_created` | `[0, 1]` | `0` | PASS |
| `v8-standby` | `C-wal-standby` | `kbdiag wal wal -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `C-wal-archive-standby` | `kbdiag wal archive wal archive -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `C-checkpoint-standby` | `kbdiag checkpoint checkpoint -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `C-repl-standby` | `kbdiag repl repl -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `C-slots-target-standby-missing` | `kbdiag slots slots -U system -d test kbdiag_lab_no_such_slot` | `[3]` | `3` | PASS |
| `v8-standby` | `C-cluster-all-events-standby` | `kbdiag cluster cluster -U system --events-limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v8-standby` | `B-profile-standby` | `kbdiag profile profile -U system -d test --duration=3s` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-global-valid-flags` | `kbdiag status status -U system -d kbdiag_lab_shop --sslmode disable --timeout 10s --total-timeout 30s --json --debug` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-status-primary` | `kbdiag status status -U system -d kbdiag_lab_shop` | `[0, 1]` | `0` | PASS |
| `v9-primary` | `A-session-filter-options` | `kbdiag session session -U system -d kbdiag_lab_shop --all --wide --sort=xact --session-user=kbdiag_lab_order --session-db=kbdiag_lab_shop --app=kbdiag-lab --state=active --wait-type=Lock --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-session-sort-query-waiting` | `kbdiag session session -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop --sort=query --state=waiting` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-session-state-idle` | `kbdiag session session -U system -d kbdiag_lab_shop --state=idle` | `[0, 1]` | `0` | PASS |
| `v9-primary` | `A-session-state-idle-in-txn` | `kbdiag session session -U system -d kbdiag_lab_shop --state=idle-in-txn` | `[0, 1]` | `0` | PASS |
| `v9-primary` | `A-session-warnings-and-zero-boundaries` | `kbdiag session session -U system -d kbdiag_lab_shop --all --idle-in-txn-warn=0 --lock-wait-warn=0 --min-xact-age=0 --sql-len=0 --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `A-session-negative-min-age` | `kbdiag session session -U system -d test --min-xact-age=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-negative-idle-threshold` | `kbdiag session session -U system -d test --idle-in-txn-warn=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-negative-lock-threshold` | `kbdiag session session -U system -d test --lock-wait-warn=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-negative-limit` | `kbdiag session session -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-negative-sql-len` | `kbdiag session session -U system -d test --sql-len=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-detail-waiter` | `kbdiag session session -U system -d kbdiag_lab_shop 7689 --idle-in-txn-warn=0 --lock-wait-warn=0` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `A-session-detail-nonmonitor` | `kbdiag session session -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop 7679 --json` | `[1, 3]` | `1` | PASS |
| `v9-primary` | `A-session-invalid-pid` | `kbdiag session session -U system -d test 0` | `[64]` | `64` | PASS |
| `v9-primary` | `A-session-waits-primary` | `kbdiag session waits session waits -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-lock-tree-incident` | `kbdiag lock lock -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop 7689 --tree --table=public.orders --lock-wait-warn=0 --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `A-lock-table-filter` | `kbdiag lock lock -U system -d kbdiag_lab_shop --table=public.orders --tree=false` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `A-lock-negative-limit` | `kbdiag lock lock -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-lock-extra-args` | `kbdiag lock lock -U system -d test 1 2` | `[64]` | `64` | PASS |
| `v9-primary` | `A-txn-slot-horizon` | `kbdiag txn txn -U system -d kbdiag_lab_shop --xid=147567 --limit=0 --xact-warn=0 --prepared-warn=0` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `A-txn-prepared-gid` | `kbdiag txn txn -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop --gid=kbdiag_lab_2pc_shop` | `[0, 1, 3]` | `3` | PASS |
| `v9-primary` | `A-txn-xid-gid-conflict` | `kbdiag txn txn -U system -d test --xid=123 --gid=kbdiag_lab_2pc_shop` | `[64]` | `64` | PASS |
| `v9-primary` | `A-txn-zero-xid-invalid` | `kbdiag txn txn -U system -d test --xid=0` | `[64]` | `64` | PASS |
| `v9-primary` | `A-txn-negative-limit` | `kbdiag txn txn -U system -d test --limit=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-txn-negative-xact-threshold` | `kbdiag txn txn -U system -d test --xact-warn=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-txn-negative-prepared-threshold` | `kbdiag txn txn -U system -d test --prepared-warn=-1` | `[64]` | `64` | PASS |
| `v9-primary` | `A-progress-primary-index` | `kbdiag progress progress -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `A-check-primary-html` | `kbdiag check check -U system -d kbdiag_lab_shop --html=/tmp/kbdiag-matrix-check.html --html-raw-sql` | `[0, 1, 2, 3]` | `1` | PASS |
| `v9-primary` | `sql-default-path` | `kbdiag sql sql -U system -d kbdiag_lab_shop --by=time --limit=20 --sql-db=kbdiag_lab_shop --sql-user=system` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `sql-top-zero-limit` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=io --limit=0` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `sql-top-limited-user` | `kbdiag sql top sql top -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --by=calls --limit=5 --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `sql-show-by-id` | `kbdiag sql show sql show -U system -d kbdiag_lab_shop --id=1225648378545597721 --sql-db=kbdiag_lab_shop --sql-user=system` | `[0, 3]` | `3` | PASS |
| `v9-primary` | `sql-show-restricted-user` | `kbdiag sql show sql show -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --id=1225648378545597721 --sql-db=kbdiag_lab_shop --sql-user=kbdiag_lab_order` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `space-local-host` | `kbdiag space space -U system -d test` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `object-root-all-exact` | `kbdiag object object -U system -d kbdiag_lab_shop --all-schemas --exact --exact-budget=20` | `[0, 1, 3]` | `3` | PASS |
| `v9-primary` | `object-root-schema-filter` | `kbdiag object object -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `object-summary-schema-exact` | `kbdiag object summary object summary -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --exact --exact-budget=1` | `[0, 1, 3]` | `3` | PASS |
| `v9-primary` | `object-table-zero-limit` | `kbdiag object table object table -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --schema=kbdiag_lab_s2 --by=dead --limit=0 --partitioned` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `object-table-exact` | `kbdiag object table object table -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --by=size --limit=20 --exact --exact-budget=20` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `object-index-unused-zero-limit` | `kbdiag object index object index -U system -d kbdiag_lab_shop --all-schemas --by=scans --unused --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `object-index-invalid` | `kbdiag object index object index -U system -d kbdiag_lab_shop --schema=public --by=size --invalid --limit=0` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `object-index-exact-target` | `kbdiag object index object index -U system -d kbdiag_lab_shop --schema=public --exact --exact-budget=1 --by=size --limit=20 idx_orders_merchant_created` | `[0, 1, 3]` | `3` | PASS |
| `v9-primary` | `object-seq-schema-zero-limit` | `kbdiag object seq object seq -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `vacuum-schema-zero-limit` | `kbdiag vacuum vacuum -U system -d kbdiag_lab_shop --schema=public --limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `vacuum-restricted-user` | `kbdiag vacuum vacuum -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --schema=public --limit=20` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `freeze-schema-zero-limit` | `kbdiag freeze freeze -U system -d kbdiag_lab_shop --schema=kbdiag_lab_s1 --limit=0` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `sql-top-by-temp` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=temp --sql-db=kbdiag_lab_shop --limit=5` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `sql-top-by-mean` | `kbdiag sql top sql top -U system -d kbdiag_lab_shop --by=mean --limit=5` | `[0, 3]` | `0` | PASS |
| `v9-primary` | `object-table-target` | `kbdiag object table object table -U system -d kbdiag_lab_shop kbdiag_lab_s1.item_ref` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `object-index-target-invalid` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_bad_unique` | `[1]` | `1` | PASS |
| `v9-primary` | `object-index-target-ambiguous` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_shared` | `[3]` | `3` | PASS |
| `v9-primary` | `C-wal-primary` | `kbdiag wal wal -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-wal-archive-primary` | `kbdiag wal archive wal archive -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-checkpoint-primary` | `kbdiag checkpoint checkpoint -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-repl-primary` | `kbdiag repl repl -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-repl-nonmonitor` | `kbdiag repl repl -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-slots-overview-primary` | `kbdiag slots slots -U system -d test` | `[0, 1]` | `1` | PASS |
| `v9-primary` | `C-slots-target-active` | `kbdiag slots slots -U system -d test repmgr_slot_2` | `[0]` | `0` | PASS |
| `v9-primary` | `C-slots-target-inactive-warn` | `kbdiag slots slots -U system -d test kbdiag_lab_standby_slot` | `[1]` | `1` | PASS |
| `v9-primary` | `C-slots-nonmonitor` | `kbdiag slots slots -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `C-cluster-default-esrep` | `kbdiag cluster cluster -U system --events-limit=5` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-cluster-explicit-non-repmgr-db` | `kbdiag cluster cluster -U system -d kbdiag_lab_shop` | `[3]` | `3` | PASS |
| `v9-primary` | `C-server-summary` | `kbdiag server server -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-server-params-primary` | `kbdiag server params server params -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-primary` | `C-server-params-nonmonitor` | `kbdiag server params server params -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop` | `[0, 1, 3]` | `3` | PASS |
| `v9-primary` | `C-server-license` | `kbdiag server license server license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-01-sessions` | `kbdiag sessions sessions -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-02-locks` | `kbdiag locks locks -U system -d kbdiag_lab_shop --limit=5` | `[0, 1, 2, 3]` | `1` | PASS |
| `v9-primary` | `C-compat-03-waits` | `kbdiag waits waits -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-04-progress` | `kbdiag session progress session progress -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-05-top` | `kbdiag top top -U system -d test --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-06-top-objects` | `kbdiag top-objects top-objects -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-07-obj` | `kbdiag obj obj -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-08-table` | `kbdiag table table -U system -d kbdiag_lab_shop kbdiag_lab_s1.item_ref` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-09-seq` | `kbdiag seq seq -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-10-vacuum` | `kbdiag maint vacuum maint vacuum -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-11-freeze` | `kbdiag maint freeze maint freeze -U system -d kbdiag_lab_shop --limit=3` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-12-checkpoint` | `kbdiag wal checkpoint wal checkpoint -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-13-archive` | `kbdiag archive archive -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-14-repl` | `kbdiag ha repl ha repl -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-15-license` | `kbdiag inst license inst license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-16-params` | `kbdiag params params -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `C-compat-17-license` | `kbdiag license license -U system -d test` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-primary` | `B-profile-primary` | `kbdiag profile profile -U system -d kbdiag_lab_shop --duration=3s` | `[0, 1, 3]` | `1` | PASS |
| `v9-primary` | `B-profile-ro` | `kbdiag profile profile -h 127.0.0.1 -U kbdiag_lab_order -d kbdiag_lab_shop --duration=3s` | `[0, 1, 3]` | `1` | PASS |
| `v9-standby` | `A-status-standby-monitor` | `kbdiag status status -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_crm` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `A-session-waits-standby` | `kbdiag session waits session waits -U system -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `A-txn-standby` | `kbdiag txn txn -U system -d kbdiag_lab_shop` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-standby` | `A-progress-standby` | `kbdiag progress progress -U system -d kbdiag_lab_shop` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `A-check-standby-monitor` | `kbdiag check check -h 127.0.0.1 -U kbdiag_lab_mon -d kbdiag_lab_crm` | `[0, 1, 2, 3]` | `3` | PASS |
| `v9-standby` | `object-seq-all-schemas-standby` | `kbdiag object seq object seq -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `vacuum-all-schemas-standby` | `kbdiag vacuum vacuum -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 3]` | `0` | PASS |
| `v9-standby` | `freeze-all-schemas-standby` | `kbdiag freeze freeze -U system -d kbdiag_lab_shop --all-schemas --limit=20` | `[0, 1, 2, 3]` | `0` | PASS |
| `v9-standby` | `object-index-target-standby-null` | `kbdiag object index object index -U system -d kbdiag_lab_shop idx_orders_merchant_created` | `[0, 1]` | `0` | PASS |
| `v9-standby` | `C-wal-standby` | `kbdiag wal wal -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `C-wal-archive-standby` | `kbdiag wal archive wal archive -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `C-checkpoint-standby` | `kbdiag checkpoint checkpoint -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `C-repl-standby` | `kbdiag repl repl -U system -d test` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `C-slots-target-standby-missing` | `kbdiag slots slots -U system -d test kbdiag_lab_no_such_slot` | `[3]` | `3` | PASS |
| `v9-standby` | `C-cluster-all-events-standby` | `kbdiag cluster cluster -U system --events-limit=0` | `[0, 1, 3]` | `0` | PASS |
| `v9-standby` | `B-profile-standby` | `kbdiag profile profile -U system -d test --duration=3s` | `[0, 1, 3]` | `0` | PASS |

## NOT RUN

- `linux/amd64` binary runtime execution (the 4 `barn` VMs are `aarch64` / `linux/arm64` only; `amd64` is verified via `GOOS=linux GOARCH=amd64 go vet` and unit tests).
- Destructive cluster stop-line branches (`space.disk_full` real disk exhaustion, `freeze` 2^31 XID wraparound stop line) remain `L1/L2_only` per `docs/PLAN.md` safety rules.
