package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func joinPIDs(pids []int32) string {
	parts := make([]string, len(pids))
	for i, p := range pids {
		parts[i] = fmt.Sprint(p)
	}
	return strings.Join(parts, ", ")
}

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
			body = append(body, "  target=xid "+escapeControl(deref(target.TargetXID)))
		} else {
			body = append(body, "  target=gid "+escapeControl(deref(target.TargetGID)))
		}
		body = append(body, "  match="+escapeControl(target.MatchKind))
		if len(target.OwnerPIDs) > 0 {
			body = append(body, "  owner_pids="+joinPIDs(target.OwnerPIDs))
		}
		for _, h := range target.HorizonRefs {
			body = append(body, "  horizon="+escapeControl(h))
		}
		if target.PreparedGID != nil {
			body = append(body, "  prepared_gid="+escapeControl(deref(target.PreparedGID)))
		}
		if target.PreparedOwner != nil {
			body = append(body, "  prepared_owner="+escapeControl(deref(target.PreparedOwner)))
		}
		if target.PreparedDatabase != nil {
			body = append(body, "  prepared_database="+escapeControl(deref(target.PreparedDatabase)))
		}
		if target.PreparedAgeS != nil {
			age := duration(*target.PreparedAgeS)
			if *target.PreparedAgeS < 0 {
				age = "clock skew"
			}
			body = append(body, "  prepared_age="+age)
		}
		if target.PreparedGID != nil {
			body = append(body, "  Check the 2PC coordinator before commit/rollback.")
		}
		if len(target.BlockingPIDs) > 0 {
			body = append(body, "  blocking_pids="+joinPIDs(target.BlockingPIDs))
		}
		if len(target.BlockedByPIDs) > 0 {
			body = append(body, "  blocked_by_pids="+joinPIDs(target.BlockedByPIDs))
		}
		if p := r.Data[facts.SessionActivityID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, "", fmt.Sprintf("SESSIONS (%d)", len(p.Rows)))
			for _, row := range p.rows() {
				xact := "-"
				if s, ok := number(row["xact_age_s"]); ok {
					if s < 0 {
						xact = "clock skew"
					} else {
						xact = duration(s)
					}
				}
				line := fmt.Sprintf("  PID %s  %s/%s  state=%s  xact=%s  xid=%s  xmin=%s",
					cell(row["pid"]), identifierCell(row["usename"]), identifierCell(row["datname"]),
					cell(row["state"]), xact, cell(row["backend_xid"]), cell(row["backend_xmin"]))
				body = append(body, line)
				if q := derefStr(row["query"]); q != "" && q != "<insufficient privilege>" && q != "<command string not enabled>" {
					body = append(body, "    sql: "+escapeControl(q))
				}
			}
		}
		if p := r.Data[facts.TxnPreparedID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, "", fmt.Sprintf("PREPARED (%d)", len(p.Rows)))
			for _, row := range p.rows() {
				age := "-"
				if s, ok := number(row["age_s"]); ok {
					if s < 0 {
						age = "clock skew"
					} else {
						age = duration(s)
					}
				}
				body = append(body, fmt.Sprintf("  gid=%s  xid=%s  owner=%s  db=%s  age=%s",
					identifierCell(row["gid"]), cell(row["transaction"]), identifierCell(row["owner"]), identifierCell(row["database"]), age))
			}
		}
		if p := r.Data[facts.LockListID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, "", fmt.Sprintf("LOCKS (%d)", len(p.Rows)))
			for _, row := range p.rows() {
				who := "2PC"
				if !isNil(row["pid"]) {
					who = "PID " + cell(row["pid"])
				}
				status := "waiting"
				if b, ok := row["granted"].(bool); ok && b {
					status = "granted"
				}
				obj := cell(row["locktype"])
				if rel := identifierCell(row["relation"]); rel != "-" && rel != "" {
					obj = rel
				}
				line := fmt.Sprintf("  %s  %s  %s  %s", who, status, cell(row["mode"]), obj)
				if wSec, ok := number(row["wait_s"]); ok && status == "waiting" {
					if wSec < 0 {
						line += "  waited=clock skew"
					} else {
						line += "  waited=" + duration(wSec)
					}
				}
				if bb, ok := row["blocked_by"].([]int32); ok && len(bb) > 0 {
					line += "  blocked_by=" + joinPIDs(bb)
				}
				body = append(body, line)
			}
		}
		var commands []string
		if target.PreparedGID != nil || len(target.BlockingPIDs)+len(target.BlockedByPIDs) > 0 {
			if len(target.OwnerPIDs) == 1 {
				commands = append(commands, fmt.Sprintf("kbdiag lock %d --tree", target.OwnerPIDs[0]))
			} else {
				commands = append(commands, "kbdiag lock --tree")
			}
		}
		for _, pid := range target.OwnerPIDs {
			commands = append(commands, fmt.Sprintf("kbdiag session %d", pid))
		}
		slotAdded := false
		if sp := r.Data[facts.SlotListID]; sp.Status == facts.StatusOK && len(sp.Rows) > 0 {
			for _, row := range sp.rows() {
				if name := derefStr(row["slot_name"]); name != "" && escapeControl(name) == name {
					commands = append(commands, "kbdiag ha slots "+shellQuote(name))
					slotAdded = true
					break
				}
			}
		}
		for _, f := range r.Findings {
			if f.Level == rule.LevelOK {
				body = append(body, "  "+f.ID+": "+f.Symptom)
			}
			if f.ID == "slot.inactive" && !slotAdded {
				commands = append(commands, "kbdiag ha slots")
				slotAdded = true
			}
		}
		for _, line := range r.viewHeader("txn", width, missing) {
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
		for _, s := range body {
			if strings.HasPrefix(s, "    sql: ") {
				if err := writeDefinition(w, "    ", strings.TrimPrefix(s, "    "), width); err != nil {
					return err
				}
				continue
			}
			if strings.HasPrefix(s, "  target=gid ") || strings.HasPrefix(s, "  prepared_gid=") || strings.HasPrefix(s, "  prepared_owner=") || strings.HasPrefix(s, "  prepared_database=") {
				if err := writeDefinition(w, "  ", strings.TrimPrefix(s, "  "), width); err != nil {
					return err
				}
				continue
			}
			for _, line := range viewLine(s, width) {
				if _, err := fmt.Fprintln(w, line); err != nil {
					return err
				}
			}
		}
		if len(commands) > 0 {
			for _, line := range r.nextLines(commands, width, 4) {
				if _, err := fmt.Fprintln(w, line); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

func derefStr(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case *string:
		if s != nil {
			return *s
		}
	}
	return ""
}
