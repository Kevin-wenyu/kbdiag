package scenario

import (
	"slices"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type TxnTargetOptions struct {
	Kind       string
	XID        uint64
	GID        string
	Thresholds rule.Thresholds
	Slots      *facts.SlotList
}

// TxnTarget builds the target summary, judges full unfiltered facts, and
// filters each report table to target-relevant rows.
func TxnTarget(c facts.Context, args ...any) *report.Report {
	opt := TxnTargetOptions{}
	var activity facts.SessionActivity
	var prepared facts.TxnPrepared
	var locks facts.LockList
	for _, a := range args {
		switch v := a.(type) {
		case TxnTargetOptions:
			opt = v
		case *facts.SlotList:
			opt.Slots = v
		case rule.Thresholds:
			opt.Thresholds = v
		case facts.SessionActivity:
			activity = v
		case facts.TxnPrepared:
			prepared = v
		case facts.LockList:
			locks = v
		}
	}
	if opt.Thresholds == (rule.Thresholds{}) {
		opt.Thresholds = rule.Defaults
	}

	in := rule.TxnTargetInput{
		Kind:       opt.Kind,
		XID:        opt.XID,
		GID:        opt.GID,
		Activity:   activity,
		Prepared:   prepared,
		Locks:      locks,
		Slots:      opt.Slots,
		Thresholds: opt.Thresholds,
	}
	an := rule.AnalyzeTxnTarget(in)
	res := rule.TxnTarget(in)

	filteredActivity := facts.SessionActivity{Status: activity.Status, Reason: activity.Reason, Rows: []facts.Session{}}
	seenPIDs := map[int32]bool{}
	for _, s := range an.OwnerSessions {
		if !seenPIDs[s.PID] {
			seenPIDs[s.PID] = true
			filteredActivity.Rows = append(filteredActivity.Rows, s)
		}
	}
	for _, s := range an.HorizonSessions {
		if !seenPIDs[s.PID] {
			seenPIDs[s.PID] = true
			filteredActivity.Rows = append(filteredActivity.Rows, s)
		}
	}

	filteredPrepared := facts.TxnPrepared{Status: prepared.Status, Reason: prepared.Reason, Rows: an.MatchedPrepared}
	if filteredPrepared.Rows == nil {
		filteredPrepared.Rows = []facts.Prepared{}
	}
	filteredLocks := facts.LockList{
		Status:        locks.Status,
		Reason:        locks.Reason,
		Rows:          an.RelevantLocks,
		EdgesPartial:  locks.EdgesPartial,
		WaitEstimated: locks.WaitEstimated,
	}
	if filteredLocks.Rows == nil {
		filteredLocks.Rows = []facts.Lock{}
	}

	rep := report.New("txn", c, res)
	rep.AddProbe(facts.TxnTargetID, facts.StatusOK, "", facts.TxnTargetColumns, [][]any{an.Target.Row()}, 0)

	txnLongRows := an.OwnerSessions
	if txnLongRows == nil {
		txnLongRows = []facts.Session{}
	}
	rep.AddProbe(facts.TxnLongID, activity.Status, activity.Reason, facts.SessionColumns, rows(txnLongRows), 0)
	rep.AddProbe(facts.TxnPreparedID, prepared.Status, prepared.Reason, facts.PreparedColumns, rows(filteredPrepared.Rows), 0)
	rep.AddProbe(facts.SessionActivityID, activity.Status, activity.Reason, facts.SessionColumns, rows(filteredActivity.Rows), 0)
	rep.AddProbe(facts.LockListID, locks.Status, locks.Reason, facts.LockColumns, rows(filteredLocks.Rows), 0)
	if opt.Slots != nil {
		filteredSlots := an.RelatedSlots
		if filteredSlots == nil {
			filteredSlots = []facts.Slot{}
		}
		rep.AddProbe(facts.SlotListID, opt.Slots.Status, opt.Slots.Reason, facts.SlotColumns, rows(filteredSlots), 0)
	} else {
		rep.AddProbe(facts.SlotListID, facts.StatusSkipped, "slot horizon not collected", facts.SlotColumns, nil, 0)
	}

	// Preserve redaction entries that touch filtered/analyzed target rows.
	var redacted []facts.Redaction
	for _, s := range filteredActivity.Rows {
		if s.Masked() || s.Untracked() {
			redacted = activity.Redacted()
			break
		}
	}
	for _, l := range filteredLocks.Rows {
		if l.Masked && l.WaitS == nil && !l.Granted {
			for _, rd := range locks.Redacted() {
				if !slices.Contains(redacted, rd) {
					redacted = append(redacted, rd)
				}
			}
			break
		}
	}
	if locks.EdgesPartial {
		for _, rd := range locks.Redacted() {
			if !slices.Contains(redacted, rd) {
				redacted = append(redacted, rd)
			}
		}
	}
	rep.AddRedacted(redacted)
	rep.SetTxnTarget(an.Target, filteredLocks)
	return rep
}
