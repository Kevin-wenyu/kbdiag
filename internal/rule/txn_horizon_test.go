package rule

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"slices"
	"testing"
)

func TestTxnHorizonCandidates(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 10, State: str("active"), BackendXID: xid(100), BackendXmin: xid(100), XactAgeS: f64(600)},
		{PID: 11, State: str("active"), BackendXmin: xid(100)},
	}}
	p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "prepared", Transaction: 100}}}
	slots := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "catalog_decoy", Active: true, CatalogXmin: xid(90)}, {Name: "user", Active: true, Xmin: xid(100)}}}
	f := facts.TxnFeedback{Status: facts.StatusOK, Rows: []facts.Feedback{{PID: 12, State: str("streaming"), BackendXmin: xid(100)}}}
	h := TxnHorizon(facts.Context{Role: "primary"}, a, p, &slots, &f, Defaults)
	if h.Verdict != VerdictWARN || h.Coverage != "complete" || *h.Oldest != 90 || *h.UserTable != 100 || *h.Catalog != 90 {
		t.Fatalf("horizon=%+v", h)
	}
	counts := map[string]int{}
	for _, r := range h.Holders {
		counts[r.Kind]++
	}
	if counts["owner"] != 2 || counts["snapshot_reference"] != 2 || counts["slot_retainer"] != 2 || counts["feedback_retainer"] != 1 {
		t.Fatalf("holders=%+v", h.Holders)
	}
	if *h.Row()[2].(*string) != "90" || *h.Row()[3].(*string) != "100" {
		t.Fatal(h.Row())
	}
}

func TestTxnHorizonXIDOrder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bytes int
		ids   []uint64
		want  uint64
	}{
		{"v8 wrap", 4, []uint64{10, 4294967280}, 4294967280},
		{"v9 numeric beyond 32 bits", 8, []uint64{4294967297, 4294967280}, 4294967280},
		{"v9 precision", 8, []uint64{9007199254740993, 9007199254740992}, 9007199254740992},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := facts.SessionActivity{Status: facts.StatusOK}
			for i, x := range tc.ids {
				a.Rows = append(a.Rows, facts.Session{PID: int32(i + 1), BackendXmin: xid(x)})
			}
			slots := facts.SlotList{Status: facts.StatusOK}
			f := facts.TxnFeedback{Status: facts.StatusOK}
			h := TxnHorizon(facts.Context{Caps: facts.Capabilities{XIDBytes: tc.bytes}}, a, facts.TxnPrepared{Status: facts.StatusOK}, &slots, &f, Defaults)
			if *h.Oldest != tc.want || *h.UserTable != tc.want {
				t.Fatalf("oldest=%d user=%d", *h.Oldest, *h.UserTable)
			}
		})
	}
}

func TestTxnHorizonCoverage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		a       facts.SessionActivity
		f       facts.TxnFeedback
		want    Verdict
		missing string
	}{
		{"empty", facts.SessionActivity{Status: facts.StatusOK}, facts.TxnFeedback{Status: facts.StatusOK}, VerdictOK, ""},
		{"masked", facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 1, Query: str("<insufficient privilege>"), BackendXmin: xid(100)}}}, facts.TxnFeedback{Status: facts.StatusOK}, VerdictUNKNOWN, "session.activity.details"},
		{"timeout with warn", facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{inTxn(1, 600)}}, facts.TxnFeedback{Status: facts.StatusSkipped, Reason: "timeout 57014"}, VerdictWARN, facts.TxnFeedbackID},
		{"hidden feedback", facts.SessionActivity{Status: facts.StatusOK}, facts.TxnFeedback{Status: facts.StatusOK, Rows: []facts.Feedback{{PID: 2, BackendXmin: xid(100)}}}, VerdictUNKNOWN, "txn.feedback.backend_xmin"},
		{"timeout", facts.SessionActivity{Status: facts.StatusOK}, facts.TxnFeedback{Status: facts.StatusError}, VerdictUNKNOWN, facts.TxnFeedbackID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slots := facts.SlotList{Status: facts.StatusOK}
			h := TxnHorizon(facts.Context{Role: "primary"}, tc.a, facts.TxnPrepared{Status: facts.StatusOK}, &slots, &tc.f, Defaults)
			if h.Verdict != tc.want {
				t.Fatalf("horizon=%+v", h)
			}
			if tc.missing != "" && (h.Coverage != "partial" || !slices.Contains(h.Missing, tc.missing)) {
				t.Fatalf("missing=%v", h.Missing)
			}
			if tc.name == "empty" && (h.Oldest != nil || h.UserTable != nil || h.Catalog != nil || len(h.Missing) != 0 || len(h.Holders) != 0) {
				t.Fatal(h)
			}
			if tc.name == "masked" && (h.Oldest == nil || *h.Oldest != 100) {
				t.Fatal("lost visible xmin")
			}
		})
	}
}
