package scenario

import (
	"fmt"
	"strconv"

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

// TxnTarget builds the target summary and filters every detail probe.
// It accepts TxnTargetOptions as args[1] for direct tests and also the legacy
// positional kind/xid/gid/slots arguments.
func TxnTarget(c facts.Context, args ...any) *report.Report {
	opt := TxnTargetOptions{}
	for _, a := range args {
		switch v := a.(type) {
		case TxnTargetOptions:
			opt = v
		case string:
			if opt.Kind == "" && (v == "xid" || v == "gid") {
				opt.Kind = v
			} else if opt.Kind == "gid" {
				opt.GID = v
			}
		case uint64:
			opt.XID = v
		case *facts.SlotList:
			opt.Slots = v
		case rule.Thresholds:
			opt.Thresholds = v
		}
	}
	if opt.Thresholds == (rule.Thresholds{}) {
		opt.Thresholds = rule.Defaults
	}

	var activity facts.SessionActivity
	var prepared facts.TxnPrepared
	var locks facts.LockList
	for _, a := range args {
		switch v := a.(type) {
		case facts.SessionActivity:
			activity = v
		case facts.TxnPrepared:
			prepared = v
		case facts.LockList:
			locks = v
		}
	}

	row := facts.TxnTargetRow{TargetKind: opt.Kind, MatchKind: "none",
		OwnerPIDs: []int32{}, HorizonRefs: []string{}, BlockingPIDs: []int32{}, BlockedByPIDs: []int32{}}
	if opt.Kind == "xid" {
		s := strconv.FormatUint(opt.XID, 10)
		row.TargetXID = &s
	} else if opt.Kind == "gid" {
		g := opt.GID
		row.TargetGID = &g
	}

	filteredActivity := facts.SessionActivity{Status: activity.Status, Reason: activity.Reason, Rows: []facts.Session{}}
	filteredPrepared := facts.TxnPrepared{Status: prepared.Status, Reason: prepared.Reason, Rows: []facts.Prepared{}}
	filteredLocks := facts.LockList{Status: locks.Status, Reason: locks.Reason, Rows: []facts.Lock{}, EdgesPartial: locks.EdgesPartial, WaitEstimated: locks.WaitEstimated}

	if opt.Kind == "xid" {
		for _, s := range activity.Rows {
			if s.BackendXID != nil && *s.BackendXID == opt.XID {
				row.OwnerPIDs = append(row.OwnerPIDs, s.PID)
				filteredActivity.Rows = append(filteredActivity.Rows, s)
			} else if s.BackendXmin != nil && *s.BackendXmin == opt.XID {
				row.HorizonRefs = append(row.HorizonRefs, fmt.Sprintf("session:%d(backend_xmin)", s.PID))
			}
		}
		for _, p := range prepared.Rows {
			if p.Transaction == opt.XID {
				filteredPrepared.Rows = append(filteredPrepared.Rows, p)
				g := p.GID
				o := p.Owner
				d := p.Database
				a := p.AgeS
				row.MatchKind = "owner"
				row.PreparedGID, row.PreparedOwner, row.PreparedDatabase, row.PreparedAgeS = &g, &o, &d, &a
			}
		}
		if opt.Slots != nil {
			for _, s := range opt.Slots.Rows {
				if s.Xmin != nil && *s.Xmin == opt.XID {
					row.HorizonRefs = append(row.HorizonRefs, fmt.Sprintf("slot:%s(xmin)", s.Name))
				}
				if s.CatalogXmin != nil && *s.CatalogXmin == opt.XID {
					row.HorizonRefs = append(row.HorizonRefs, fmt.Sprintf("slot:%s(catalog_xmin)", s.Name))
				}
			}
		}
		if len(row.OwnerPIDs) > 0 || len(filteredPrepared.Rows) > 0 {
			row.MatchKind = "owner"
		} else if len(row.HorizonRefs) > 0 {
			row.MatchKind = "horizon_reference"
		}
	} else if opt.Kind == "gid" {
		for _, p := range prepared.Rows {
			if p.GID == opt.GID {
				filteredPrepared.Rows = append(filteredPrepared.Rows, p)
				g, o, d, a := p.GID, p.Owner, p.Database, p.AgeS
				row.MatchKind = "owner"
				row.PreparedGID, row.PreparedOwner, row.PreparedDatabase, row.PreparedAgeS = &g, &o, &d, &a
				for _, s := range activity.Rows {
					if s.BackendXID != nil && *s.BackendXID == p.Transaction {
						row.OwnerPIDs = append(row.OwnerPIDs, s.PID)
						filteredActivity.Rows = append(filteredActivity.Rows, s)
					}
				}
			}
		}
	}

	ambiguousPrepared := len(prepared.Rows) > 1
	for _, l := range locks.Rows {
		relevant := false
		if opt.Kind == "gid" && len(filteredPrepared.Rows) == 1 {
			p := filteredPrepared.Rows[0]
			if l.PID == nil && l.Granted && l.XID != nil {
				if tx, err := strconv.ParseUint(*l.XID, 10, 64); err == nil && tx == p.Transaction {
					relevant = true
				}
			}
			if l.PID != nil {
				for _, pid := range row.OwnerPIDs {
					if *l.PID == pid {
						relevant = true
					}
				}
			}
		}
		if !l.Granted && len(l.BlockedBy) > 0 {
			for _, b := range l.BlockedBy {
				if b == 0 && opt.Kind == "gid" && len(filteredPrepared.Rows) == 1 {
					if l.PID != nil {
						row.BlockingPIDs = append(row.BlockingPIDs, *l.PID)
					}
					relevant = true
				}
				if b == 0 && ambiguousPrepared {
					relevant = false
				}
				for _, pid := range row.OwnerPIDs {
					if b == pid {
						if l.PID != nil {
							row.BlockingPIDs = append(row.BlockingPIDs, *l.PID)
						}
						relevant = true
					}
				}
			}
		}
		if opt.Kind == "xid" {
			if l.PID != nil {
				for _, pid := range row.OwnerPIDs {
					if *l.PID == pid {
						relevant = true
					}
				}
				for _, b := range l.BlockedBy {
					for _, pid := range row.OwnerPIDs {
						if b == pid {
							row.BlockedByPIDs = append(row.BlockedByPIDs, *l.PID)
							relevant = true
						}
					}
				}
			}
			for _, p := range filteredPrepared.Rows {
				if l.PID == nil && l.Granted && l.XID != nil {
					if tx, err := strconv.ParseUint(*l.XID, 10, 64); err == nil && tx == p.Transaction {
						relevant = true
					}
				}
			}
		}
		if relevant {
			filteredLocks.Rows = append(filteredLocks.Rows, l)
		}
	}

	r := rule.TxnTarget(opt.Kind, opt.XID, opt.GID, filteredActivity, filteredPrepared, filteredLocks, opt.Slots)
	rep := report.New("txn", c, r)
	rep.AddProbe(facts.TxnTargetID, facts.StatusOK, "", facts.TxnTargetColumns, [][]any{row.Row()}, 0)

	txnLongRows := []facts.Session{}
	if row.MatchKind == "owner" {
		txnLongRows = filteredActivity.Rows
	}
	rep.AddProbe(facts.TxnLongID, facts.StatusOK, "", facts.SessionColumns, rows(txnLongRows), 0)
	rep.AddProbe(facts.TxnPreparedID, prepared.Status, prepared.Reason, facts.PreparedColumns, rows(filteredPrepared.Rows), 0)
	rep.AddProbe(facts.SessionActivityID, activity.Status, activity.Reason, facts.SessionColumns, rows(filteredActivity.Rows), 0)
	rep.AddProbe(facts.LockListID, filteredLocks.Status, filteredLocks.Reason, facts.LockColumns, rows(filteredLocks.Rows), 0)
	if opt.Slots != nil {
		filteredSlots := facts.SlotList{Status: opt.Slots.Status, Reason: opt.Slots.Reason, Rows: []facts.Slot{}}
		for _, s := range opt.Slots.Rows {
			if opt.Kind == "xid" && ((s.Xmin != nil && *s.Xmin == opt.XID) || (s.CatalogXmin != nil && *s.CatalogXmin == opt.XID)) {
				filteredSlots.Rows = append(filteredSlots.Rows, s)
			}
		}
		rep.AddProbe(facts.SlotListID, filteredSlots.Status, filteredSlots.Reason, facts.SlotColumns, rows(filteredSlots.Rows), 0)
	} else {
		rep.AddProbe(facts.SlotListID, facts.StatusSkipped, "slot horizon not collected", facts.SlotColumns, nil, 0)
	}
	rep.AddRedacted(activity.Redacted())
	rep.AddRedacted(locks.Redacted())
	rep.SetTxnTarget(row)
	return rep
}
