package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetObjIndexDetail attaches the single-index profile without a list layout.
func (r *Report) SetObjIndexDetail(d facts.ObjIndexDetail) {
	r.layout = func(r *Report, w io.Writer) error {
		pal := paletteFor(w)
		width := termWidth(w)
		h := newDiagnosticWriter(w)
		h.section("INDEX DETAIL", "target="+d.Target)
		if d.Status != facts.StatusOK {
			h.line("  ", "unavailable: "+string(d.Status)+" "+d.Reason)
			_ = writeCompactFindings(w, pal, r.Findings, width)
			return h.err
		}
		if len(d.Candidates) > 1 {
			h.line("  ", "ambiguous target; specify <schema>.<name>")
			for _, c := range d.Candidates {
				h.line("  ", fmt.Sprintf("%s.%s (%s.%s, oid=%d)", c.Schema, c.Name, c.TableSchema, c.TableName, c.OID))
			}
		} else if len(d.Rows) == 0 {
			h.line("  ", "no matching index in the searched schema scope")
		}
		for _, row := range d.Rows {
			scan := func(v *int64) string {
				if d.Standby {
					return "NULL (standby)"
				}
				return cell(v)
			}
			_ = writeKVBlock(w, "  ", []kvItem{
				{Key: "index", Value: fmt.Sprintf("%s.%s oid=%d", row.Schema, row.Name, row.OID)},
				{Key: "table", Value: fmt.Sprintf("%s.%s oid=%d", row.TableSchema, row.TableName, row.TableOID)},
				{Key: "method", Value: fmt.Sprintf("%s  tablespace=%s", row.AccessMethod, cell(row.Tablespace))},
				{Key: "size", Value: fmt.Sprintf("estimated=%s exact=%s estimated_rows=%d", size(float64(row.EstimatedBytes)), sizeOf(row.ExactBytes), row.EstimatedRows)},
				{Key: "identity", Value: fmt.Sprintf("primary=%t unique=%t valid=%t ready=%t live=%t", row.IsPrimary, row.IsUnique, row.IsValid, row.IsReady, row.IsLive)},
			}, width)
			h.section("SCANS", "cumulative, node-local counters; statistics may have reset")
			_ = writeKVBlock(w, "  ", []kvItem{
				{Key: "index", Value: fmt.Sprintf("idx_scan=%s idx_tup_read=%s idx_tup_fetch=%s", scan(row.IdxScan), scan(row.IdxTupRead), scan(row.IdxTupFetch))},
				{Key: "table", Value: fmt.Sprintf("seq_scan=%s idx_scan=%s", scan(row.TableSeqScan), scan(row.TableIdxScan))},
				{Key: "stats_reset", Value: cell(row.StatsReset)},
			}, width)
			h.section("INDEX DEFINITION", "")
			def := "-"
			if row.IndexDef != nil {
				def = escapeControl(*row.IndexDef)
			}
			h.line("  ", def)
		}
		if d.ExactPartial {
			h.line("  ", "exact: partial; "+d.ExactError)
		}
		if d.DefError != "" {
			h.line("  ", "definition unavailable: "+d.DefError)
		}
		_ = writeCompactFindings(w, pal, r.Findings, width)
		var next []nextEntry
		if len(d.Rows) == 1 {
			row := d.Rows[0]
			dbArg := ""
			if r.targetContext().Endpoint == "" {
				dbArg = dbScopeArg(r.Context.Database)
			}
			if target := tableTarget(row.TableSchema, row.TableName); target != "" {
				next = append(next, nextEntry{Command: "kbdiag object table" + dbArg + " " + target, Note: "inspect owning table"})
			} else {
				_ = writeSection(w, pal, "NEXT")
				h.line("  ", "Inspect raw owning-table identifiers with --json before drilling down")
			}
		}
		for _, f := range r.Findings {
			for _, n := range f.Next {
				next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
			}
		}
		if len(next) > 0 {
			_ = writeNextSection(w, pal, r, next, width)
		}
		return h.err
	}
}
