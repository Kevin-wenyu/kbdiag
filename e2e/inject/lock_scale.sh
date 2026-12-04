#!/usr/bin/env bash
# 55 waiters exceed the 50-PID edge budget; the last one must still drill correctly.
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
up)
remote <<'EOF'
available=$(sql "select current_setting('max_connections')::int - (select count(*) from sys_stat_activity)")
[ "$available" -ge 65 ] || { echo "need 65 free connections, have $available" >&2; exit 1; }
hold scale_holder "select pg_advisory_lock(920202);"
wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_scale_holder' and l.locktype='advisory' and l.granted)"
for i in $(seq 1 55); do
  # A slow expression before the lock distinguishes waitstart from query/state start on V9.
  hold "scale_$i" "select pg_advisory_lock(920202) from (select pg_sleep(4)) delay;"
done
wait_for 30 "select count(*)=55 from sys_locks l join sys_stat_activity a using(pid) where a.application_name like 'kbdiag_inj_scale_%' and not l.granted"
EOF
;;
down)
remote <<'EOF'
for i in $(seq 1 55); do release "scale_$i"; done
release scale_holder
wait_for 10 "select not exists(select 1 from sys_stat_activity where application_name like 'kbdiag_inj_scale_%')"
EOF
;;
*) usage ;;
esac
