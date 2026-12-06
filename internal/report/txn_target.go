package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetTxnTarget sets only the drill layout; it deliberately does not replace
// the existing txn summary layout state.
func (r *Report) SetTxnTarget(args ...any) {
	var target facts.TxnTargetRow
	for _, a := range args {
		if v, ok := a.(facts.TxnTargetRow); ok {
			target = v
		}
	}
	r.layout = func(r *Report, w io.Writer) error {
		pal := paletteFor(w)
		width := termWidth(w)
		diagnosticSection(w, pal, "TARGET")
		var items []kvItem
		if target.TargetKind == "xid" {
			items = append(items, kvItem{Key: "target", Value: "xid " + deref(target.TargetXID)})
		} else {
			items = append(items, kvItem{Key: "target", Value: "gid " + deref(target.TargetGID)})
		}
		items = append(items, kvItem{Key: "match", Value: target.MatchKind})
		if len(target.OwnerPIDs) > 0 {
			items = append(items, kvItem{Key: "owner_pids", Value: fmt.Sprintf("%v", target.OwnerPIDs)})
		}
		for _, h := range target.HorizonRefs {
			items = append(items, kvItem{Key: "horizon", Value: h})
		}
		if target.PreparedGID != nil {
			items = append(items, kvItem{Key: "prepared_gid", Value: deref(target.PreparedGID)})
		}
		if target.PreparedOwner != nil {
			items = append(items, kvItem{Key: "prepared_owner", Value: deref(target.PreparedOwner)})
		}
		if len(target.BlockingPIDs) > 0 {
			items = append(items, kvItem{Key: "blocking_pids", Value: fmt.Sprintf("%v", target.BlockingPIDs)})
		}
		if len(target.BlockedByPIDs) > 0 {
			items = append(items, kvItem{Key: "blocked_by_pids", Value: fmt.Sprintf("%v", target.BlockedByPIDs)})
		}
		if err := writeKVBlock(w, "  ", items, width); err != nil {
			return err
		}
		if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
			return err
		}
		var next []nextEntry
		for _, f := range r.Findings {
			for _, n := range f.Next {
				next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
			}
		}
		return writeNextSection(w, pal, r, next, width)
	}
}
