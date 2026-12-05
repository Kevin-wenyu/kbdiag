package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// topView is the top text layout (plan 2026-09-27 appendix B.10): the
// statements in --by order, each with its share of all execution time.
// The numbers are cumulative, and the header says so.
type topView struct {
	t       facts.SQLTop
	by      string
	limit   int
	sqlDB   string
	sqlUser string
}

func (r *Report) SetTop(t facts.SQLTop, by string, limit int) {
	r.SetTopScope(t, by, limit, "", "")
}

func (r *Report) SetTopScope(t facts.SQLTop, by string, limit int, sqlDB, sqlUser string) {
	v := &topView{t: t, by: by, limit: limit, sqlDB: sqlDB, sqlUser: sqlUser}
	r.layout = func(r *Report, w io.Writer) error { return v.write(w) }
}

func (v *topView) write(w io.Writer) error {
	h := newDiagnosticWriter(w)
	h.section("STATEMENTS", fmt.Sprintf("%d profiles, by %s; cumulative since last reset (time unknown); read/temp in blocks", len(v.t.Rows), v.by))
	if v.sqlDB != "" || v.sqlUser != "" {
		h.line("+- ", fmt.Sprintf("scope filter: sql_db=%s sql_user=%s (share within filtered rows; header shows connection db)", orAnyDash(v.sqlDB), orAnyDash(v.sqlUser)))
	}
	if v.t.Status != facts.StatusOK {
		h.line("+- ", string(v.t.Status)+": "+v.t.Reason)
		return h.err
	}
	if v.sqlDB == "" && v.sqlUser == "" {
		h.line("+- ", "scope: instance-wide across all databases (no --sql-db/--sql-user filter; header shows connection db)")
	}
	switch v.t.Track {
	case "all":
		h.line("+- ", "track=all: nested statements also count inside callers; shares may exceed 100%")
	case "none":
		h.line("+- ", "track=none: retained profiles were collected earlier or under other role/database settings")
	}
	shown := v.t.Rows
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	total := 0.0
	for _, s := range v.t.Rows {
		total += s.TotalExecS
	}
	for _, s := range shown {
		share := "-"
		if total > 0 {
			share = fmt.Sprintf("%.1f%%", s.TotalExecS*100/total)
		}
		h.line("+- ", "queryid="+cell(s.QueryID)+" user="+orSQLName(s.Username)+" database="+orSQLName(s.Datname))
		h.line("|  ", fmt.Sprintf("total=%s share=%s calls=%d mean=%s rows=%d read=%d temp=%d", execTime(s.TotalExecS), share, s.Calls, execTime(s.MeanExecS), s.Rows, s.SharedBlksRead, s.TempBlksWritten))
		q := "?"
		if !s.Masked() {
			q = orSQLName(s.Query)
		}
		h.line("|  SQL: ", q)
	}
	if len(v.t.Rows) > len(shown) {
		h.line("+- ", fmt.Sprintf("%d more profiles; use --limit 0 to show all", len(v.t.Rows)-len(shown)))
	}

	for _, statement := range shown {
		if statement.QueryID != nil {
			h.section("NEXT", "")
			cmd := fmt.Sprintf("kbdiag sql show --id=%d", *statement.QueryID)
			if v.sqlDB != "" {
				cmd += " --sql-db='" + strings.ReplaceAll(v.sqlDB, "'", "'\\''") + "'"
			}
			if v.sqlUser != "" {
				cmd += " --sql-user='" + strings.ReplaceAll(v.sqlUser, "'", "'\\''") + "'"
			}
			h.line("+- ", cmd)
			break
		}
	}

	return h.err
}
