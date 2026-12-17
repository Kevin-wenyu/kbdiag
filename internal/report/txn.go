package report

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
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
	r.txn = &txnView{activity: a, prepared: p, slots: slots, limit: limit, xid64: r.connTarget.Caps.Is64BitXID()}
}

func olderXID(a, b uint64, xid64 bool) bool {
	if !xid64 && a <= 0xffffffff && b <= 0xffffffff {
		return int32(uint32(a)-uint32(b)) < 0
	}
	return a < b
}

func (v *txnView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	missing := r.missingProbes()
	var body, commands []string
	if _, ok := r.Data[facts.TxnHorizonID]; ok {
		body = txnHorizon(r, missing)
	} else {
		body = v.oldest(missing)
	}
	lines := r.viewHeader("txn", width, missing)
	if len(body) > 0 {
		lines = append(lines, "", "HORIZON")
	}
	if v.prepared.Status == facts.StatusOK && len(v.prepared.Rows) > 0 {
		commands = append(commands, "kbdiag lock")
		for _, p := range v.prepared.Rows {
			if nextIdentifier(p.GID) {
				commands = append(commands, "kbdiag txn --gid "+shellQuote(p.GID))
				break
			}
		}
	}
	open, pid := v.open()
	body = append(body, open...)
	if pid != 0 {
		commands = append(commands, fmt.Sprintf("kbdiag session %d", pid))
	}
	if v.slots != nil && v.slots.Status == facts.StatusOK {
		for _, s := range v.slots.Rows {
			if s.Xmin != nil || s.CatalogXmin != nil {
				commands = append(commands, "kbdiag ha slots")
				break
			}
		}
	}
	switch v.prepared.Status {
	case facts.StatusNotApplicable:
		body = append(body, "  2PC not applicable: "+v.prepared.Reason)
	case facts.StatusOK:
		if len(v.prepared.Rows) == 0 {
			if v.activity.Status == facts.StatusOK && len(open) == 0 {
				body = append(body, "  No open or prepared transactions observed")
			}
		} else {
			body = append(body, "", "PREPARED TRANSACTIONS", "  Check the 2PC coordinator before commit/rollback.")
			for _, p := range v.prepared.Rows {
				body = append(body, fmt.Sprintf("  xid=%d age=%s gid=%s %s/%s", p.Transaction, duration(p.AgeS), p.GID, p.Owner, p.Database))
			}
		}
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			if f.ID == "txn.long" {
				commands = append(commands, n.Command)
			}
		}
	}
	return r.writeTxnLines(w, width, lines, body, commands)
}

func (r *Report) writeTxnLines(w io.Writer, width int, lines, body, commands []string) error {
	for _, s := range body {
		lines = append(lines, viewLine(s, width)...)
	}
	if len(commands) > 0 {
		lines = append(lines, r.nextLines(commands, width, 4)...)
	}
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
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

func (v *txnView) oldest(missing map[string]string) []string {
	var lines []string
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

	if v.activity.Status != facts.StatusOK {
		missing[facts.SessionActivityID] = string(v.activity.Status) + " " + v.activity.Reason + " (older horizon holder may exist)"
	}
	if v.prepared.Status != facts.StatusOK && v.prepared.Status != facts.StatusNotApplicable {
		missing[facts.TxnPreparedID] = string(v.prepared.Status) + " " + v.prepared.Reason + " (older horizon holder may exist)"
	}
	if v.slots == nil {
		missing[facts.SlotListID] = horizonGap
	} else if v.slots.Status != facts.StatusOK && v.slots.Status != facts.StatusNotApplicable {
		missing[facts.SlotListID] = string(v.slots.Status) + " " + v.slots.Reason + " (older horizon holder may exist)"
	}
	if len(hs) == 0 {
		lines = append(lines, "  oldest observed xid/xmin : none")
	} else {
		oldest := hs[0].xid
		for _, h := range hs[1:] {
			if olderXID(h.xid, oldest, v.xid64) {
				oldest = h.xid
			}
		}
		lines = append(lines, fmt.Sprintf("  oldest observed xid/xmin : %d", oldest))
		for _, h := range hs {
			if h.xid == oldest {
				lines = append(lines, "  horizon holder          : "+h.label)
			}
		}
	}
	return lines
}

func (v *txnView) open() ([]string, int32) {
	if v.activity.Status != facts.StatusOK {
		return nil, 0
	}
	var lines []string
	var pid int32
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
		return nil, 0
	}
	lines = append(lines, "", "OPEN TRANSACTIONS")
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("  hidden/untracked without visible xid: %d", hidden))
	}
	if len(shown) > 0 {
		pid = shown[0].PID
	}
	total := len(shown)
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	for _, s := range shown {
		state, xact, sql, app := fullCell(s.State), "-", deref(s.Query), fullCell(s.ApplicationName)
		switch {
		case s.Masked():
			state, xact, sql, app = "?", "?", "?", "?"
		case s.Untracked():
			xact, sql = "?", "?"
		default:
			if s.XactAgeS != nil {
				xact = duration(*s.XactAgeS)
			}
		}
		lines = append(lines, fmt.Sprintf("  PID %d  %s  xact=%s", s.PID, state, xact))
		lines = append(lines, fmt.Sprintf("    xid=%s xmin=%s  %s app=%s", cell(s.BackendXID), cell(s.BackendXmin), sessionIdentity(s), app))
		if sql == "" {
			sql = "-"
		}
		lines = append(lines, "    sql : "+sql)
	}
	if len(shown) < total {
		lines = append(lines, fmt.Sprintf("  ... %d more transactions (--limit 0)", total-len(shown)))
	}
	return lines, pid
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
