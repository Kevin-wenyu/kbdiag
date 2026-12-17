package report

import (
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetObjIndexDetail attaches the single-index profile without a list layout.
func (r *Report) SetObjIndexDetail(d facts.ObjIndexDetail) {
	r.constitution = func(r *Report, w io.Writer) error {
		width := termWidth(w)
		if err := writeObjOverview(w, r, "object index", "INDEX DETAIL", "target="+d.Target); err != nil {
			return err
		}
		if d.Status != facts.StatusOK {
			return sessionLine(w, "  unavailable: "+string(d.Status)+" "+d.Reason)
		}
		if len(d.Candidates) > 1 {
			if err := sessionLine(w, "  ambiguous target; specify <schema>.<name>"); err != nil {
				return err
			}
			for _, c := range d.Candidates {
				if err := sessionLine(w, fmt.Sprintf("  %s.%s (%s.%s, oid=%d)", c.Schema, c.Name, c.TableSchema, c.TableName, c.OID)); err != nil {
					return err
				}
			}
		} else if len(d.Rows) == 0 {
			if err := sessionLine(w, "  no matching index in the searched schema scope"); err != nil {
				return err
			}
		}
		for _, row := range d.Rows {
			scan := func(v *int64) string {
				if d.Standby {
					return "NULL (standby)"
				}
				return cell(v)
			}
			if err := writeViewKV(w, []viewKVItem{
				{Key: "index", Value: fmt.Sprintf("%s.%s oid=%d", row.Schema, row.Name, row.OID)},
				{Key: "table", Value: fmt.Sprintf("%s.%s oid=%d", row.TableSchema, row.TableName, row.TableOID)},
				{Key: "method", Value: fmt.Sprintf("%s  tablespace=%s", row.AccessMethod, cell(row.Tablespace))},
				{Key: "size", Value: fmt.Sprintf("estimated=%s exact=%s estimated_rows=%d", size(float64(row.EstimatedBytes)), sizeOf(row.ExactBytes), row.EstimatedRows)},
				{Key: "identity", Value: fmt.Sprintf("primary=%t unique=%t valid=%t ready=%t live=%t", row.IsPrimary, row.IsUnique, row.IsValid, row.IsReady, row.IsLive)},
			}); err != nil {
				return err
			}
			if err := viewSection(w, "SCANS  (cumulative, node-local counters may have reset)"); err != nil {
				return err
			}
			if err := writeViewKV(w, []viewKVItem{
				{Key: "index", Value: fmt.Sprintf("idx_scan=%s idx_tup_read=%s idx_tup_fetch=%s", scan(row.IdxScan), scan(row.IdxTupRead), scan(row.IdxTupFetch))},
				{Key: "table", Value: fmt.Sprintf("seq_scan=%s idx_scan=%s", scan(row.TableSeqScan), scan(row.TableIdxScan))},
				{Key: "stats_reset", Value: cell(row.StatsReset)},
			}); err != nil {
				return err
			}
			if err := viewSection(w, "INDEX DEFINITION"); err != nil {
				return err
			}
			def := "-"
			if row.IndexDef != nil {
				def = *row.IndexDef
			}
			if err := writeIndexDefinition(w, def); err != nil {
				return err
			}
		}
		if d.ExactPartial {
			if err := sessionLine(w, "  exact: partial; "+d.ExactError); err != nil {
				return err
			}
		}
		if d.DefError != "" {
			if err := sessionLine(w, "  definition unavailable: "+d.DefError); err != nil {
				return err
			}
		}
		var next []string
		if len(d.Rows) == 1 {
			row := d.Rows[0]
			if target := tableTarget(row.TableSchema, row.TableName); target != "" {
				next = append(next, "kbdiag object table"+r.viewDBArg()+" "+target)
			} else {
				if err := viewSection(w, "NEXT"); err != nil {
					return err
				}
				return sessionLine(w, "  Inspect raw owning-table identifiers with --json before drilling down")
			}
		}
		return writeConstitutionNext(w, r, next, width, 4)
	}
}

// Whitespace inside SQL literals and quoted identifiers is significant.
func writeIndexDefinition(w io.Writer, def string) error {
	return writeDefinition(w, "  ", def, termWidth(w))
}

func writeDefinition(w io.Writer, indent, def string, width int) error {
	width = max(20, width)
	def = escapeControl(def)
	for {
		cut, space, used := len(def), 0, len(indent)
		for i, r := range def {
			used += displayWidth(string(r))
			if used > width {
				cut = i
				if space > 0 {
					cut = space
				}
				break
			}
			if r == ' ' && i > 0 && def[i-1] != ' ' && (i+1 == len(def) || def[i+1] != ' ') {
				space = i
			}
		}
		if cut == 0 && def != "" {
			_, cut = utf8.DecodeRuneInString(def)
		}
		if _, err := fmt.Fprintln(w, indent+def[:cut]); err != nil {
			return err
		}
		if cut == len(def) {
			return nil
		}
		def = def[cut:]
		indent = "    "
	}
}
