package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// topView is the top text layout (plan 2026-09-27 appendix B.10): the
// statements in --by order, each with its share of all execution time.
// The numbers are cumulative, and the header says so.
type topView struct {
	t     facts.SQLTop
	by    string
	limit int
}

func (r *Report) SetTop(t facts.SQLTop, by string, limit int) {
	v := &topView{t: t, by: by, limit: limit}
	r.layout = func(r *Report, w io.Writer) error { return v.write(w) }
}

func (v *topView) write(w io.Writer) error {
	h := newDiagnosticWriter(w)
	h.section("STATEMENTS", fmt.Sprintf("%d profiles, by %s; cumulative since last reset (time unknown); read/temp in blocks", len(v.t.Rows), v.by))
	if v.t.Status != facts.StatusOK {
		h.line("+- ", string(v.t.Status)+": "+v.t.Reason)
		return h.err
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
	h.section("NEXT", "")
	for _, statement := range shown {
		if statement.QueryID != nil {
			h.line("+- ", fmt.Sprintf("kbdiag sql show --id=%d", *statement.QueryID))
			break
		}
	}
	h.line("+- ", "Use --sql-db / --sql-user to narrow identities")
	return h.err
}
