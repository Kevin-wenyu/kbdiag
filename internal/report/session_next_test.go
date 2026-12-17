package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestSessionNextSupportsIndexRelationLocks(t *testing.T) {
	pid := int32(42)
	rel := "kb_s1.target_pkey"
	v := sessionView{pid: pid, locks: facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: &pid, Locktype: "relation", Relation: &rel, Granted: true, Mode: "RowExclusiveLock"},
	}}}
	var out bytes.Buffer
	v.writeNext(&Report{}, &out)
	if !strings.Contains(out.String(), "kbdiag lock --table 'kb_s1.target_pkey'") {
		t.Fatalf("missing relation lock drill-down: %s", &out)
	}
	if strings.Contains(out.String(), "kbdiag object table ") {
		t.Fatalf("table command cannot inspect an index: %s", &out)
	}
}

func TestSessionBlockAndWaitSources(t *testing.T) {
	lock, ioWait := "Lock", "IO"
	for _, tc := range []struct {
		event    *string
		blockers []int32
		want     string
	}{
		{nil, nil, "-"}, {&ioWait, nil, "-"}, {&lock, nil, "?"}, {&lock, []int32{}, "-"}, {&lock, []int32{21}, "by 21"},
	} {
		if got := formatLocksCol(facts.Session{WaitEventType: tc.event, BlockingPIDs: tc.blockers}, 0, false); got != tc.want {
			t.Errorf("BLOCK=%q, want %q", got, tc.want)
		}
	}
	v := sessionView{}
	wait := 16.0
	x := facts.Lock{WaitS: &wait, WaitExact: true}
	if got := v.waited(x); got != "16s" {
		t.Fatal(got)
	}
	v.locks.WaitEstimated = true
	if got := v.waited(x); got != "<=16s (est.)" {
		t.Fatal(got)
	}
}
