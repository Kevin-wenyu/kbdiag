package rule

import (
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func u64Ptr(v uint64) *uint64 { return &v }

func TestParseTxnDrillFlags(t *testing.T) {
	tests := []struct {
		name     string
		xset     bool
		xid      string
		gset     bool
		gid      string
		wantKind string
		wantXID  uint64
		wantGID  string
		wantErr  bool
	}{
		{"xid", true, "9007199254740993", false, "", "xid", 9007199254740993, "", false},
		{"gid", false, "", true, " gid ", "gid", 0, " gid ", false},
		{"mutual", true, "1", true, "g", "", 0, "", true},
		{"empty xid", true, "", false, "", "", 0, "", true},
		{"zero", true, "0", false, "", "", 0, "", true},
		{"hex", true, "0x10", false, "", "", 0, "", true},
		{"negative", true, "-1", false, "", "", 0, "", true},
		{"space", true, " 1", false, "", "", 0, "", true},
		{"overflow", true, "18446744073709551616", false, "", "", 0, "", true},
		{"empty gid", false, "", true, "", "", 0, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, xid, gid, err := ParseTxnDrillFlags(tt.xset, tt.xid, tt.gset, tt.gid)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
			if kind != tt.wantKind || xid != tt.wantXID || gid != tt.wantGID {
				t.Fatalf("got %q,%d,%q", kind, xid, gid)
			}
		})
	}
}

func TestTxnTargetHorizonOnly(t *testing.T) {
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{
		PID: 41, BackendXmin: u64Ptr(9007199254740993),
	}}}
	r := TxnTarget("xid", uint64(9007199254740993), "", act,
		facts.TxnPrepared{Status: facts.StatusOK}, facts.LockList{Status: facts.StatusOK},
		(*facts.SlotList)(nil))
	if r.Verdict != VerdictOK {
		t.Fatalf("horizon-only verdict=%s", r.Verdict)
	}
}

func TestTxnTargetNotFoundAndStandby(t *testing.T) {
	r := TxnTarget("xid", uint64(123), "",
		facts.SessionActivity{Status: facts.StatusOK},
		facts.TxnPrepared{Status: facts.StatusNotApplicable},
		facts.LockList{Status: facts.StatusOK}, (*facts.SlotList)(nil))
	if r.Verdict != VerdictUNKNOWN {
		t.Fatalf("verdict=%s", r.Verdict)
	}
	foundStandbyNote := false
	for _, f := range r.Findings {
		if f.ID == "txn.prepared_standby_note" {
			foundStandbyNote = true
		}
	}
	if !foundStandbyNote {
		t.Fatal("missing standby prepared note")
	}

	r = TxnTarget("gid", uint64(0), "  gid  ",
		facts.SessionActivity{Status: facts.StatusOK},
		facts.TxnPrepared{Status: facts.StatusNotApplicable},
		facts.LockList{Status: facts.StatusOK}, (*facts.SlotList)(nil))
	if r.Verdict != VerdictUNKNOWN {
		t.Fatalf("standby verdict=%s", r.Verdict)
	}
	if !strings.Contains(r.Findings[0].Symptom, "primary") {
		t.Fatalf("missing standby symptom: %+v", r.Findings)
	}
}

func TestTxnTargetMultiple2PCAmbiguous(t *testing.T) {
	prepared := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: "a", Transaction: 10}, {GID: "b", Transaction: 20},
	}}
	locks := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{
		PID: i32(44), Locktype: "relation", Relation: strPtr("public.t"),
		Granted: false, BlockedBy: []int32{0},
	}}}
	r := TxnTarget("gid", uint64(0), "a", facts.SessionActivity{Status: facts.StatusOK},
		prepared, locks, (*facts.SlotList)(nil))
	found := false
	for _, f := range r.Findings {
		if f.ID == "txn.prepared_blocker_ambiguous" {
			found = true
			if !strings.Contains(f.Symptom, "multiple 2PC active") {
				t.Fatalf("ambiguous evidence text: %s", f.Symptom)
			}
		}
	}
	if !found {
		t.Fatal("missing multiple-2PC ambiguity finding")
	}
}
