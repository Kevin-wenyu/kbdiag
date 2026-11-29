package report

import (
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// writeFreeze is the freeze text layout (plan 2026-09-27 appendix B.2): the
// lines the ages are measured against, every database oldest first, then
// the oldest tables of the current one.
func (r *Report) writeFreeze(w io.Writer) error {
	maxAge := 0.0
	if p := r.Data[facts.FreezeLimitsID]; p.Status != facts.StatusOK {
		writeNotOKAs(w, "limits", p.Status, reasonOf(p))
	} else {
		for _, row := range p.rows() {
			maxAge, _ = number(row["autovacuum_freeze_max_age"])
			stopLine := fmt.Sprintf("%d  (new transaction IDs are refused)", facts.XIDStopAge)
			if maxAge > float64(facts.XIDStopAge) {
				stopLine = "64-bit xid (32-bit PG12 stop limit not applicable)"
			}
			fmt.Fprintln(w, "\nlimits")
			writeKV(w, 0, [][2]string{
				{"autovacuum_freeze_max_age", cell(row["autovacuum_freeze_max_age"])},
				{"autovacuum_multixact_freeze_max_age", cell(row["autovacuum_multixact_freeze_max_age"])},
				{"xid stop limit", stopLine},
			})
		}
	}
	if p := r.Data[facts.FreezeDatabasesID]; p.Status != facts.StatusOK {
		writeNotOKAs(w, "databases", p.Status, reasonOf(p))
	} else {
		fmt.Fprintf(w, "\ndatabases: %d\n", len(p.Rows))
		dbs := p.rows()
		sort.SliceStable(dbs, func(i, j int) bool {
			a, _ := number(dbs[i]["xid_age"])
			b, _ := number(dbs[j]["xid_age"])
			if a != b {
				return a > b
			}
			return cell(dbs[i]["datname"]) < cell(dbs[j]["datname"])
		})
		var rows [][]string
		for _, row := range dbs {
			age, _ := number(row["xid_age"])
			of := "-"
			if maxAge > 0 {
				of = fmt.Sprintf("%.0f%%", math.Floor(age*100/maxAge))
			}
			left := fmt.Sprint(max(0, int64(facts.XIDStopAge)-int64(age)))
			if maxAge > float64(facts.XIDStopAge) {
				left = "-"
			}
			rows = append(rows, []string{name(row["datname"]), cell(row["xid_age"]), of, cell(row["mxid_age"]), left})
		}
		if len(rows) > 0 {
			if err := domainTable(w, "  ", []string{"name", "xid age", "of freeze max", "mxid age", "xids left"}, rows); err != nil {
				return err
			}
		}
	}
	p := r.Data[facts.FreezeTablesID]
	title := "tables in " + escapeControl(r.Context.Database)
	if r.Context.Database == "" {
		title = "tables"
	}
	if p.Status != facts.StatusOK {
		writeNotOKAs(w, title, p.Status, reasonOf(p))
		return nil
	}
	fmt.Fprintf(w, "\n%s: %d, oldest first\n", title, len(p.Rows)+p.Truncated)
	var rows [][]string
	for _, row := range p.rows() {
		v, _ := number(row["heap_bytes_est"])
		sz := size(v)
		rows = append(rows, []string{fitWidth(cell(row["relation"]), 2*maxName), relkind(cell(row["relkind"])), cell(row["xid_age"]), cell(row["mxid_age"]), sz})
	}
	if len(rows) > 0 {
		if err := domainTable(w, "  ", []string{"relation", "kind", "xid age", "mxid age", "heap (est.)"}, rows); err != nil {
			return err
		}
	}
	writeTruncated(w, p.Truncated)
	return nil
}
