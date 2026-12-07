package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type TxnOptions struct {
	Limit      int
	Thresholds rule.Thresholds
	// Slots includes slot xmin/catalog_xmin in the observed vacuum horizon.
	// nil is incomplete coverage and cannot establish an OK verdict.
	Slots    *facts.SlotList
	Feedback *facts.TxnFeedback
}

// Txn builds the txn report: sessions inside a transaction (an xid, an xmin
// or a transaction start), plus the masked and untracked rows that may be,
// and every prepared transaction. The rules judge every row; --limit only
// narrows the sessions shown.
func Txn(c facts.Context, a facts.SessionActivity, p facts.TxnPrepared, o TxnOptions) *report.Report {
	r := rule.Txn(a, p, o.Thresholds)
	h := rule.TxnHorizon(c, a, p, o.Slots, o.Feedback, o.Thresholds)
	if c.Role != "standby" && o.Slots != nil {
		r = rule.Merge(r, rule.Slots(*o.Slots))
	}
	if c.Role != "standby" && h.Coverage != "complete" {
		r = rule.Merge(r, rule.Result{Verdict: rule.VerdictUNKNOWN})
	}
	if o.Slots == nil || (o.Slots.Status != facts.StatusOK && o.Slots.Status != facts.StatusNotApplicable) {
		r = rule.Merge(r, rule.Result{Verdict: rule.VerdictUNKNOWN})
	}
	rep := report.New("txn", c, r)
	var shown []facts.Session
	for _, s := range a.Rows {
		if s.Masked() || s.Untracked() || s.XactAgeS != nil || s.BackendXID != nil || s.BackendXmin != nil {
			shown = append(shown, s)
		}
	}
	rep.AddProbe(facts.SessionActivityID, a.Status, a.Reason, facts.SessionColumns, rows(shown), o.Limit)
	rep.AddProbe(facts.TxnPreparedID, p.Status, p.Reason, facts.PreparedColumns, rows(p.Rows), 0)
	rep.AddRedacted(a.Redacted())
	rep.AddProbe(facts.TxnHorizonID, facts.StatusOK, "", facts.HorizonColumns, [][]any{h.Row()}, 0)
	rep.AddProbe(facts.TxnHorizonHoldersID, facts.StatusOK, "", facts.HorizonHolderColumns, rows(h.Holders), 0)
	if o.Feedback != nil {
		rep.AddProbe(facts.TxnFeedbackID, o.Feedback.Status, o.Feedback.Reason, facts.FeedbackColumns, rows(o.Feedback.Rows), 0)
		rep.AddRedacted(o.Feedback.Redacted())
	} else {
		rep.AddProbe(facts.TxnFeedbackID, facts.StatusSkipped, "replication feedback not collected", facts.FeedbackColumns, nil, 0)
	}
	if o.Slots != nil {
		rep.AddProbe(facts.SlotListID, o.Slots.Status, o.Slots.Reason, facts.SlotColumns, rows(o.Slots.Rows), 0)
	} else {
		rep.AddProbe(facts.SlotListID, facts.StatusSkipped, "slot horizon not collected", facts.SlotColumns, nil, 0)
	}
	rep.SetTxnWithSlots(a, p, o.Slots, o.Limit)
	return rep
}
