package probe

import (
	"strings"
	"testing"
)

func TestTxnFeedbackSQLBoundsAndSources(t *testing.T) {
	q := strings.ToLower(txnFeedbackSQL)
	for _, required := range []string{"backend_xmin::text", "state::text", "sys_stat_replication", "pid <> sys_backend_pid()"} {
		if !strings.Contains(q, required) {
			t.Fatalf("missing %s", required)
		}
	}
	for _, forbidden := range []string{"limit", "txid_current_snapshot", "pg_current_snapshot", "join", "update", "delete"} {
		if strings.Contains(q, forbidden) {
			t.Fatalf("unexpected %s", forbidden)
		}
	}
}
