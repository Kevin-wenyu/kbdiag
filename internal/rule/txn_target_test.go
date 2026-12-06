package rule

import (
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func u64Ptr(v uint64) *uint64 { return &v }
func f64Ptr(v float64) *float64 {
	return &v
}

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
		{"gid named xid", false, "", true, "xid", "gid", 0, "xid", false},
		{"gid named gid", false, "", true, "gid", "gid", 0, "gid", false},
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

func TestTxnTargetHorizonOnlyAndProbeFailures(t *testing.T) {
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{
		PID: 41, BackendXmin: u64Ptr(9007199254740993), XactAgeS: f64Ptr(999),
	}}}
	okSlots := &facts.SlotList{Status: facts.StatusOK}
	r := TxnTarget(TxnTargetInput{
		Kind:     "xid",
		XID:      9007199254740993,
		Activity: act,
		Prepared: facts.TxnPrepared{Status: facts.StatusOK},
		Locks:    facts.LockList{Status: facts.StatusOK},
		Slots:    okSlots,
	})
	if r.Verdict != VerdictOK {
		t.Fatalf("horizon-only verdict=%s", r.Verdict)
	}

	// Missing lock or nil/skipped/error slots turns healthy owner/horizon into UNKNOWN.
	for _, tc := range []struct {
		name  string
		act   facts.SessionActivity
		locks facts.LockList
		slots *facts.SlotList
	}{
		{"missing lock probe", act, facts.LockList{Status: facts.StatusError, Reason: "timeout"}, okSlots},
		{"nil slots on horizon", act, facts.LockList{Status: facts.StatusOK}, nil},
		{"skipped slots on horizon", act, facts.LockList{Status: facts.StatusOK}, &facts.SlotList{Status: facts.StatusSkipped}},
		{"error slots on healthy owner", facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 5, BackendXID: u64Ptr(501), XactAgeS: f64Ptr(1)}}}, facts.LockList{Status: facts.StatusOK}, &facts.SlotList{Status: facts.StatusError}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rErr := TxnTarget(TxnTargetInput{
				Kind:     "xid",
				XID:      9007199254740993,
				Activity: tc.act,
				Prepared: facts.TxnPrepared{Status: facts.StatusOK},
				Locks:    tc.locks,
				Slots:    tc.slots,
			})
			if tc.name == "error slots on healthy owner" {
				rErr = TxnTarget(TxnTargetInput{
					Kind:     "xid",
					XID:      501,
					Activity: tc.act,
					Prepared: facts.TxnPrepared{Status: facts.StatusOK},
					Locks:    tc.locks,
					Slots:    tc.slots,
				})
			}
			if rErr.Verdict != VerdictUNKNOWN {
				t.Fatalf("%s verdict=%s, want UNKNOWN", tc.name, rErr.Verdict)
			}
		})
	}

	// Nil slots must NOT mask a confirmed WARN on owner or inactive slot paths.
	longOwner := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 9, BackendXID: u64Ptr(88), XactAgeS: f64Ptr(999)}}}
	if got := TxnTarget(TxnTargetInput{Kind: "xid", XID: 88, Activity: longOwner, Prepared: facts.TxnPrepared{Status: facts.StatusOK}, Locks: facts.LockList{Status: facts.StatusOK}, Slots: nil}); got.Verdict != VerdictWARN {
		t.Fatalf("nil slots masked owner WARN: got %s", got.Verdict)
	}
}

func TestTxnTargetGIDNamedKeywordAndCustomThresholds(t *testing.T) {
	for _, gid := range []string{"xid", "gid"} {
		r := TxnTarget(TxnTargetInput{
			Kind:       "gid",
			GID:        gid,
			Activity:   facts.SessionActivity{Status: facts.StatusOK},
			Prepared:   facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: gid, Owner: "u", Database: "db", AgeS: 5, Transaction: 88}}},
			Locks:      facts.LockList{Status: facts.StatusOK},
			Slots:      &facts.SlotList{Status: facts.StatusOK},
			Thresholds: Thresholds{PreparedWarnS: 2, XactWarnS: 2, LockWaitWarnS: 2},
		})
		if r.Verdict != VerdictWARN {
			t.Fatalf("gid=%q with custom PreparedWarnS=2 verdict=%s, want WARN", gid, r.Verdict)
		}
	}

	// Masked or untracked owner session must be UNKNOWN, never OK or stale WARN.
	for _, tc := range []struct {
		name string
		sess facts.Session
	}{
		{"masked", facts.Session{PID: 5, BackendXID: u64Ptr(500), Query: strPtr("<insufficient privilege>")}},
		{"untracked", facts.Session{PID: 6, BackendXID: u64Ptr(500), State: strPtr("disabled"), XactAgeS: f64Ptr(9999)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := TxnTarget(TxnTargetInput{
				Kind:     "xid",
				XID:      500,
				Activity: facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{tc.sess}},
				Prepared: facts.TxnPrepared{Status: facts.StatusOK},
				Locks:    facts.LockList{Status: facts.StatusOK},
			})
			if r.Verdict != VerdictUNKNOWN {
				t.Fatalf("%s owner verdict=%s, want UNKNOWN", tc.name, r.Verdict)
			}
		})
	}
}

