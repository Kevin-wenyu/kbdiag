package scenario

import (
	"bytes"
	"encoding/json"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"reflect"
	"strings"
	"testing"
)

func TestTxnHorizonLimitAndPartialEvidence(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 1, State: str("active"), BackendXID: xid(9007199254740993), BackendXmin: xid(9007199254740993), XactAgeS: f64(600)},
		{PID: 2, Query: str("<insufficient privilege>"), BackendXmin: xid(9007199254740993)},
	}}
	slots := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "catalog", Active: true, CatalogXmin: xid(9007199254740992)}}}
	feedback := facts.TxnFeedback{Status: facts.StatusSkipped, Reason: "timeout 57014"}
	c := facts.Context{Role: "primary", Caps: facts.Capabilities{XIDBytes: 8}}
	o := TxnOptions{Slots: &slots, Feedback: &feedback, Thresholds: rule.Defaults}
	all := Txn(c, a, facts.TxnPrepared{Status: facts.StatusOK}, o)
	o.Limit = 1
	limited := Txn(c, a, facts.TxnPrepared{Status: facts.StatusOK}, o)
	for _, id := range []string{facts.TxnHorizonID, facts.TxnHorizonHoldersID} {
		if !reflect.DeepEqual(all.Data[id], limited.Data[id]) {
			t.Fatalf("limit changed %s", id)
		}
	}
	if limited.Verdict != rule.VerdictWARN || len(limited.Redacted) == 0 || limited.Data[facts.SessionActivityID].Truncated != 1 {
		t.Fatalf("report=%+v", limited)
	}
	var b bytes.Buffer
	if err := limited.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Data map[string]struct{ Rows [][]any }
	}
	if err := json.Unmarshal(b.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	h := parsed.Data[facts.TxnHorizonID].Rows[0]
	if h[2] != "9007199254740992" || h[3] != "9007199254740993" || h[4] != "9007199254740992" || h[5] != "partial" {
		t.Fatal(h)
	}
	if limited.Data[facts.TxnFeedbackID].Reason == nil || *limited.Data[facts.TxnFeedbackID].Reason != "timeout 57014" {
		t.Fatal("lost timeout reason")
	}
	var txt bytes.Buffer
	if err := limited.WriteText(&txt); err != nil {
		t.Fatal(err)
	}
	rendered := txt.String()
	if strings.Count("\n"+rendered, "\nCOVERAGE\n") > 1 {
		t.Fatalf("duplicate COVERAGE heading:\n%s", rendered)
	}
	if !strings.Contains(rendered, "HORIZON COVERAGE\n----------------") {
		t.Fatalf("missing HORIZON COVERAGE section:\n%s", rendered)
	}
}

func TestTxnHorizonFeedbackAndSlotThresholds(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK}
	p := facts.TxnPrepared{Status: facts.StatusOK}
	slots := facts.SlotList{Status: facts.StatusOK}
	f := facts.TxnFeedback{Status: facts.StatusOK, Rows: []facts.Feedback{{PID: 5, BackendXmin: xid(100), State: str("streaming")}}}
	o := TxnOptions{Slots: &slots, Feedback: &f, Thresholds: rule.Defaults}
	r := Txn(facts.Context{Role: "primary"}, a, p, o)
	if r.Verdict != rule.VerdictOK || r.Data[facts.TxnHorizonID].Rows[0][0] != "OK" {
		t.Fatal(r)
	}
	if *r.Data[facts.TxnFeedbackID].Rows[0][1].(*string) != "100" || r.Data[facts.TxnHorizonHoldersID].Rows[0][1] != "feedback_retainer" {
		t.Fatal(r.Data)
	}
	slots.Rows = []facts.Slot{{Name: "inactive", Xmin: xid(90)}}
	r = Txn(facts.Context{Role: "primary"}, a, p, o)
	if r.Verdict != rule.VerdictWARN || r.Findings[0].ID != "slot.inactive" {
		t.Fatal(r)
	}
	// A missing new source preserves a confirmed existing warning.
	f.Status = facts.StatusError
	r = Txn(facts.Context{Role: "primary"}, a, p, o)
	if r.Verdict != rule.VerdictWARN || r.Data[facts.TxnHorizonID].Rows[0][0] != "WARN" {
		t.Fatal(r)
	}
}

func TestTxnHorizonEmptyJSON(t *testing.T) {
	slots := facts.SlotList{Status: facts.StatusOK}
	f := facts.TxnFeedback{Status: facts.StatusOK}
	r := Txn(facts.Context{Role: "primary"}, facts.SessionActivity{Status: facts.StatusOK}, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{Slots: &slots, Feedback: &f, Thresholds: rule.Defaults})
	var b bytes.Buffer
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Data map[string]struct{ Rows [][]any }
	}
	if err := json.Unmarshal(b.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	h := parsed.Data[facts.TxnHorizonID].Rows[0]
	if r.Verdict != rule.VerdictOK || h[2] != nil || h[3] != nil || h[4] != nil || h[6] == nil || len(h[6].([]any)) != 0 {
		t.Fatal(h)
	}
	for _, id := range []string{facts.TxnHorizonHoldersID, facts.TxnFeedbackID} {
		if parsed.Data[id].Rows == nil || len(parsed.Data[id].Rows) != 0 {
			t.Fatal(parsed.Data[id])
		}
	}
}

func TestTxnStandbyHorizonDoesNotOverrideLocalVerdict(t *testing.T) {
	slots := facts.SlotList{Status: facts.StatusOK}
	for _, age := range []float64{1, 600} {
		a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 42, State: str("active"), XactAgeS: f64(age), BackendXmin: xid(100)}}}
		r := Txn(facts.Context{Role: "standby"}, a, facts.TxnPrepared{Status: facts.StatusNotApplicable}, TxnOptions{Slots: &slots, Thresholds: rule.Defaults})
		want := rule.VerdictOK
		if age == 600 {
			want = rule.VerdictWARN
		}
		if r.Verdict != want {
			t.Fatalf("local verdict=%s want=%s", r.Verdict, want)
		}
		p, ok := r.Data["txn.horizon"]
		if !ok || len(p.Rows) != 1 {
			t.Fatal("missing horizon summary")
		}
		if p.Rows[0][0] != "UNKNOWN" || p.Rows[0][1] != "primary_cleanup" {
			t.Fatalf("summary=%+v", p.Rows)
		}
	}
}
