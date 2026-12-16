package report

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type freezeView struct {
	schemas    []string
	allSchemas bool
	is64BitXID bool
}

// writeFreeze is the freeze text layout (plan 2026-09-27 appendix B.2): the
// lines the ages are measured against, every database oldest first, then
// the oldest tables of the current one.
func (v *freezeView) write(r *Report, w io.Writer) error {
	scope := "schemas=all (current database; pass --schema to narrow tables)"
	if len(v.schemas) > 0 {
		scope = "schemas=" + escapeControl(strings.Join(v.schemas, ", ")) + " (current database; db-level freeze stays instance-wide)"
	} else if v.allSchemas {
		scope = "schemas=all (current database; db-level freeze is instance-wide)"
	}
	fmt.Fprintf(w, "scope: %s\n", scope)
	maxAge := 0.0
	is64Bit := v.is64BitXID
	if p := r.Data[facts.FreezeLimitsID]; p.Status != facts.StatusOK {
		writeNotOKAs(w, "limits", p.Status, reasonOf(p))
	} else {
		for _, row := range p.rows() {
			maxAge, _ = number(row["autovacuum_freeze_max_age"])
			if maxAge > float64(facts.XIDStopAge) {
				is64Bit = true
			}
			stopLine := fmt.Sprintf("%d  (new transaction IDs are refused)", facts.XIDStopAge)
			if is64Bit {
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
		fmt.Fprintln(w, "\ndatabases")
		writeKV(w, 0, [][2]string{{"count", fmt.Sprint(len(p.Rows))}})
		dbs := p.rows()
		sort.SliceStable(dbs, func(i, j int) bool {
			xa, _ := number(dbs[i]["xid_age"])
			xb, _ := number(dbs[j]["xid_age"])
			ma, _ := number(dbs[i]["mxid_age"])
			mb, _ := number(dbs[j]["mxid_age"])
			ga, gb := max(xa, ma), max(xb, mb)
			if ga != gb {
				return ga > gb
			}
			if xa != xb {
				return xa > xb
			}
			return cell(dbs[i]["datname"]) < cell(dbs[j]["datname"])
		})
		var rows [][]string
		for _, row := range dbs {
			age, _ := number(row["xid_age"])
			of := "-"
			margin := "?"
			if maxAge > 0 {
				margin = fmt.Sprint(max(0, int64(maxAge)-int64(age)))
				of = fmt.Sprintf("%.0f%%", math.Floor(age*100/maxAge))
			}
			left := fmt.Sprint(max(0, int64(facts.XIDStopAge)-int64(age)))
			if is64Bit {
				left = "-"
			}
			rows = append(rows, []string{name(row["datname"]), cell(row["xid_age"]), of, margin, cell(row["mxid_age"]), left})
		}
		if len(rows) > 0 {
			cols := []TableCol{
				{Title: "name", Align: AlignLeft},
				{Title: "xid age", Align: AlignRight},
				{Title: "of freeze max", Align: AlignRight},
				{Title: "to freeze max", Align: AlignRight},
				{Title: "mxid age", Align: AlignRight},
				{Title: "to XID stop", Align: AlignRight},
			}
			if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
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
	fmt.Fprintf(w, "\n%s\n", title)
	writeKV(w, 0, [][2]string{{"count", fmt.Sprintf("%d (oldest first)", len(p.Rows)+p.Truncated)}})
	var rows [][]string
	for _, row := range p.rows() {
		v, _ := number(row["heap_bytes_est"])
		sz := size(v)
		rows = append(rows, []string{escapeControl(fullCell(row["relation"])), relkind(cell(row["relkind"])), cell(row["xid_age"]), cell(row["mxid_age"]), sz})
	}
	if len(rows) > 0 {
		cols := []TableCol{
			{Title: "relation", Align: AlignLeft},
			{Title: "kind", Align: AlignLeft},
			{Title: "xid age", Align: AlignRight},
			{Title: "mxid age", Align: AlignRight},
			{Title: "heap (est.)", Align: AlignRight},
		}
		if err := writeAlignedTable(w, "  ", cols, rows, layoutWidth(w)); err != nil {
			return err
		}
	}
	writeTruncated(w, p.Truncated)
	return nil
}
