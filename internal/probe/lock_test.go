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
		{"edge sentinel", 1, true, facts.StatusOK},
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
			if tt.name == "row sentinel" && (!strings.Contains(got.Reason, "partial") || rule.Locks(got, rule.Thresholds{}).Verdict != rule.VerdictUNKNOWN) {
				t.Fatal("row overflow was not UNKNOWN")
			}
			if tt.name == "edge sentinel" && !strings.Contains(got.Reason, "partial lock coverage") {
				t.Fatalf("missing edge partial reason: %q", got.Reason)
			}
		})
	}
	pid := int32(101)
	wait := 0.5
	unprobed := boundLockList(facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{PID: &pid, Granted: false, WaitS: &wait}}}, false)
	if unprobed.Status != facts.StatusOK || len(unprobed.Redacted()) != 1 || unprobed.Redacted()[0].Field != "blocked_by" || rule.Locks(unprobed, rule.Thresholds{LockWaitWarnS: 5}).Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("unprobed waiting row did not preserve rows + mark blocked_by redacted + UNKNOWN: status=%s redacted=%+v", unprobed.Status, unprobed.Redacted())
	}
	failed := boundLockList(facts.LockList{Status: facts.StatusError, Reason: "query failed"}, true)
	if failed.Status != facts.StatusError || failed.Reason != "query failed" {
		t.Fatal("query error replaced")
	}
}

func TestLockSQLPrioritizesTargetBeforeBudgets(t *testing.T) {
	for _, q := range []string{lockListSQLBase, lockListSQLWaitStart} {
		for _, part := range []string{"when w.pid = $1 then 0", "where $1 <> 0 and pid = $1", "w.pid in (select pid from related_waiters)", "order by priority, w.pid", "limit 51", "order by priority, pid limit 50", "limit 5001", "from selected_locks l", "when $1 <> 0 and l.pid = $1 then 0", "$1 = any(b.blocked_by)", "where pid = $1", "count(*) > 50"} {
			if !strings.Contains(q, part) {
				t.Errorf("missing target/budget clause %q", part)
			}
		}
	}
}

func TestLockSQLActivity(t *testing.T) {
	for q, source := range map[string]string{lockListSQLBase: "false as wait_exact", lockListSQLWaitStart: "l.waitstart is not null as wait_exact"} {
		for _, part := range []string{source, "a.state::text", "a.query is distinct from '<insufficient privilege>' and a.xact_start is not null", "extract(epoch from now() - a.xact_start)::float8 end as xact_age_s", "a.wait_event_type::text", "a.wait_event::text", "a.client_addr::text", "a.backend_type::text"} {
			if !strings.Contains(q, part) {
				t.Errorf("missing %q", part)
			}
		}
	}
}
