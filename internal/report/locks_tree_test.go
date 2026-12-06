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

func TestLockTreeCoalescesOnlyEquivalentLeafSiblingsExplicitPIDs(t *testing.T) {
	u, a, q := "appuser", "worker", "UPDATE orders SET status = 'paid' WHERE id = $1"
	otherQ := "SELECT count(*) FROM orders"
	rel := "public.orders"
	rows := []facts.Lock{
		{PID: int32Ptr(50448), Locktype: "relation", Relation: &rel, Mode: "AccessExclusiveLock", Granted: true, User: &u, App: &a},
		// Non-contiguous identical leaf siblings (50455 intentionally absent!).
		{PID: int32Ptr(50454), Locktype: "relation", Relation: &rel, Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(4), BlockedBy: []int32{50448}, User: &u, App: &a, Query: &q},
		{PID: int32Ptr(50456), Locktype: "relation", Relation: &rel, Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(6), BlockedBy: []int32{50448}, User: &u, App: &a, Query: &q},
		{PID: int32Ptr(50457), Locktype: "relation", Relation: &rel, Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(5), BlockedBy: []int32{50448}, User: &u, App: &a, Query: &q},
		{PID: int32Ptr(50458), Locktype: "relation", Relation: &rel, Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(5), BlockedBy: []int32{50448}, User: &u, App: &a, Query: &q},
		// Sibling with different SQL must NOT be coalesced into the group above.
		{PID: int32Ptr(50459), Locktype: "relation", Relation: &rel, Mode: "AccessShareLock", Granted: false, WaitS: float64Ptr(2), BlockedBy: []int32{50448}, User: &u, App: &a, Query: &otherQ},
	}
	rep := New("locks", facts.Context{Role: "primary", User: "system", Location: "local"}, rule.Result{Verdict: rule.VerdictWARN})
	rep.AddProbe(facts.LockListID, facts.StatusOK, "", facts.LockColumns, nil, 0)
	rep.SetLocksView(rows, LocksViewOptions{Tree: true, Limit: 20})

	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "PID 50454,50456,50457,50458 (4 sessions)") {
		t.Fatalf("expected explicit comma-separated coalesced PID list, got:\n%s", out)
	}
	if strings.Contains(out, "50454..50458") {
		t.Fatalf("must not use '..' range for non-contiguous PIDs:\n%s", out)
	}
	if !strings.Contains(out, "waited 4s..6s") && !strings.Contains(out, "(4s..6s)") {
		t.Fatalf("expected wait-age range 4s..6s in coalesced leaf:\n%s", out)
	}
	if !strings.Contains(out, "PID 50459") || !strings.Contains(out, otherQ) {
		t.Fatalf("non-equivalent sibling 50459 missing or merged:\n%s", out)
	}
}