func TestTxnTargetConfirmedWaitAndConcurrent2PCAmbiguity(t *testing.T) {
	// Young owner blocking waiter for 20s must raise WARN (lock.waiting).
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{
		PID: 10, BackendXID: u64Ptr(100), XactAgeS: f64Ptr(25), State: strPtr("idle in transaction"),
	}}}
	locks := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{
		PID: i32(20), Locktype: "relation", Relation: strPtr("public.t"), Mode: "AccessShareLock",
		Granted: false, WaitS: f64Ptr(20), BlockedBy: []int32{10},
	}}}
	r := TxnTarget(TxnTargetInput{
		Kind:       "xid",
		XID:        100,
		Activity:   act,
		Prepared:   facts.TxnPrepared{Status: facts.StatusOK},
		Locks:      locks,
		Slots:      &facts.SlotList{Status: facts.StatusOK},
		Thresholds: Thresholds{XactWarnS: 300, LockWaitWarnS: 10, PreparedWarnS: 900},
	})
	if r.Verdict != VerdictWARN {
		t.Fatalf("young owner blocking waiter verdict=%s, want WARN", r.Verdict)
	}

	// Two concurrent 2PCs: [0] waiter excluded from BlockingPIDs and surfaced as ambiguity.
	prep2 := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: "a", Transaction: 10, AgeS: 5}, {GID: "b", Transaction: 20, AgeS: 5},
	}}
	locks2 := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{
		PID: i32(44), Locktype: "relation", Relation: strPtr("public.t"), Granted: false, BlockedBy: []int32{0},
	}}}
	an := AnalyzeTxnTarget(TxnTargetInput{
		Kind: "gid", GID: "a", Activity: facts.SessionActivity{Status: facts.StatusOK}, Prepared: prep2, Locks: locks2,
	})
	if len(an.Target.BlockingPIDs) != 0 {
		t.Fatalf("concurrent 2PCs must not attribute waiter PIDs: %+v", an.Target.BlockingPIDs)
	}
	res := TxnTarget(TxnTargetInput{
		Kind: "gid", GID: "a", Activity: facts.SessionActivity{Status: facts.StatusOK}, Prepared: prep2, Locks: locks2,
	})
	if res.Verdict != VerdictUNKNOWN {
		t.Fatalf("concurrent 2PC ambiguity verdict=%s, want UNKNOWN", res.Verdict)
	}
	found := false
	for _, f := range res.Findings {
		if f.ID == "txn.prepared_blocker_ambiguous" && strings.Contains(f.Symptom, "multiple 2PC active") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing ambiguity finding: %+v", res.Findings)
	}
}

func TestTxnTargetNotFoundAndStandby(t *testing.T) {
	r := TxnTarget(TxnTargetInput{
		Kind:     "xid",
		XID:      123,
		Activity: facts.SessionActivity{Status: facts.StatusOK},
		Prepared: facts.TxnPrepared{Status: facts.StatusNotApplicable},
		Locks:    facts.LockList{Status: facts.StatusOK},
	})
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
	nfFields := r.Findings[0].Evidence[0].Fields
	if nfFields["target_kind"] != "xid" || *(nfFields["target_xid"].(*string)) != "123" || nfFields["target_gid"].(*string) != nil {
		t.Fatalf("txn.not_found evidence = %#v", nfFields)
	}

	r = TxnTarget(TxnTargetInput{
		Kind:     "gid",
		GID:      "  gid  ",
		Activity: facts.SessionActivity{Status: facts.StatusOK},
		Prepared: facts.TxnPrepared{Status: facts.StatusNotApplicable},
		Locks:    facts.LockList{Status: facts.StatusOK},
	})
	if r.Verdict != VerdictUNKNOWN || !strings.Contains(r.Findings[0].Symptom, "primary") {
		t.Fatalf("standby gid verdict/findings unexpected: verdict=%s findings=%+v", r.Verdict, r.Findings)
	}
	naFields := r.Findings[0].Evidence[0].Fields
	if naFields["target_kind"] != "gid" || naFields["target_xid"].(*string) != nil || *(naFields["target_gid"].(*string)) != "  gid  " {
		t.Fatalf("txn.gid_standby_na evidence = %#v", naFields)
	}
}
