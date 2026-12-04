#!/usr/bin/env bash
# Dedicated roles avoid modifying the lab's existing kbdiag_ro grants.
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
up)
remote <<'EOF'
sql "create role kbdiag_inj_ro login password 'kbdiag_inj_T3st'"
sql "create role kbdiag_inj_monitor login password 'kbdiag_inj_T3st'"
sql "alter role kbdiag_inj_ro set default_transaction_read_only=on"
sql "alter role kbdiag_inj_monitor set default_transaction_read_only=on"
sql "grant sys_monitor to kbdiag_inj_monitor"
EOF
;;
down)
remote <<'EOF'
sql "drop role if exists kbdiag_inj_ro"
sql "drop role if exists kbdiag_inj_monitor"
EOF
;;
*) usage ;;
esac
