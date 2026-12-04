#!/usr/bin/env bash
# Reuse bounded, tagged fixtures; no server configuration or catalog data changes.
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
up)
remote <<'EOF'
sql "create role kbdiag_inj_admin superuser login password 'kbdiag_inj_T3st'"
EOF
bash "$(dirname "$0")/conn.sh" up
;;
down)
bash "$(dirname "$0")/conn.sh" down
remote <<'EOF'
sql "drop role if exists kbdiag_inj_admin"
EOF
;;
cancel-up)
remote <<'EOF'
hold check_cancel "begin; lock table sys_stat_archiver in access exclusive mode;"
wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_check_cancel' and l.mode='AccessExclusiveLock' and l.granted)"
EOF
;;
cancel-down)
remote <<'EOF'
release check_cancel
EOF
;;
*) usage ;;
esac
