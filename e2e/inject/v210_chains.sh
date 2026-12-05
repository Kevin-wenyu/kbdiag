#!/usr/bin/env bash
# Focused fixtures for kbdiag v2.1.0 cross-domain E2E chains (kbdiag_inj_* only).
. "$(dirname "$0")/lib.sh"

case "${1:-}:${2:-}" in
up:lock_v21)
  remote <<'EOF'
if [ "$(sql "select sys_is_in_recovery()")" = t ]; then
  hold lock_v21_holder "set sys_stat_statements.track='all';
select pg_advisory_lock(424243);"
  wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_lock_v21_holder' and l.granted and l.locktype='advisory')"
  hold lock_v21_waiter "select pg_advisory_lock(424243);"
else
  sql "create table if not exists kbdiag_inj_lock_v21(i int)"
  hold lock_v21_holder "set sys_stat_statements.track='all';
begin;
lock table kbdiag_inj_lock_v21 in access exclusive mode;"
  wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_lock_v21_holder' and l.granted and l.mode='AccessExclusiveLock')"
  hold lock_v21_waiter "select count(*) from kbdiag_inj_lock_v21;"
fi
wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_lock_v21_waiter' and not l.granted)"
EOF
  ;;
down:lock_v21)
  remote <<'EOF'
release lock_v21_waiter
release lock_v21_holder
wait_for 10 "select not exists(select 1 from sys_stat_activity where application_name like 'kbdiag_inj_lock_v21_%')"
if [ "$(sql "select sys_is_in_recovery()")" = f ]; then
  sql "drop table if exists kbdiag_inj_lock_v21"
fi
EOF
  ;;
up:idle_decoy)
  remote <<'EOF'
hold idle_decoy "select 1;"
wait_for 10 "select exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_idle_decoy' and state='idle')"
EOF
  ;;
down:idle_decoy)
  remote <<'EOF'
release idle_decoy
wait_for 10 "select not exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_idle_decoy')"
EOF
  ;;
up:prepared2)
  remote <<'EOF'
sql "create table if not exists kbdiag_inj_2pc_t1(i int)"
sql "create table if not exists kbdiag_inj_2pc_t2(i int)"
printf '%s\n' "begin;" "insert into kbdiag_inj_2pc_t1 values (1);" "prepare transaction 'kbdiag_inj_2pc_1';" |
  ksql -d test -U system -p 54321 -v ON_ERROR_STOP=1 -q >/dev/null
printf '%s\n' "begin;" "insert into kbdiag_inj_2pc_t2 values (1);" "prepare transaction 'kbdiag_inj_2pc_2';" |
  ksql -d test -U system -p 54321 -v ON_ERROR_STOP=1 -q >/dev/null
hold 2pc_waiter "begin;
lock table kbdiag_inj_2pc_t1 in access exclusive mode;"
wait_for 10 "select count(*)=2 from sys_prepared_xacts where gid in ('kbdiag_inj_2pc_1','kbdiag_inj_2pc_2')"
wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_2pc_waiter' and not l.granted)"
EOF
  ;;
down:prepared2)
  remote <<'EOF'
release 2pc_waiter
wait_for 10 "select not exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_2pc_waiter')"
for g in kbdiag_inj_2pc_1 kbdiag_inj_2pc_2; do
  if [ "$(sql "select count(*) from sys_prepared_xacts where gid='$g'")" != 0 ]; then
    sql "rollback prepared '$g'"
  fi
done
sql "drop table if exists kbdiag_inj_2pc_t1"
sql "drop table if exists kbdiag_inj_2pc_t2"
EOF
  ;;
up:horizon_xmin)
  remote <<'EOF'
sql "create table if not exists kbdiag_inj_xmin_tbl(i int)"
# Hold a snapshot (backend_xmin set) without allocating a transaction ID (backend_xid null).
hold horizon_xmin "begin isolation level repeatable read;
select count(*) from kbdiag_inj_xmin_tbl;"
wait_for 10 "select exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_horizon_xmin' and backend_xmin is not null and backend_xid is null)"
EOF
  ;;
down:horizon_xmin)
  remote <<'EOF'
release horizon_xmin
wait_for 10 "select not exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_horizon_xmin')"
sql "drop table if exists kbdiag_inj_xmin_tbl"
EOF
  ;;
up:slot_v21)
  remote <<'EOF'
sql "select sys_create_physical_replication_slot('kbdiag_inj_slot_v21', true)" >/dev/null
wait_for 10 "select exists(select 1 from sys_replication_slots where slot_name='kbdiag_inj_slot_v21' and not active)"
EOF
  ;;
down:slot_v21)
  remote <<'EOF'
if [ "$(sql "select count(*) from sys_replication_slots where slot_name='kbdiag_inj_slot_v21'")" != 0 ]; then
  sql "select sys_drop_replication_slot('kbdiag_inj_slot_v21')" >/dev/null
fi
EOF
  ;;
up:objects_v21)
  remote <<'EOF'
sql "create schema if not exists kbdiag_inj_v21_s1"
sql "create schema if not exists kbdiag_inj_v21_s2"
sql "create table if not exists kbdiag_inj_v21_s1.t_main(id int, val text)"
sql "create table if not exists kbdiag_inj_v21_s2.t_other(id int)"
sql "create index if not exists kbdiag_inj_idx_dup on kbdiag_inj_v21_s1.t_main(id)"
sql "create index if not exists kbdiag_inj_idx_dup on kbdiag_inj_v21_s2.t_other(id)"
sql "create index if not exists kbdiag_inj_idx_uniq on kbdiag_inj_v21_s1.t_main(val)"
sql "insert into kbdiag_inj_v21_s1.t_main values (1, 'a'), (1, 'b')"
# CREATE UNIQUE INDEX CONCURRENTLY intentionally fails on duplicate rows, leaving a genuine invalid index.
ksql -d test -U system -p 54321 -c "create unique index concurrently kbdiag_inj_idx_bad on kbdiag_inj_v21_s1.t_main(id)" >/dev/null 2>&1 || true
wait_for 10 "select exists(select 1 from sys_class c join pg_namespace n on n.oid=c.relnamespace join sys_index i on i.indexrelid=c.oid where n.nspname='kbdiag_inj_v21_s1' and c.relname='kbdiag_inj_idx_bad' and not i.indisvalid)"
# Execute a tracked SELECT against t_main so sql top -> sql show -> object table/index links directly on live stats.
printf '%s\n' "set sys_stat_statements.track='all';" "select count(*), min(val) from kbdiag_inj_v21_s1.t_main where val = 'a';" "select pg_sleep(0.05), count(*) from kbdiag_inj_v21_s1.t_main;" |
  ksql -d test -U system -p 54321 -v ON_ERROR_STOP=1 -q >/dev/null
EOF
  ;;
down:objects_v21)
  remote <<'EOF'
sql "drop schema if exists kbdiag_inj_v21_s1 cascade"
sql "drop schema if exists kbdiag_inj_v21_s2 cascade"
EOF
  ;;
*)
  echo "usage: KB_TEST_NODE=<barn-node> $0 up|down lock_v21|idle_decoy|prepared2|horizon_xmin|slot_v21|objects_v21" >&2
  exit 64
  ;;
esac
