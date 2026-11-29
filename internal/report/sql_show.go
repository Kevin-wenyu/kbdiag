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
	r.layout = func(_ *Report, w io.Writer) error {
		h := newDiagnosticWriter(w)
		h.section("PROFILE", fmt.Sprintf("queryid=%d; cumulative since statistics reset (reset time unknown)", o.QueryID))
		if s.Status != facts.StatusOK {
			h.line("+- ", string(s.Status)+": "+s.Reason)
		} else if len(s.Rows) == 0 {
			h.line("+- ", "no matching profile; absence does not prove this SQL never ran")
		}
		for _, p := range s.Rows {
			h.line("+- ", fmt.Sprintf("dbid=%d userid=%d queryid=%d", p.DBID, p.UserID, o.QueryID))
			h.line("|  ", "database="+orSQLName(p.Datname)+" user="+orSQLName(p.Username))
			h.line("|  ", fmt.Sprintf("calls=%d total=%s mean=%s max=%s rows=%d", p.Calls, execTime(p.TotalExecS), execTime(p.MeanExecS), execTime(p.MaxExecS), p.Rows))
			h.line("|  ", fmt.Sprintf("shared hit=%d read=%d temp written=%d blocks", p.SharedBlksHit, p.SharedBlksRead, p.TempBlksWritten))
			h.line("|  SQL: ", orSQLName(p.Query))
		}
		if s.Track == "none" {
			h.line("+- ", "track=none: retained profiles may predate disabled collection")
		}
		if s.Track == "all" {
			h.line("+- ", "track=all: nested statements can also count within callers")
		}
		h.section("ACTIVE", "current active sessions; separate from cumulative counters")
		if s.ActiveStatus != facts.StatusOK {
			h.line("+- ", "unavailable: "+strings.TrimPrefix(s.ActiveReason, "unavailable: "))
		} else {
			for _, a := range s.Active {
				h.line("+- ", fmt.Sprintf("dbid=%d userid=%d queryid=%d pid=%d age=%s wait=%s/%s", a.DBID, a.UserID, a.QueryID, a.PID, cell(a.QueryAgeS), cell(a.WaitEventType), cell(a.WaitEvent)))
			}
			if len(s.Active) == 0 {
				h.line("+- ", "no matching active sessions visible in this snapshot")
			}
		}
		h.section("NEXT", "kbdiag sessions")
		if s.ActiveStatus == facts.StatusOK {
			for _, active := range s.Active {
				if active.PID > 0 {
					h.line("+- ", fmt.Sprintf("kbdiag session %d", active.PID))
					break
				}
			}
		}
		h.line("+- ", "Review workload and obtain a plan in an approved environment; no online EXPLAIN is run")
		return h.err
	}
}

func orSQLName(s *string) string {
	if s == nil {
		return "unavailable"
	}
	return *s
}
