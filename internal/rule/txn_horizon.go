package rule

import (
	"fmt"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type Horizon struct {
	Verdict                    Verdict
	Oldest, UserTable, Catalog *uint64
	Coverage                   string
	Missing                    []string
	Holders                    []facts.HorizonHolder
}

func (h Horizon) Row() []any {
	return []any{string(h.Verdict), "primary_cleanup", facts.XIDString(h.Oldest), facts.XIDString(h.UserTable), facts.XIDString(h.Catalog), h.Coverage, h.Missing}
}

// TxnHorizon describes observed candidates, never proof that a dead tuple is
// retained. V8 comparison follows xid wraparound; V9 uses numeric xid8 order.
func TxnHorizon(c facts.Context, a facts.SessionActivity, p facts.TxnPrepared, slots *facts.SlotList, f *facts.TxnFeedback, th Thresholds) Horizon {
	h := Horizon{Coverage: "complete", Missing: []string{}, Holders: []facts.HorizonHolder{}}
	add := func(x *uint64, kind, source, identity, scope string) {
		if x != nil && *x >= 3 {
			h.Holders = append(h.Holders, facts.HorizonHolder{XID: *x, Kind: kind, Source: source, Identity: identity, Scope: scope})
		}
	}
	if a.Status != facts.StatusOK {
		h.Missing = append(h.Missing, facts.SessionActivityID)
	}
	for _, s := range a.Rows {
		add(s.BackendXID, "owner", "session.activity.backend_xid", fmt.Sprintf("pid:%d", s.PID), "user_table")
		add(s.BackendXmin, "snapshot_reference", "session.activity.backend_xmin", fmt.Sprintf("pid:%d", s.PID), "user_table")
	}
	if len(a.Redacted()) > 0 {
		h.Missing = append(h.Missing, "session.activity.details")
	}
	if p.Status != facts.StatusOK {
		h.Missing = append(h.Missing, facts.TxnPreparedID)
	}
	for _, r := range p.Rows {
		add(&r.Transaction, "owner", "txn.prepared.transaction", r.GID, "user_table")
	}
	if slots == nil || slots.Status != facts.StatusOK {
		h.Missing = append(h.Missing, facts.SlotListID)
	}
	if slots != nil {
		for _, s := range slots.Rows {
			add(s.Xmin, "slot_retainer", "slot.list.xmin", s.Name, "user_table")
			add(s.CatalogXmin, "slot_retainer", "slot.list.catalog_xmin", s.Name, "catalog")
		}
	}
	if f == nil || f.Status != facts.StatusOK {
		h.Missing = append(h.Missing, facts.TxnFeedbackID)
	}
	if f != nil {
		for _, r := range f.Rows {
			add(r.BackendXmin, "feedback_retainer", "txn.feedback.backend_xmin", fmt.Sprintf("pid:%d", r.PID), "user_table")
		}
		if len(f.Redacted()) > 0 {
			h.Missing = append(h.Missing, "txn.feedback.backend_xmin")
		}
	}
	if c.Role == "standby" {
		h.Missing = append(h.Missing, "primary.replication_slots", "primary.replication_feedback")
	}
	older := func(a, b uint64) bool {
		if !c.Caps.Is64BitXID() && a <= 0xffffffff && b <= 0xffffffff {
			return int32(uint32(a)-uint32(b)) < 0
		}
		return a < b
	}
	// Stable source/kind order makes tied owners and references reproducible.
	sort.SliceStable(h.Holders, func(i, j int) bool {
		a, b := h.Holders[i], h.Holders[j]
		if a.XID != b.XID {
			return older(a.XID, b.XID)
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Identity < b.Identity
	})
	minimum := func(dst **uint64, x uint64) {
		if *dst == nil || older(x, **dst) {
			v := x
			*dst = &v
		}
	}
	for _, r := range h.Holders {
		minimum(&h.Oldest, r.XID)
		if r.Scope == "catalog" {
			minimum(&h.Catalog, r.XID)
		} else {
			minimum(&h.UserTable, r.XID)
		}
	}
	result := Txn(a, p, th)
	if slots != nil {
		result = Merge(result, Slots(*slots))
	}
	if len(h.Missing) > 0 {
		h.Coverage = "partial"
		result = Merge(result, Result{Verdict: VerdictUNKNOWN})
	}
	h.Verdict = result.Verdict
	// A standby cannot conclude primary cleanup coverage, even with local WARN.
	if c.Role == "standby" {
		h.Verdict = VerdictUNKNOWN
	}
	return h
}
