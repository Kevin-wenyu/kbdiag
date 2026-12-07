package facts

import "strconv"

const TxnFeedbackID = "txn.feedback"
const TxnHorizonID = "txn.horizon"
const TxnHorizonHoldersID = "txn.horizon_holders"

var FeedbackColumns = []string{"pid", "backend_xmin", "state"}
var HorizonColumns = []string{"verdict", "scope", "oldest_observed_xid", "user_table_candidate_xid", "catalog_candidate_xid", "coverage", "missing_sources"}
var HorizonHolderColumns = []string{"xid", "kind", "source", "identity", "scope"}

// XIDString preserves full XID precision in additive JSON fields.
func XIDString(x *uint64) *string {
	if x == nil {
		return nil
	}
	s := strconv.FormatUint(*x, 10)
	return &s
}

type Feedback struct {
	PID         int32
	BackendXmin *uint64
	State       *string
}

func (f Feedback) Row() []any { return []any{f.PID, XIDString(f.BackendXmin), f.State} }

type TxnFeedback struct {
	Status Status
	Reason string
	Rows   []Feedback
}

// A NULL replication state signals hidden view columns; a NULL xmin alone
// is normal when the replica is not sending hot_standby_feedback.
func (f TxnFeedback) Redacted() []Redaction {
	n := 0
	for _, r := range f.Rows {
		if r.State == nil {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return []Redaction{{ProbeID: TxnFeedbackID, Field: "backend_xmin", Reason: ReasonInsufficientPrivilege, RowsAffected: n}, {ProbeID: TxnFeedbackID, Field: "state", Reason: ReasonInsufficientPrivilege, RowsAffected: n}}
}

type HorizonHolder struct {
	XID                           uint64
	Kind, Source, Identity, Scope string
}

func (h HorizonHolder) Row() []any {
	return []any{strconv.FormatUint(h.XID, 10), h.Kind, h.Source, h.Identity, h.Scope}
}
