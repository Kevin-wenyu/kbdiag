package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func int32Ptr(v int32) *int32 { return &v }
func float64Ptr(v float64) *float64 {
	return &v
}

func TestLockTreeDistinguishesUnprobedFromEmptyAndUnprobedHolders(t *testing.T) {
	rows := []facts.Lock{
		// Normal non-waiting root holder (10) blocking child waiter (20).
		{PID: int32Ptr(10), Locktype: "relation", Mode: "AccessExclusiveLock", Granted: true},
		{PID: int32Ptr(20), Locktype: "relation", Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(12), BlockedBy: []int32{10}},
		// Leaf waiting node whose blocker lookup was unprobed (BlockedBy == nil).
		{PID: int32Ptr(30), Locktype: "relation", Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(3), BlockedBy: nil},
		// Leaf waiting node that was probed at snapshot time and had no visible blocker ([]int32{}).
		{PID: int32Ptr(40), Locktype: "relation", Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(2), BlockedBy: []int32{}},
		// Waiting intermediate holder (50) that blocks (60), while (50)'s own blocker lookup is unprobed (BlockedBy == nil).
		{PID: int32Ptr(50), Locktype: "relation", Mode: "RowExclusiveLock", Granted: true},
		{PID: int32Ptr(50), Locktype: "relation", Mode: "ShareUpdateExclusiveLock", Granted: false, WaitS: float64Ptr(15), BlockedBy: nil},
		{PID: int32Ptr(60), Locktype: "relation", Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(5), BlockedBy: []int32{50}},
	}
	rep := New("locks", facts.Context{Role: "primary", User: "system", Location: "local"}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	rep.AddProbe(facts.LockListID, facts.StatusOK, "", facts.LockColumns, nil, 0)
	rep.SetLocksView(rows, LocksViewOptions{Tree: true, Limit: 20})

	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"PID 10 [root holder]",
		"PID 30 [blocker unprobed]",
		"PID 40 [no visible blocker at snapshot]",
		"PID 50 [root holder; blocker unprobed]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in lock tree output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "[blocker unknown]") {
		t.Fatalf("unexpected legacy [blocker unknown] label in output:\n%s", out)
	}
}
