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
	r.layout = func(_ *Report, w io.Writer) error {
		pal := paletteFor(w)
		diagnosticSection(w, pal, "TARGET")
		if target.TargetKind == "xid" {
			diagnosticLine(w, pal, "  target : xid "+deref(target.TargetXID), "")
		} else {
			diagnosticLine(w, pal, "  target : gid "+deref(target.TargetGID), "")
		}
		diagnosticLine(w, pal, "  match  : "+target.MatchKind, "")
		if len(target.OwnerPIDs) > 0 {
			diagnosticLine(w, pal, fmt.Sprintf("  owner pids : %v", target.OwnerPIDs), "")
		}
		if len(target.HorizonRefs) > 0 {
			for _, h := range target.HorizonRefs {
				diagnosticLine(w, pal, "  horizon : "+h, "")
			}
		}
		if target.PreparedGID != nil {
			diagnosticLine(w, pal, "  prepared gid : "+deref(target.PreparedGID), "")
		}
		if target.PreparedOwner != nil {
			diagnosticLine(w, pal, "  prepared owner : "+deref(target.PreparedOwner), "")
		}
		if len(target.BlockingPIDs) > 0 {
			diagnosticLine(w, pal, fmt.Sprintf("  blocking pids : %v", target.BlockingPIDs), "")
		}
		if len(target.BlockedByPIDs) > 0 {
			diagnosticLine(w, pal, fmt.Sprintf("  blocked by pids : %v", target.BlockedByPIDs), "")
		}
		return nil
	}
}
