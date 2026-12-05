package scenario

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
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
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 8, BackendXmin: txnU64(77), XactAgeS: f64(999), State: str("idle in transaction")},
	}}
	slots := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "inactive", Active: false, Xmin: txnU64(77)}}}
	r := TxnTarget(facts.Context{}, TxnTargetOptions{Kind: "xid", XID: 77, Slots: &slots},
		act, facts.TxnPrepared{Status: facts.StatusOK},
		facts.LockList{Status: facts.StatusOK})
	if r.Verdict != "OK" {
		t.Fatalf("horizon verdict=%s", r.Verdict)
	}
	if r.Data[facts.TxnTargetID].Rows[0][3] != "horizon_reference" {
		t.Fatalf("wrong match kind: %+v", r.Data[facts.TxnTargetID])
	}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b.Bytes(), []byte("txn.long")) {
		t.Fatalf("horizon session leaked owner finding: %s", b.String())
	}
}
