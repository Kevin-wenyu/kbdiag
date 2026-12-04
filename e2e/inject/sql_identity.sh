#!/usr/bin/env bash
# Session-local collection only: preserve global track=none and existing statistics.
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
up)
remote <<'EOF'
sql "create role kbdiag_inj_sql_user login password 'kbdiag_inj_T3st'"
sql "alter role kbdiag_inj_sql_user set sys_stat_statements.track='all'"
sql "create database kbdiag_inj_sql_db"
for db in test kbdiag_inj_sql_db; do
  for usr in system kbdiag_inj_sql_user; do
    printf '%s\n' "set sys_stat_statements.track='all';" "set role $usr;" "select pg_sleep(0.03), 920202;" "select pg_sleep(0.03), 920202;" |
      ksql -d "$db" -U system -p 54321 -v ON_ERROR_STOP=1 -q >/dev/null
  done
done
hold sql_active "set sys_stat_statements.track='all';
select pg_sleep(120), 920202;"
for db in test kbdiag_inj_sql_db; do
  for usr in system kbdiag_inj_sql_user; do
    [ "$db/$usr" != test/system ] || continue
    tag="sql_decoy_${db}_${usr}"
    # SET ROLE changes profile userid but not activity usesysid: use a real login for active decoys.
    opts=""
    stmts="set sys_stat_statements.track='all'; select pg_sleep(120), 920202;"
    if [ "$usr" != system ]; then
      opts="host=127.0.0.1 password=kbdiag_inj_T3st"
      stmts="select pg_sleep(120), 920202;"
    fi
    setsid bash -c '{ printf "%s\n" "$1"; exec sleep 3600; } | ksql "dbname=$3 user=$4 port=54321 application_name=kbdiag_inj_$2 $5" -q' _ "$stmts" "$tag" "$db" "$usr" "$opts" </dev/null >/dev/null 2>&1 &
    echo $! >"$PIDDIR/$tag.pid"
  done
done
wait_for 10 "select exists(select 1 from sys_stat_activity where application_name='kbdiag_inj_sql_active' and state='active')"
wait_for 10 "select count(*)=3 from sys_stat_activity where application_name like 'kbdiag_inj_sql_decoy_%' and state='active'"
EOF
;;
down)
remote <<'EOF'
release sql_active
for db in test kbdiag_inj_sql_db; do
  for usr in system kbdiag_inj_sql_user; do
    release "sql_decoy_${db}_${usr}"
  done
done
sql "drop database if exists kbdiag_inj_sql_db"
sql "drop role if exists kbdiag_inj_sql_user"
EOF
;;
*) usage ;;
esac
