package report

import (
	"fmt"
	"io"
	"math"
	"math/big"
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
	r.constitution = v.write
}

func sqlScope(cmd, db, user string) string {
	if db != "" {
		cmd += " --sql-db=" + shellQuote(db)
	}
	if user != "" {
		cmd += " --sql-user=" + shellQuote(user)
	}
	return cmd
}

func statementSQL(s facts.Statement) string {
	if s.Masked() {
		return "?"
	}
	if s.Query == nil {
		return "-"
	}
	return escapeControl(*s.Query)
}

func perCall(n float64, calls int64) string {
	if calls <= 0 || n < 0 {
		return "-"
	}
	return fmt.Sprintf("%.3g", n/float64(calls))
}

func blockMetrics(s facts.Statement) (hit, blocks string) {
	total := float64(s.SharedBlksHit) + float64(s.SharedBlksRead)
	hit = "-"
	if total > 0 && s.SharedBlksHit >= 0 && s.SharedBlksRead >= 0 {
		hit = fmt.Sprintf("%.1f%%", 100*float64(s.SharedBlksHit)/total)
	}
	return hit, perCall(total, s.Calls)
}

func sqlContext(w io.Writer, db, user, track string) error {
	scope := "scope: instance-wide across all databases (header shows connection db)"
	if db != "" || user != "" {
		scope = fmt.Sprintf("scope filter: sql_db=%s sql_user=%s", orAnyDash(db), orAnyDash(user))
	}
	if err := sessionLine(w, "  "+scope); err != nil {
		return err
	}
	switch track {
	case "all":
		return sessionLine(w, "  track=all: nested execution time counts both in callers and in nested statements.")
	case "none":
		return sessionLine(w, "  track=none: retained profiles may predate disabled collection or reflect other settings.")
	}
	return nil
}

func (v *topView) write(r *Report, w io.Writer) error {
	width := max(20, termWidth(w))
	if err := writeConstitutionHeader(w, r, "sql top", width, r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, "STATEMENTS"); err != nil {
		return err
	}
	if err := sessionLine(w, fmt.Sprintf("  %d profiles by %s; cumulative since last reset (time unknown); read/temp in blocks", len(v.t.Rows), v.by)); err != nil {
		return err
	}
	if err := sqlContext(w, v.sqlDB, v.sqlUser, v.t.Track); err != nil {
		return err
	}
	if v.t.Status != facts.StatusOK {
		return sessionLine(w, "  "+string(v.t.Status)+": "+v.t.Reason)
	}
	shown := v.t.Rows
	if v.limit > 0 && len(shown) > v.limit {
		shown = shown[:v.limit]
	}
	if len(shown) == 0 {
		return sessionLine(w, "  No matching profiles")
	}
	total := 0.0
	for _, s := range v.t.Rows {
		if s.TotalExecS >= 0 && !math.IsInf(s.TotalExecS, 0) {
			total += s.TotalExecS
		}
	}
	headers := []string{"QUERYID", "TOTAL", "SHARE", "CALLS", "MEAN", "MAX", "HIT%", "BLKS/C", "READ", "TEMP", "USER@DB"}
	aligns := []Align{AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignLeft}
	var rows [][]string
	var next []string
	for _, s := range shown {
		share := "-"
		if total > 0 && s.TotalExecS >= 0 && !math.IsInf(s.TotalExecS, 0) {
			share = fmt.Sprintf("%.1f%%", s.TotalExecS/total*100)
		}
		id := fullCell(s.QueryID)
		if s.QueryID == nil && s.Masked() {
			id = "?"
		}
		hit, blocks := blockMetrics(s)
		user, db := deref(s.Username), deref(s.Datname)
		identity := "-"
		if user != "" || db != "" {
			if user == "" {
				identity = "-@" + escapeControl(db)
			} else if db == "" {
				identity = escapeControl(user) + "@-"
			} else {
				identity = escapeControl(user + "@" + db)
			}
		}
		rows = append(rows, []string{
			id, execTime(s.TotalExecS), share, count(big.NewInt(s.Calls)),
			execTime(s.MeanExecS), execTime(s.MaxExecS), hit, blocks,
			count(big.NewInt(s.SharedBlksRead)), count(big.NewInt(s.TempBlksWritten)), identity,
		})
		if len(next) == 0 && s.QueryID != nil && escapeControl(user) == user && escapeControl(db) == db {
			next = append(next, sqlScope("kbdiag sql show --id="+id, db, user))
		}
	}
	visible := make([][]string, len(rows))
	n := 1
	for _, layout := range []struct{ minWidth, cols int }{{120, 11}, {100, 10}, {100, 8}, {60, 5}, {60, 4}, {60, 3}} {
		if width < layout.minWidth {
			continue
		}
		for i := range rows {
			visible[i] = rows[i][:layout.cols]
		}
		if tableFitsWidth("  ", headers[:layout.cols], visible, width) {
			n = layout.cols
			break
		}
	}
	stats := make([]string, len(rows))
	for i, row := range rows {
		fields := []string{fmt.Sprintf("rows=%d", shown[i].Rows)}
		for j, value := range row[n:] {
			fields = append(fields, strings.ToLower(headers[n+j])+"="+value)
		}
		stats[i] = strings.Join(fields, "  ")
		visible[i] = row[:n]
	}
	if err := writeTableDetails(w, "  ", palette{}, headers[:n], visible, func(i int) error {
		if err := sessionLine(w, "    "+stats[i]); err != nil {
			return err
		}
		return writeDefinition(w, "    ", "sql: "+statementSQL(shown[i]), width)
	}, aligns[:n]...); err != nil {
		return err
	}
	if extra := len(v.t.Rows) - len(shown); extra > 0 {
		if err := sessionLine(w, fmt.Sprintf("  %d more profiles; use --limit 0 to show all", extra)); err != nil {
			return err
		}
	}
	return writeConstitutionNext(w, r, next, width, 2)
}
