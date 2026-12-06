package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetObjIndexDetail attaches the single-index profile without a list layout.
func (r *Report) SetObjIndexDetail(d facts.ObjIndexDetail) {
	r.layout = func(r *Report, w io.Writer) error {
		h := newDiagnosticWriter(w)
		h.section("INDEX DETAIL", "target="+d.Target)
		if d.Status != facts.StatusOK {
			h.line("+- ", "unavailable: "+string(d.Status)+" "+d.Reason)
			return h.err
		}
		if len(d.Candidates) > 1 {
			h.line("+- ", "ambiguous target; specify <schema>.<name>")
			for _, c := range d.Candidates {
				h.line("|  ", fmt.Sprintf("%s.%s (%s.%s, oid=%d)", c.Schema, c.Name, c.TableSchema, c.TableName, c.OID))
			}
		} else if len(d.Rows) == 0 {
			h.line("+- ", "no matching index in the searched schema scope")
		}
		for _, row := range d.Rows {
			h.line("+- ", fmt.Sprintf("%s.%s oid=%d", row.Schema, row.Name, row.OID))
			h.line("|  ", fmt.Sprintf("table=%s.%s oid=%d method=%s tablespace=%s", row.TableSchema, row.TableName, row.TableOID, row.AccessMethod, cell(row.Tablespace)))
			h.line("|  ", fmt.Sprintf("size: estimated=%s exact=%s estimated_rows=%d", size(float64(row.EstimatedBytes)), sizeOf(row.ExactBytes), row.EstimatedRows))
			h.line("|  ", fmt.Sprintf("identity: primary=%t unique=%t valid=%t ready=%t live=%t", row.IsPrimary, row.IsUnique, row.IsValid, row.IsReady, row.IsLive))
			h.section("SCANS", "cumulative, node-local counters; statistics may have reset")
			scan := func(v *int64) string {
				if d.Standby {
					return "NULL (standby)"
				}
				return cell(v)
			}
			h.line("+- ", fmt.Sprintf("index: idx_scan=%s idx_tup_read=%s idx_tup_fetch=%s", scan(row.IdxScan), scan(row.IdxTupRead), scan(row.IdxTupFetch)))
			h.line("+- ", fmt.Sprintf("table: seq_scan=%s idx_scan=%s", scan(row.TableSeqScan), scan(row.TableIdxScan)))
			h.line("+- ", "stats_reset="+cell(row.StatsReset))
			h.section("INDEX DEFINITION", "")
			def := "-"
			if row.IndexDef != nil {
				def = escapeControl(*row.IndexDef)
			}
			h.line("+- ", def)
		}
		if d.ExactPartial {
			h.line("+- ", "exact: partial; "+d.ExactError)
		}
		if d.DefError != "" {
			h.line("+- ", "definition unavailable: "+d.DefError)
		}
		return h.err
	}
}
