package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestPartialLockCoverageUnknown(t *testing.T) {
	pid := int32(9001)
	l := facts.LockList{Status: facts.StatusSkipped, Reason: "partial lock coverage: truncated=true; blocker budget exceeded", Rows: []facts.Lock{{PID: &pid, Granted: true}}}
	lock := Locks(facts.Context{}, l, LocksOptions{FilterPID: pid})
	session, _ := Session(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: pid}}}, l, SessionOptions{PID: pid})
	for _, rep := range []*report.Report{lock, session} {
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("verdict=%s", rep.Verdict)
		}
		var b bytes.Buffer
		if err := rep.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "partial lock coverage") {
			t.Fatal("missing partial warning")
		}
		b.Reset()
		if err := rep.WriteJSON(&b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "partial lock coverage") {
			t.Fatal("missing JSON partial warning")
		}
	}
}

func TestSessionIncludesBlockedWaiterAfterFirstFifty(t *testing.T) {
	target := int32(9000)
	l := facts.LockList{Status: facts.StatusOK}
	for i := int32(1); i <= 80; i++ {
		pid := i
		blockers := []int32{10000}
		if i == 80 {
			blockers = []int32{target}
		}
		l.Rows = append(l.Rows, facts.Lock{PID: &pid, BlockedBy: blockers, WaitS: new(float64)})
	}
	rep, found := Session(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: target}}}, l, SessionOptions{PID: target})
	p := rep.Data[facts.LockListID]
	if !found || len(p.Rows) != 1 || *p.Rows[0][0].(*int32) != 80 {
		t.Fatalf("target waiter lost: %+v", p)
	}
}
