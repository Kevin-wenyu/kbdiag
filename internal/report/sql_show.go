package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// RenderSQLShow renders the report through its SQL profile layout.
func RenderSQLShow(w io.Writer, r *Report) error { return r.WriteText(w) }

func (r *Report) SetSQLShow(s facts.SQLShow, o facts.SQLShowOptions) {
	r.layout = func(r *Report, w io.Writer) error {
		pal := paletteFor(w)
		width := termWidth(w)
		h := newDiagnosticWriter(w)
		h.section("PROFILE", fmt.Sprintf("queryid=%d; cumulative since statistics reset (reset time unknown)", o.QueryID))
		if o.SQLDB != "" || o.SQLUser != "" {
			h.line("  ", fmt.Sprintf("scope filter: sql_db=%s sql_user=%s", orAnyDash(o.SQLDB), orAnyDash(o.SQLUser)))
		}
		if s.Status != facts.StatusOK {
			h.line("  ", string(s.Status)+": "+s.Reason)
		} else if len(s.Rows) == 0 {
			if s.MaskedProfiles > 0 {
				h.line("  ", fmt.Sprintf("no matching profile visible (%d profiles have hidden queryid/query due to insufficient privilege)", s.MaskedProfiles))
			} else {
				h.line("  ", "no matching profile; absence does not prove this SQL never ran")
			}
		}
		for _, p := range s.Rows {
			_ = writeKVBlock(w, "  ", []kvItem{
				{Key: "identity", Value: fmt.Sprintf("dbid=%d userid=%d queryid=%d", p.DBID, p.UserID, o.QueryID)},
				{Key: "scope", Value: "database=" + orSQLName(p.Datname) + " user=" + orSQLName(p.Username)},
				{Key: "execution", Value: fmt.Sprintf("calls=%d total=%s mean=%s max=%s rows=%d", p.Calls, execTime(p.TotalExecS), execTime(p.MeanExecS), execTime(p.MaxExecS), p.Rows)},
				{Key: "blocks", Value: fmt.Sprintf("shared hit=%d read=%d temp written=%d", p.SharedBlksHit, p.SharedBlksRead, p.TempBlksWritten)},
				{Key: "sql", Value: orSQLName(p.Query)},
			}, width)
		}
		if s.Track == "none" {
			h.line("  ", "track=none: retained profiles may predate disabled collection")
		}
		if s.Track == "all" {
			h.line("  ", "track=all: nested statements can also count within callers")
		}
		h.section("ACTIVE", "current active sessions; separate from cumulative counters")
		if s.ActiveStatus != facts.StatusOK {
			h.line("  ", "unavailable: "+strings.TrimPrefix(s.ActiveReason, "unavailable: "))
		} else if len(s.Active) == 0 {
			if s.MaskedActive > 0 {
				h.line("  ", fmt.Sprintf("no matching active sessions visible (%d sessions have hidden query/queryid due to insufficient privilege)", s.MaskedActive))
			} else {
				h.line("  ", "no matching active sessions visible in this snapshot")
			}
		} else {
			cols := []TableCol{
				{Title: "pid", Align: AlignLeft},
				{Title: "dbid", Align: AlignLeft},
				{Title: "userid", Align: AlignLeft},
				{Title: "queryid", Align: AlignLeft},
				{Title: "age", Align: AlignRight},
				{Title: "wait", Align: AlignLeft},
			}
			var rows [][]string
			for _, a := range s.Active {
				ageStr := "-"
				if a.QueryAgeS != nil {
					ageStr = duration(*a.QueryAgeS)
				}
				rows = append(rows, []string{
					fmt.Sprint(a.PID),
					fmt.Sprint(a.DBID),
					fmt.Sprint(a.UserID),
					fmt.Sprint(a.QueryID),
					ageStr,
					cell(a.WaitEventType) + "/" + cell(a.WaitEvent),
				})
			}
			if h.err == nil {
				h.err = writeAlignedTable(w, "  ", cols, rows, width)
			}
		}
		if h.err == nil {
			h.err = writeCompactFindings(w, pal, r.Findings, width)
		}
		var next []nextEntry
		if s.ActiveStatus == facts.StatusOK {
			for _, active := range s.Active {
				if active.PID > 0 {
					next = append(next, nextEntry{Command: fmt.Sprintf("kbdiag session %d", active.PID), Note: "inspect active session"})
					break
				}
			}
		}
		for _, f := range r.Findings {
			for _, n := range f.Next {
				next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
			}
		}
		if h.err == nil {
			h.err = writeNextSection(w, pal, r, next, width)
		}
		return h.err
	}
}

func orSQLName(s *string) string {
	if s == nil {
		return "unavailable"
	}
	return *s
}

func orAnyDash(s string) string {
	if s == "" {
		return "any"
	}
	return s
}
