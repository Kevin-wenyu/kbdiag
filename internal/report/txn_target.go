package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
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
		missing := r.missingProbes()
		width := termWidth(w)
		body := []string{"", "TARGET"}

		if target.TargetKind == "xid" {
			body = append(body, "  target=xid "+deref(target.TargetXID))
		} else {
			body = append(body, "  target=gid "+deref(target.TargetGID))
		}
		body = append(body, "  match="+target.MatchKind)
		if len(target.OwnerPIDs) > 0 {
			body = append(body, fmt.Sprintf("  owner_pids=%v", target.OwnerPIDs))
		}
		for _, h := range target.HorizonRefs {
			body = append(body, "  horizon="+h)
		}
		if target.PreparedGID != nil {
			body = append(body, "  prepared_gid="+deref(target.PreparedGID))
			body = append(body, "  Check the 2PC coordinator before commit/rollback.")
		}
		if target.PreparedOwner != nil {
			body = append(body, "  prepared_owner="+deref(target.PreparedOwner))
		}
		if len(target.BlockingPIDs) > 0 {
			body = append(body, fmt.Sprintf("  blocking_pids=%v", target.BlockingPIDs))
		}
		if len(target.BlockedByPIDs) > 0 {
			body = append(body, fmt.Sprintf("  blocked_by_pids=%v", target.BlockedByPIDs))
		}
		var commands []string
		if target.PreparedGID != nil || len(target.BlockingPIDs)+len(target.BlockedByPIDs) > 0 {
			commands = append(commands, "kbdiag lock")
		}
		for _, pid := range target.OwnerPIDs {
			commands = append(commands, fmt.Sprintf("kbdiag session %d", pid))
		}
		for _, f := range r.Findings {
			if f.Level == rule.LevelOK {
				body = append(body, "  "+f.ID+": "+f.Symptom)
			}
			if f.ID == "slot.inactive" {
				commands = append(commands, "kbdiag ha slots")
			}
		}
		return r.writeTxnLines(w, width, r.viewHeader("txn", width, missing), body, commands)
	}
}
