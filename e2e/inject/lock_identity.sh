#!/usr/bin/env bash
# Cloning a dedicated seed preserves relation OIDs without writing system catalogs.
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
up)
remote <<'EOF'
sql "create database kbdiag_inj_oid_seed template template0"
ksql -d kbdiag_inj_oid_seed -U system -p 54321 -v ON_ERROR_STOP=1 -qc "create table kbdiag_inj_local_decoy(i int)"
sql "create database kbdiag_inj_oid_other template kbdiag_inj_oid_seed"
ksql -d kbdiag_inj_oid_other -U system -p 54321 -v ON_ERROR_STOP=1 -qc "alter table kbdiag_inj_local_decoy rename to kbdiag_inj_foreign"
for tag in oid_holder oid_waiter; do
  stmt="begin; lock table kbdiag_inj_foreign in access exclusive mode;"
  [ "$tag" = oid_holder ] || stmt="select * from kbdiag_inj_foreign;"
  setsid bash -c '{ printf "%s\n" "$1"; exec sleep 3600; } | ksql "dbname=kbdiag_inj_oid_other user=system port=54321 application_name=kbdiag_inj_$2" -q' _ "$stmt" "$tag" </dev/null >/dev/null 2>&1 &
  echo $! >"$PIDDIR/$tag.pid"
  if [ "$tag" = oid_holder ]; then
    wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_oid_holder' and l.mode='AccessExclusiveLock' and l.granted)"
  fi
done
wait_for 10 "select exists(select 1 from sys_locks l join sys_stat_activity a using(pid) where a.application_name='kbdiag_inj_oid_waiter' and not l.granted)"
EOF
;;
down)
remote <<'EOF'
release oid_waiter
release oid_holder
sql "drop database if exists kbdiag_inj_oid_other"
sql "drop database if exists kbdiag_inj_oid_seed"
EOF
;;
*) usage ;;
esac
