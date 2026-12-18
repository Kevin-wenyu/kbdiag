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
	r.constitution = func(r *Report, w io.Writer) error {
		width := max(20, termWidth(w))
		if err := writeConstitutionHeader(w, r, "sql show", width, r.missingProbes()); err != nil {
			return err
		}
		if err := viewSection(w, "PROFILE"); err != nil {
			return err
		}
		if err := sessionLine(w, fmt.Sprintf("  queryid=%d; cumulative since statistics reset (reset time unknown)", o.QueryID)); err != nil {
			return err
		}
		if err := sqlContext(w, o.SQLDB, o.SQLUser, s.Track); err != nil {
			return err
		}
		if s.Status != facts.StatusOK {
			label := "unavailable"
			if len(s.Rows) > 0 {
				label = "partial profile"
			}
			if err := sessionLine(w, "  "+label+": "+s.Reason); err != nil {
				return err
			}
		} else if len(s.Rows) == 0 {
			msg := "no matching profile; absence does not prove this SQL never ran"
			if s.MaskedProfiles > 0 {
				msg = fmt.Sprintf("no matching profile visible (%d profiles have hidden queryid/query due to insufficient privilege)", s.MaskedProfiles)
			}
			if err := sessionLine(w, "  "+msg); err != nil {
				return err
			}
		}
		for i, p := range s.Rows {
			if i > 0 {
				if _, err := fmt.Fprintln(w); err != nil {
					return err
				}
			}
			hit, blocks := blockMetrics(p.Statement)
			if err := writeKVRows(w, []viewKVItem{
				{"identity", fmt.Sprintf("dbid=%d userid=%d queryid=%d", p.DBID, p.UserID, o.QueryID)},
				{"scope", "database=" + sqlTextCell(p.Datname) + " user=" + sqlTextCell(p.Username)},
				{"execution", fmt.Sprintf("calls=%d total=%s mean=%s max=%s rows=%d", p.Calls, execTime(p.TotalExecS), execTime(p.MeanExecS), execTime(p.MaxExecS), p.Rows)},
				{"blocks", fmt.Sprintf("shared hit=%d read=%d temp written=%d", p.SharedBlksHit, p.SharedBlksRead, p.TempBlksWritten)},
				{"efficiency", fmt.Sprintf("hit_ratio=%s rows/call=%s blks/call=%s", hit, perCall(float64(p.Rows), p.Calls), blocks)},
				{"sql", statementSQL(p.Statement)},
			}, true); err != nil {
				return err
			}
		}
		if err := writeSQLActive(w, s); err != nil {
			return err
		}
		var next []string
		if s.ActiveStatus == facts.StatusOK {
			for _, a := range s.Active {
				if a.PID > 0 {
					next = append(next, fmt.Sprintf("kbdiag session %d", a.PID))
					break
				}
			}
		}
		if len(next) == 0 || len(s.Rows) == 0 {
			next = append(next, sqlScope("kbdiag sql top", o.SQLDB, o.SQLUser))
		}
		return writeConstitutionNext(w, r, next, width, 2)
	}
}

func writeSQLActive(w io.Writer, s facts.SQLShow) error {
	if err := viewSection(w, "ACTIVE"); err != nil {
		return err
	}
	if s.ActiveStatus != facts.StatusOK {
		return sessionLine(w, "  unavailable: "+strings.TrimPrefix(s.ActiveReason, "unavailable: "))
	}
	if len(s.Active) == 0 {
		if s.MaskedActive > 0 {
			return sessionLine(w, fmt.Sprintf("  no matching active sessions visible (%d sessions have hidden query/queryid due to insufficient privilege)", s.MaskedActive))
		}
		return sessionLine(w, "  no matching active sessions visible in this snapshot")
	}
	var rows [][]string
	for _, a := range s.Active {
		age := "-"
		if a.QueryAgeS != nil {
			if *a.QueryAgeS < 0 {
				age = "clock skew"
			} else {
				age = duration(*a.QueryAgeS)
			}
		}
		wait := strings.Trim(deref(a.WaitEventType)+"/"+deref(a.WaitEvent), "/")
		if wait == "" {
			wait = "no_wait"
		}
		rows = append(rows, []string{fmt.Sprint(a.PID), fmt.Sprint(a.DBID), fmt.Sprint(a.UserID), fmt.Sprint(a.QueryID), age, escapeControl(wait)})
	}
	return writeTableWithSublines(w, "  ", palette{}, []string{"PID", "DBID", "USERID", "QUERYID", "AGE", "WAIT"}, rows, nil, AlignLeft, AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignLeft)
}

func orAnyDash(s string) string {
	if s == "" {
		return "any"
	}
	return s
}
