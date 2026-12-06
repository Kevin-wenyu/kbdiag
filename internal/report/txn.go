package report

import (
	"fmt"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"io"
	"sort"
	"strings"
)

type txnView struct {
	activity facts.SessionActivity
	prepared facts.TxnPrepared
	slots    *facts.SlotList
	limit    int
	xid64    bool
}

func (r *Report) SetTxn(a facts.SessionActivity, p facts.TxnPrepared, limit int) {
	r.SetTxnWithSlots(a, p, nil, limit)
}

// SetTxnWithSlots includes replication slot xmin/catalog_xmin in the horizon.
// A nil snapshot is explicitly reported as not collected.
func (r *Report) SetTxnWithSlots(a facts.SessionActivity, p facts.TxnPrepared, slots *facts.SlotList, limit int) {
	r.txn = &txnView{activity: a, prepared: p, slots: slots, limit: limit, xid64: r.xid64}
}
func olderXID(a, b uint64, xid64 bool) bool {
	if !xid64 && a <= 0xffffffff && b <= 0xffffffff {
		return int32(uint32(a)-uint32(b)) < 0
	}
	return a < b
}
func (v *txnView) write(r *Report, w io.Writer) error {
	pal := paletteFor(w)
	diagnosticSection(w, pal, "OVERVIEW")
	v.writeOldest(w)
	if err := v.writeOpen(w); err != nil {
		return err
	}
	if err := v.writePrepared(w); err != nil {
		return err
	}
	width := termWidth(w)
	nextStarted := false
	next := func() {
		if !nextStarted {
			diagnosticSection(w, pal, "NEXT")
			nextStarted = true
		}
	}
	rows := append([]facts.Session(nil), v.activity.Rows...)
	sort.SliceStable(rows, func(i, j int) bool { return txnPriorityLess(rows[i], rows[j], v.xid64) })
	for _, s := range rows {
		if v.activity.Status == facts.StatusOK && (s.BackendXID != nil || s.BackendXmin != nil || (!s.Masked() && !s.Untracked() && s.XactAgeS != nil)) {
			next()
			writeNextLine(w, pal, r, "  - inspect horizon/transaction: ", fmt.Sprintf("kbdiag session %d", s.PID), "", width)
			break
		}
	}
	if v.slots != nil && v.slots.Status == facts.StatusOK {
		for _, s := range v.slots.Rows {
			if s.Xmin != nil || s.CatalogXmin != nil {
				next()
				writeNextLine(w, pal, r, "  - inspect slot horizon: ", "kbdiag slots", "", width)
				break
			}
		}
	}
	if len(v.prepared.Rows) > 0 && v.prepared.Status == facts.StatusOK {
		next()
		writeNextLine(w, pal, r, "  - check 2PC coordinator before commit/rollback: ", "kbdiag txn --json", "", width)
	}

	return nil
}

func sessionHorizon(s facts.Session, xid64 bool) (id uint64, hasID, isXID bool) {
	switch {
	case s.BackendXID != nil && s.BackendXmin != nil:
		if olderXID(*s.BackendXmin, *s.BackendXID, xid64) {
			return *s.BackendXmin, true, false
		}
		return *s.BackendXID, true, true
	case s.BackendXID != nil:
		return *s.BackendXID, true, true
	case s.BackendXmin != nil:
		return *s.BackendXmin, true, false
	default:
		return 0, false, false
	}
}

