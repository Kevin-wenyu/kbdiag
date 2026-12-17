package probe

import (
	"context"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestWaitSummaryXactSource(t *testing.T) {
	_, aggregate, ok := strings.Cut(waitSummarySQL, "max(extract(epoch from now() - xact_start))")
	if !ok {
		t.Fatal("missing oldest transaction")
	}
	aggregate, _, _ = strings.Cut(aggregate, "as oldest_xact_s")
	for _, clause := range []string{"backend_type = 'client backend'", "query is distinct from '<insufficient privilege>'", "state <> 'disabled'", "xact_start is not null"} {
		if !strings.Contains(aggregate, clause) {
			t.Errorf("missing %s", clause)
		}
	}
	if len(facts.WaitColumns) != 5 || len((facts.Wait{}).Row()) != 5 {
		t.Fatal("wait.summary columns changed")
	}
}

func TestStatusLockWaitSources(t *testing.T) {
	_, filter, _ := strings.Cut(waitSummarySQL, "as oldest_xact_s,")
	for _, clause := range []string{"backend_type = 'client backend'", "query is distinct from '<insufficient privilege>'", "state = 'active'", "wait_event_type = 'Lock'"} {
		if !strings.Contains(filter, clause) {
			t.Errorf("missing %s", clause)
		}
	}
	for _, clause := range []string{"count(distinct pid)", "now() - waitstart", "not granted", "waitstart is not null", "pid = any($1::int4[])"} {
		if !strings.Contains(statusLockWaitSQL, clause) {
			t.Errorf("missing %s", clause)
		}
	}
	if strings.Contains(statusLockWaitSQL, "state_change") || strings.Contains(statusLockWaitSQL, "coalesce") {
		t.Fatal("estimated or synthetic duration")
	}
}

func TestStatusLockWaitSkip(t *testing.T) {
	var info facts.Context
	w := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{{PIDs: []int32{11, 12, 13}, LockClientPIDs: []int32{12, 13}}}}
	got := StatusLockWait(context.Background(), nil, info, w)
	if got.Status != facts.StatusNotApplicable || got.Total != 2 || got.MaxS != nil {
		t.Fatalf("unsupported: %+v", got)
	}
	info.Caps.HasLockWaitStart = true
	w.Rows[0].LockClientPIDs = nil
	got = StatusLockWait(context.Background(), nil, info, w)
	if got.Status != facts.StatusNotApplicable || got.Total != 0 || got.MaxS != nil {
		t.Fatalf("no client lock waits: %+v", got)
	}
	w.Status = facts.StatusSkipped
	got = StatusLockWait(context.Background(), nil, info, w)
	if got.Status != facts.StatusSkipped {
		t.Fatalf("missing summary: %+v", got)
	}
}
