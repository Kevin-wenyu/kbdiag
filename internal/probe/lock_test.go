package probe

import (
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestLockCollectionBudgets(t *testing.T) {
	for _, tt := range []struct {
		name  string
		count int
		edges bool
		want  facts.Status
	}{
		{"within", lockRowBudget, false, facts.StatusOK},
		{"row sentinel", lockRowBudget + 1, false, facts.StatusSkipped},
		{"edge sentinel", 1, true, facts.StatusSkipped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := make([]facts.Lock, tt.count)
			for i := range rows {
				rows[i].Granted = true
			}
			got := boundLockList(facts.LockList{Status: facts.StatusOK, Rows: rows}, tt.edges)
			if got.Status != tt.want || len(got.Rows) > lockRowBudget {
				t.Fatalf("status=%s rows=%d", got.Status, len(got.Rows))
			}
			if tt.want != facts.StatusOK && (!strings.Contains(got.Reason, "partial") || rule.Locks(got, rule.Thresholds{}).Verdict != rule.VerdictUNKNOWN) {
				t.Fatal("incomplete coverage was not UNKNOWN")
			}
		})
	}
	unknown := boundLockList(facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{Granted: false}}}, false)
	if unknown.Status != facts.StatusSkipped {
		t.Fatal("unprobed waiting row treated as complete")
	}
	failed := boundLockList(facts.LockList{Status: facts.StatusError, Reason: "query failed"}, true)
	if failed.Status != facts.StatusError || failed.Reason != "query failed" {
		t.Fatal("query error replaced")
	}
}

func TestLockSQLPrioritizesTargetBeforeBudgets(t *testing.T) {
	for _, q := range []string{lockListSQLBase, lockListSQLWaitStart} {
		for _, part := range []string{"when w.pid = $1 then 0", "where $1 <> 0 and pid = $1", "w.pid in (select pid from related_waiters)", "order by priority, w.pid", "limit 201", "order by priority, pid limit 200", "limit 5001", "from selected_locks l", "$1 = any(b.blocked_by)", "where pid = $1", "count(*) > 200"} {
			if !strings.Contains(q, part) {
				t.Errorf("missing target/budget clause %q", part)
			}
		}
	}
}
