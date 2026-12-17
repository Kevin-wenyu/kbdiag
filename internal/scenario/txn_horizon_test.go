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
	if strings.Contains(rendered, "COVERAGE") || !strings.Contains(rendered, "timeout 57014") || !strings.Contains(rendered, "older horizon holder may exist") {
		t.Fatalf("incorrect inline coverage:\n%s", rendered)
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

func TestTxnNarrowText(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 999991, BackendXID: xid(123), Usename: str("用户"), ClientAddr: str("192.0.2.112"), Datname: str("数据库"), ApplicationName: str("报表"), State: str("active"), Query: str("select '中文\x1b\u202e'")}}}
	p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{Transaction: 113, GID: "prep:b;c"}, {Transaction: 114, GID: "中文"}}}
	ctx := facts.Context{Role: "primary", Endpoint: "example.com:54321", Host: "example.com", Port: 54321, User: "system", Database: "test"}
	r := Txn(ctx, a, p, TxnOptions{Thresholds: rule.Defaults})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	normalize := func() string { return strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "\\\n", " ")), " ") }
	s := normalize()
	const base = "kbdiag -h 'example.com' -p 54321 -U 'system' -d 'test' "
	for _, want := range []string{"PID 999991", "用户@192.0.2.112/数据库", "app=报表", "中文", base + "txn --gid 'prep:b;c'", base + "lock"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q:\n%s", want, s)
		}
	}
	for _, bad := range []string{"\x1b", "\u202e", "--gid '中文'", "txn --json", "----", "HORIZON COVERAGE"} {
		if strings.Contains(s, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
	p.Rows = p.Rows[1:]
	b.Reset()
	if err := Txn(ctx, a, p, TxnOptions{Thresholds: rule.Defaults}).WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if s := normalize(); strings.Contains(s, "--gid") || !strings.Contains(s, base+"lock") || !strings.Contains(s, "gid=中文") {
		t.Fatal(s)
	}

}

func TestTxnMalformedHorizon(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	r := Txn(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK}, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{})
	h := r.Data[facts.TxnHorizonID].Rows
	h[0][6] = 42
	r.AddProbe(facts.TxnHorizonHoldersID, facts.StatusOK, "", facts.HorizonHolderColumns, [][]any{{1}, {1, 2, 3, 4, 5}}, 0)
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "invalid holder") || !strings.Contains(b.String(), "invalid missing sources") {
		t.Fatal(b.String())
	}
	h[0][5], h[0][6] = "partial", []string{}
	b.Reset()
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "partial coverage") {
		t.Fatal(b.String())
	}
	h[0] = nil
	b.Reset()
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "invalid horizon summary") {
		t.Fatal(b.String())
	}
}

func TestTxnTargetNarrowText(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	for _, o := range []TxnTargetOptions{{Kind: "gid", GID: "prep:b;c"}, {Kind: "xid", XID: 123}} {
		r := TxnTarget(facts.Context{Role: "primary"}, o, facts.SessionActivity{Status: facts.StatusOK}, facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "prep:b;c", Transaction: 123, Owner: "应用\u202e"}}}, facts.LockList{Status: facts.StatusOK})
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		s := b.String()
		if !strings.Contains(s, "target="+o.Kind) || !strings.Contains(s, "kbdiag lock") || !strings.Contains(s, "应用") || strings.ContainsAny(s, "\u202e\x1b") || strings.Contains(s, "----") {
			t.Fatal(s)
		}
	}
}