// txnPriorityLess ranks sessions by oldest vacuum horizon first, breaking ties
// in favor of actual backend_xid transaction owners over snapshot-only xmin
// retainers, then non-masked/tracked transaction age descending.
func txnPriorityLess(si, sj facts.Session, xid64 bool) bool {
	idI, hasI, isXIDI := sessionHorizon(si, xid64)
	idJ, hasJ, isXIDJ := sessionHorizon(sj, xid64)
	if hasI != hasJ {
		return hasI
	}
	if hasI && idI != idJ {
		return olderXID(idI, idJ, xid64)
	}
	if isXIDI != isXIDJ {
		return isXIDI
	}
	if (si.BackendXID != nil) != (sj.BackendXID != nil) {
		return si.BackendXID != nil
	}
	x, y := si.XactAgeS, sj.XactAgeS
	if si.Masked() || si.Untracked() {
		x = nil
	}
	if sj.Masked() || sj.Untracked() {
		y = nil
	}
	if (x == nil) != (y == nil) {
		return x != nil
	}
	if x != nil && *x != *y {
		return *x > *y
	}
	return si.PID < sj.PID
}
func (v *txnView) writeOldest(w io.Writer) {
	pal := paletteFor(w)
	type holder struct {
		xid   uint64
		label string
	}
	var hs []holder
	if v.prepared.Status == facts.StatusOK {
		for _, p := range v.prepared.Rows {
			hs = append(hs, holder{p.Transaction, "2PC " + p.GID + " (prepared xid owner)"})
		}
	}
	if v.activity.Status == facts.StatusOK {
		rows := append([]facts.Session(nil), v.activity.Rows...)
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].PID < rows[j].PID })
		for _, s := range rows {
			if s.BackendXID != nil {
				hs = append(hs, holder{*s.BackendXID, fmt.Sprintf("backend PID %d xid (transaction owner)", s.PID)})
			}
		}
		for _, s := range rows {
			if s.BackendXmin != nil && (s.BackendXID == nil || *s.BackendXID != *s.BackendXmin) {
				hs = append(hs, holder{*s.BackendXmin, fmt.Sprintf("backend PID %d xmin (snapshot horizon)", s.PID)})
			}
		}
	}
	if v.slots != nil && v.slots.Status == facts.StatusOK {
		slots := append([]facts.Slot(nil), v.slots.Rows...)
		sort.SliceStable(slots, func(i, j int) bool { return slots[i].Name < slots[j].Name })
		for _, s := range slots {
			if s.Xmin != nil {
				hs = append(hs, holder{*s.Xmin, "slot " + s.Name + " xmin"})
			}
			if s.CatalogXmin != nil {
				hs = append(hs, holder{*s.CatalogXmin, "slot " + s.Name + " catalog_xmin"})
			}
		}
	}
	var missing []string
	if v.activity.Status != facts.StatusOK {
		missing = append(missing, facts.SessionActivityID)
	}
	if v.prepared.Status != facts.StatusOK && v.prepared.Status != facts.StatusNotApplicable {
		missing = append(missing, facts.TxnPreparedID)
	}
	if v.slots == nil || (v.slots.Status != facts.StatusOK && v.slots.Status != facts.StatusNotApplicable) {
		missing = append(missing, facts.SlotListID)
	}
	if len(hs) == 0 {
		diagnosticLine(w, pal, "  oldest observed xid/xmin : none", "")
	} else {
		oldest := hs[0].xid
		for _, h := range hs[1:] {
			if olderXID(h.xid, oldest, v.xid64) {
				oldest = h.xid
			}
		}
		diagnosticLine(w, pal, fmt.Sprintf("  oldest observed xid/xmin : %d", oldest), "1;33")
		for _, h := range hs {
			if h.xid == oldest {
				diagnosticLine(w, pal, "  +- horizon holder : "+h.label, "1;33")
			}
		}
	}
	if len(missing) > 0 {
		diagnosticLine(w, pal, "  incomplete : "+strings.Join(missing, ", ")+" not collected", "1;33")
		diagnosticLine(w, pal, "  > an older horizon holder may exist", "2")
	}
}
func (v *txnView) writeOpen(w io.Writer) error {
	pal := paletteFor(w)
	if v.activity.Status != facts.StatusOK {
		diagnosticStatus(w, facts.SessionActivityID, v.activity.Status, v.activity.Reason)
		return nil
	}
	var shown []facts.Session
	hidden := 0
	for _, s := range v.activity.Rows {
		ids := s.BackendXID != nil || s.BackendXmin != nil
		switch {
		case s.Masked() || s.Untracked():
			if ids {
				shown = append(shown, s)
			} else {
				hidden++
			}
		case ids || s.XactAgeS != nil:
			shown = append(shown, s)
		}
	}
	sort.SliceStable(shown, func(i, j int) bool {
		return txnPriorityLess(shown[i], shown[j], v.xid64)
	})
	if len(shown) == 0 && hidden == 0 {
		diagnosticLine(w, pal, "  No open transactions observed", "")
		return nil
	}
	diagnosticSection(w, pal, "OPEN TRANSACTIONS")
	diagnosticLine(w, pal, fmt.Sprintf("  open : %d | hidden/untracked without visible xid : %d", len(shown), hidden), "")
	total := len(shown)
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	for _, s := range shown {
		state, xact, sql := cell(s.State), "-", deref(s.Query)
		switch {
		case s.Masked():
			state, xact, sql = "?", "?", "?"
		case s.Untracked():
			xact, sql = "?", "?"
		default:
			if s.XactAgeS != nil {
				xact = duration(*s.XactAgeS)
			}
		}
		diagnosticLine(w, pal, fmt.Sprintf("  +- PID %d | %s | xact %s", s.PID, state, xact), "1")
		diagnosticLine(w, pal, fmt.Sprintf("     > xid=%s xmin=%s | %s/%s", cell(s.BackendXID), cell(s.BackendXmin), cell(s.Usename), cell(s.Datname)), "")
		if sql == "" {
			sql = "-"
		}
		diagnosticLine(w, pal, "     > "+sql, "2")
	}
	if len(shown) < total {
		diagnosticLine(w, pal, fmt.Sprintf("  ... %d more transactions (--limit 0)", total-len(shown)), "2")
	}
	return nil
}
func (v *txnView) writePrepared(w io.Writer) error {
	pal := paletteFor(w)
	if v.prepared.Status != facts.StatusOK {
		diagnosticStatus(w, facts.TxnPreparedID, v.prepared.Status, v.prepared.Reason)
		return nil
	}
	if len(v.prepared.Rows) == 0 {
		diagnosticLine(w, pal, "  No prepared transactions observed", "")
		return nil
	}
	diagnosticSection(w, pal, "PREPARED TRANSACTIONS")
	diagnosticLine(w, pal, fmt.Sprintf("  prepared : %d", len(v.prepared.Rows)), "")
	diagnosticLine(w, pal, "  Check the 2PC coordinator before deciding to commit or roll back.", "1;33")
	for _, p := range v.prepared.Rows {
		diagnosticLine(w, pal, fmt.Sprintf("  +- 2PC | xid %d | age %s", p.Transaction, duration(p.AgeS)), "1;33")
		diagnosticLine(w, pal, "     > gid="+p.GID+" | "+p.Owner+"/"+p.Database, "")
	}
	return nil
}

// Shared status rendering keeps absent data explicit rather than implying OK.
func writeNotOKAs(w io.Writer, title string, st facts.Status, reason string) {
	fmt.Fprintf(w, "\n%s: %s", title, st)
	if reason != "" {
		fmt.Fprintf(w, "  (%s)", escapeControl(reason))
	}
	fmt.Fprintln(w)
}

func diagnosticStatus(w io.Writer, title string, st facts.Status, reason string) {
	pal := paletteFor(w)
	diagnosticLine(w, pal, "  "+title+": "+string(st), "1;33")
	if reason != "" {
		diagnosticLine(w, pal, "  > "+reason, "")
	}
}
