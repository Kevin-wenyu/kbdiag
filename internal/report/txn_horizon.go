package report

import (
	"fmt"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const horizonGap = "horizon not collected (older horizon holder may exist)"

func txnHorizon(r *Report, missing map[string]string) []string {
	rows := r.Data[facts.TxnHorizonID].Rows
	if len(rows) != 1 || len(rows[0]) != len(facts.HorizonColumns) {
		missing[facts.TxnHorizonID] = "invalid horizon summary"
		return nil
	}
	h := rows[0]
	sources, ok := h[6].([]string)
	if !ok {
		missing[facts.TxnHorizonID] = "invalid missing sources"
	} else if coverage, valid := h[5].(string); !valid || (coverage != "complete" && coverage != "partial") {
		missing[facts.TxnHorizonID] = "invalid horizon coverage"
	} else if coverage == "partial" && len(sources) == 0 {
		missing[facts.TxnHorizonID] = "partial coverage (older horizon holder may exist)"
	}
	for _, id := range sources {
		switch id {
		case "session.activity.details":
			id = facts.SessionActivityID
		case "txn.feedback.backend_xmin", "primary.replication_feedback":
			id = facts.TxnFeedbackID
		case "primary.replication_slots":
			id = facts.SlotListID
		}
		switch reason := missing[id]; reason {
		case "", "slot horizon not collected", "replication feedback not collected":
			missing[id] = horizonGap
		default:
			if !strings.Contains(reason, "older horizon holder") {
				missing[id] = reason + " (older horizon holder may exist)"
			}
		}
	}
	lines := []string{fmt.Sprintf("  %s %s  oldest=%s user_table=%s catalog=%s", cell(h[0]), cell(h[1]), cell(h[2]), cell(h[3]), cell(h[4]))}
	holders, ok := r.Data[facts.TxnHorizonHoldersID]
	if !ok {
		missing[facts.TxnHorizonHoldersID] = "missing holders"
	}
	for _, v := range holders.Rows {
		if len(v) != len(facts.HorizonHolderColumns) {
			missing[facts.TxnHorizonHoldersID] = "invalid holder"
			continue
		}
		source, ok := v[2].(string)
		id, valid := v[3].(string)
		if !ok || !valid {
			missing[facts.TxnHorizonHoldersID] = "invalid holder"
			continue
		}
		label := source + " " + id
		switch source {
		case "session.activity.backend_xid", "session.activity.backend_xmin", "txn.feedback.backend_xmin":
			label = "PID " + strings.TrimPrefix(id, "pid:")
		case "txn.prepared.transaction":
			label = "2PC " + id
		case "slot.list.xmin", "slot.list.catalog_xmin":
			label = "slot " + id + " " + strings.TrimPrefix(source, "slot.list.")
		}
		lines = append(lines, fmt.Sprintf("  xid=%s %s %s", cell(v[0]), cell(v[1]), label))
	}
	if len(holders.Rows) > 0 {
		lines = append(lines, "  Candidates do not prove tuple retention.")
	}
	return lines
}
