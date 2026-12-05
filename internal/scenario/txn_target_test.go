package scenario

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func txnU64(v uint64) *uint64 { return &v }

func TestTxnTargetWideXIDJSONRoundTrip(t *testing.T) {
	r := TxnTarget(facts.Context{}, TxnTargetOptions{
		Kind: "xid", XID: 9007199254740993,
	}, facts.SessionActivity{Status: facts.StatusOK},
		facts.TxnPrepared{Status: facts.StatusOK},
		facts.LockList{Status: facts.StatusOK})
	p := r.Data[facts.TxnTargetID]
	if p.Status != facts.StatusOK || len(p.Rows) != 1 {
		t.Fatalf("target probe: %+v", p)
	}
	raw, err := json.Marshal(p.Rows[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"9007199254740993"`)) {
		t.Fatalf("XID not serialized as decimal string: %s", raw)
	}
	var decoded []any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded[1] != "9007199254740993" {
		t.Fatalf("XID round-trip=%v", decoded[1])
	}
}

func TestTxnTargetGIDRawSpaceAndNotFound(t *testing.T) {
	r := TxnTarget(facts.Context{}, TxnTargetOptions{
		Kind: "gid", GID: "  gid  ",
	}, facts.SessionActivity{Status: facts.StatusOK},
		facts.TxnPrepared{Status: facts.StatusOK},
		facts.LockList{Status: facts.StatusOK})
	if r.Verdict != "UNKNOWN" {
		t.Fatalf("verdict=%s", r.Verdict)
	}
	p := r.Data[facts.TxnTargetID]
	row := p.Rows[0]
	gid, ok := row[2].(*string)
	if !ok || gid == nil || *gid != "  gid  " {
		t.Fatalf("raw GID changed: %v", row)
	}
	if row[3] != "none" {
		t.Fatalf("match_kind=%v", row[3])
	}
}

func TestTxnTargetHorizonAndOwnerIsolation(t *testing.T) {
	// Session-only horizon reference (no matching slot) must classify as horizon_reference / OK,
	// without inheriting the holder session's own age or issuing txn.not_found.
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 8, BackendXmin: txnU64(77), XactAgeS: f64(999), State: str("idle in transaction")},
	}}
	slots := facts.SlotList{Status: facts.StatusOK}
	r := TxnTarget(facts.Context{}, TxnTargetOptions{Kind: "xid", XID: 77, Slots: &slots},
		act, facts.TxnPrepared{Status: facts.StatusOK},
		facts.LockList{Status: facts.StatusOK})
	if r.Verdict != "OK" {
		t.Fatalf("session-only horizon verdict=%s", r.Verdict)
	}
	if r.Data[facts.TxnTargetID].Rows[0][3] != "horizon_reference" {
		t.Fatalf("wrong match kind: %+v", r.Data[facts.TxnTargetID])
	}
	if len(r.Data[facts.TxnLongID].Rows) != 0 {
		t.Fatalf("horizon holder leaked into txn.long: %+v", r.Data[facts.TxnLongID])
	}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b.Bytes(), []byte("txn.long")) || bytes.Contains(b.Bytes(), []byte("txn.not_found")) {
		t.Fatalf("unexpected finding in horizon text: %s", b.String())
	}
}

func TestTxnTargetDirectionsDedupConcurrent2PCAndCustomThresholds(t *testing.T) {
	slots := facts.SlotList{Status: facts.StatusOK}
	// Owner PID 10 (blocks PID 20 & PID 21, and waits on PID 30) with deduplicated sets.
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 10, BackendXID: txnU64(100), XactAgeS: f64(5), State: str("active")},
	}}
	locks := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(10), Locktype: "relation", Mode: "AccessShareLock", Granted: false, WaitS: f64(3), BlockedBy: []int32{30, 30}},
		{PID: i32(20), Locktype: "relation", Mode: "AccessExclusiveLock", Granted: false, WaitS: f64(15), BlockedBy: []int32{10}},
		{PID: i32(20), Locktype: "tuple", Mode: "ExclusiveLock", Granted: false, WaitS: f64(15), BlockedBy: []int32{10}},
	}}
	r := TxnTarget(facts.Context{}, TxnTargetOptions{
		Kind:       "xid",
		XID:        100,
		Slots:      &slots,
		Thresholds: rule.Thresholds{XactWarnS: 300, PreparedWarnS: 900, LockWaitWarnS: 10},
	}, act, facts.TxnPrepared{Status: facts.StatusOK}, locks)
	row := r.Data[facts.TxnTargetID].Rows[0]
	blocking := row[10].([]int32)
	blockedBy := row[11].([]int32)
	if !slices.Equal(blocking, []int32{20}) || !slices.Equal(blockedBy, []int32{30}) {
		t.Fatalf("directions/dedup mismatch: blocking=%v blockedBy=%v", blocking, blockedBy)
	}
	if r.Verdict != rule.VerdictWARN {
		t.Fatalf("confirmed lock wait should be WARN, got %s", r.Verdict)
	}

	// Single 2PC via --xid must attribute blocked_by=[0] waiter just like --gid.
	prepSingle := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "p1", Owner: "u", Database: "d", AgeS: 5, Transaction: 700}}}
	locks2PC := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(44), Locktype: "relation", Relation: str("public.t"), Mode: "AccessShareLock", Granted: false, WaitS: f64(2), BlockedBy: []int32{0}},
	}}
	rxid := TxnTarget(facts.Context{}, TxnTargetOptions{Kind: "xid", XID: 700, Slots: &slots},
		facts.SessionActivity{Status: facts.StatusOK}, prepSingle, locks2PC)
	if !slices.Equal(rxid.Data[facts.TxnTargetID].Rows[0][10].([]int32), []int32{44}) {
		t.Fatalf("--xid sole 2PC blocking_pids = %v, want [44]", rxid.Data[facts.TxnTargetID].Rows[0][10])
	}

	// Concurrent 2PCs via --gid must NOT attribute waiter 44 AND must surface ambiguity finding.
	prepMulti := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: "p1", Owner: "u", Database: "d", AgeS: 5, Transaction: 700},
		{GID: "p2", Owner: "u", Database: "d", AgeS: 5, Transaction: 701},
	}}
	rmulti := TxnTarget(facts.Context{}, TxnTargetOptions{Kind: "gid", GID: "p1", Slots: &slots},
		facts.SessionActivity{Status: facts.StatusOK}, prepMulti, locks2PC)
	if len(rmulti.Data[facts.TxnTargetID].Rows[0][10].([]int32)) != 0 {
		t.Fatalf("concurrent 2PC attributed waiter PIDs: %v", rmulti.Data[facts.TxnTargetID].Rows[0][10])
	}
	var text bytes.Buffer
	_ = rmulti.WriteText(&text)
	if !bytes.Contains(text.Bytes(), []byte("txn.prepared_blocker_ambiguous")) {
		t.Fatalf("missing ambiguity finding in report:\n%s", text.String())
	}
}
