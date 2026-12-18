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

func txnTargetWaitAge(l facts.Lock, waitEstimated bool) string {
	if l.WaitS == nil {
		if l.Masked {
			return "? (masked)"
		}
		return "?"
	}
	if *l.WaitS < 0 {
		return "clock skew"
	}
	s := shortAge(*l.WaitS)
	if waitEstimated || !l.WaitExact {
		return "<=" + s + " (est.)"
	}
	return s
}

// SetTxnTarget sets only the drill layout; it deliberately does not replace
// the existing txn summary layout state.
func (r *Report) SetTxnTarget(args ...any) {
	var target facts.TxnTargetRow
	var typedLocks facts.LockList
	hasTypedLocks := false
	for _, a := range args {
		switch v := a.(type) {
		case facts.TxnTargetRow:
			target = v
		case facts.LockList:
			typedLocks = v
			hasTypedLocks = true
		}
	}
	r.layout = func(r *Report, w io.Writer) error {
		missing := r.missingProbes()
		width := termWidth(w)
		type bodyEntry struct {
			text   string
			fields []string // when non-nil, wrapped at field boundaries while preserving internal consecutive spaces
			raw    bool     // when true, wrapped via writeDefinition preserving consecutive spaces
		}
		addLine := func(s string) bodyEntry { return bodyEntry{text: s} }
		addRaw := func(s string) bodyEntry { return bodyEntry{text: s, raw: true} }
		addFields := func(fs ...string) bodyEntry { return bodyEntry{fields: fs} }

		body := []bodyEntry{addLine(""), addLine("TARGET")}

		if target.TargetKind == "xid" {
			body = append(body, addRaw("  target=xid "+escapeControl(deref(target.TargetXID))))
		} else {
			body = append(body, addRaw("  target=gid "+escapeControl(deref(target.TargetGID))))
		}
		body = append(body, addLine("  match="+escapeControl(target.MatchKind)))
		if len(target.OwnerPIDs) > 0 {
			body = append(body, addLine("  owner_pids="+joinPIDs(target.OwnerPIDs)))
		}
		for _, h := range target.HorizonRefs {
			body = append(body, addRaw("  horizon="+escapeControl(h)))
		}
		if target.PreparedGID != nil {
			body = append(body, addRaw("  prepared_gid="+escapeControl(deref(target.PreparedGID))))
		}
		if target.PreparedOwner != nil {
			body = append(body, addRaw("  prepared_owner="+escapeControl(deref(target.PreparedOwner))))
		}
		if target.PreparedDatabase != nil {
			body = append(body, addRaw("  prepared_database="+escapeControl(deref(target.PreparedDatabase))))
		}
		if target.PreparedAgeS != nil {
			age := duration(*target.PreparedAgeS)
			if *target.PreparedAgeS < 0 {
				age = "clock skew"
			}
			body = append(body, addLine("  prepared_age="+age))
		}
		if target.PreparedGID != nil {
			body = append(body, addLine("  Check the 2PC coordinator before commit/rollback."))
		}
		if len(target.BlockingPIDs) > 0 {
			body = append(body, addLine("  blocking_pids="+joinPIDs(target.BlockingPIDs)))
		}
		if len(target.BlockedByPIDs) > 0 {
			body = append(body, addLine("  blocked_by_pids="+joinPIDs(target.BlockedByPIDs)))
		}
		if p := r.Data[facts.SessionActivityID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, addLine(""), addLine(fmt.Sprintf("SESSIONS (%d)", len(p.Rows))))
			for _, row := range p.rows() {
				xact := "-"
				if s, ok := number(row["xact_age_s"]); ok {
					if s < 0 {
						xact = "clock skew"
					} else {
						xact = duration(s)
					}
				}
				body = append(body, addFields(
					"PID "+cell(row["pid"]),
					identifierCell(row["usename"])+"/"+identifierCell(row["datname"]),
					"state="+cell(row["state"]),
					"xact="+xact,
					"xid="+cell(row["backend_xid"]),
					"xmin="+cell(row["backend_xmin"]),
				))
				if q := derefStr(row["query"]); q != "" && q != "<insufficient privilege>" && q != "<command string not enabled>" {
					body = append(body, addRaw("    sql: "+escapeControl(q)))
				}
			}
		}
		if p := r.Data[facts.TxnPreparedID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, addLine(""), addLine(fmt.Sprintf("PREPARED (%d)", len(p.Rows))))
			for _, row := range p.rows() {
				age := "-"
				if s, ok := number(row["age_s"]); ok {
					if s < 0 {
						age = "clock skew"
					} else {
						age = duration(s)
					}
				}
				body = append(body, addFields(
					"gid="+identifierCell(row["gid"]),
					"xid="+cell(row["transaction"]),
					"owner="+identifierCell(row["owner"]),
					"db="+identifierCell(row["database"]),
					"age="+age,
				))
			}
		}
		if hasTypedLocks {
			if typedLocks.Status == facts.StatusOK && len(typedLocks.Rows) > 0 {
				body = append(body, addLine(""), addLine(fmt.Sprintf("LOCKS (%d)", len(typedLocks.Rows))))
				for _, l := range typedLocks.Rows {
					who := "2PC"
					if l.PID != nil {
						who = fmt.Sprintf("PID %d", *l.PID)
					}
					status := "waiting"
					if l.Granted {
						status = "granted"
					}
					obj := escapeControl(l.Locktype)
					if l.Relation != nil && *l.Relation != "" {
						obj = escapeControl(*l.Relation)
					}
					fs := []string{who, status, escapeControl(l.Mode), obj}
					if !l.Granted {
						fs = append(fs, "waited="+txnTargetWaitAge(l, typedLocks.WaitEstimated))
					}
					if len(l.BlockedBy) > 0 {
						fs = append(fs, "blocked_by="+joinPIDs(l.BlockedBy))
					}
					body = append(body, addFields(fs...))
				}
			}
		} else if p := r.Data[facts.LockListID]; p.Status == facts.StatusOK && len(p.Rows) > 0 {
			body = append(body, addLine(""), addLine(fmt.Sprintf("LOCKS (%d)", len(p.Rows))))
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
				fs := []string{who, status, cell(row["mode"]), obj}
				if status == "waiting" {
					if wSec, ok := number(row["wait_s"]); ok {
						if wSec < 0 {
							fs = append(fs, "waited=clock skew")
						} else {
							fs = append(fs, "waited=<="+shortAge(wSec)+" (est.)")
						}
					} else {
						fs = append(fs, "waited=?")
					}
				}
				if bb, ok := row["blocked_by"].([]int32); ok && len(bb) > 0 {
					fs = append(fs, "blocked_by="+joinPIDs(bb))
				}
				body = append(body, addFields(fs...))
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
				body = append(body, addLine("  "+f.ID+": "+f.Symptom))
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
		for _, e := range body {
			switch {
			case len(e.fields) > 0:
				if err := writeFieldsPreserveSpaces(w, "  ", "    ", e.fields, width); err != nil {
					return err
				}
			case e.raw:
				indent := "  "
				text := strings.TrimPrefix(e.text, "  ")
				if strings.HasPrefix(e.text, "    ") {
					indent = "    "
					text = strings.TrimPrefix(e.text, "    ")
				}
				if err := writeDefinition(w, indent, text, width); err != nil {
					return err
				}
			default:
				for _, line := range viewLine(e.text, width) {
					if _, err := fmt.Fprintln(w, line); err != nil {
						return err
					}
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

func writeFieldsPreserveSpaces(w io.Writer, firstIndent, contIndent string, fields []string, width int) error {
	if len(fields) == 0 {
		return nil
	}
	width = max(20, width)
	var cur string
	curIndent := firstIndent
	flush := func() error {
		if cur == "" {
			return nil
		}
		if displayWidth(cur) > width {
			text := strings.TrimPrefix(cur, curIndent)
			if err := writeDefinition(w, curIndent, text, width); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintln(w, cur); err != nil {
			return err
		}
		cur = ""
		curIndent = contIndent
		return nil
	}
	for _, raw := range fields {
		f := escapeControl(raw)
		if cur == "" {
			cur = curIndent + f
			continue
		}
		cand := cur + "  " + f
		if displayWidth(cand) <= width {
			cur = cand
			continue
		}
		if err := flush(); err != nil {
			return err
		}
		cur = curIndent + f
	}
	return flush()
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
