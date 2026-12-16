package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"golang.org/x/text/width"
)

// writeTable prints an aligned table: every line starts with indent, columns
// are two spaces apart, and no line ends in spaces. Widths are
// terminal columns, so Chinese text stays aligned (tabwriter counts runes).
// A nil header prints rows only; rows may be shorter than the widest.
func writeTable(w io.Writer, indent string, header []string, rows [][]string) error {
	all := rows
	if header != nil {
		all = append([][]string{header}, rows...)
	}
	n := 0
	for _, r := range all {
		n = max(n, len(r))
	}
	widths := make([]int, n)
	for _, r := range all {
		for i, c := range r {
			widths[i] = max(widths[i], displayWidth(c))
		}
	}
	for _, r := range all {
		var b strings.Builder
		b.WriteString(indent)
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-displayWidth(c)+2))
			}
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(b.String(), " ")); err != nil {
			return err
		}
	}
	return nil
}

// maxName caps names (user, database, application) in tables, in terminal
// columns: one long application name must not push every other column off
// the screen. --json has the full value.
const maxName = 30

// name is cell cut to maxName terminal columns.
func name(v any) string { return fitWidth(cell(v), maxName) }

// fitWidth cuts s to at most w terminal columns, marking the cut with "...".
func fitWidth(s string, w int) string {
	if displayWidth(s) <= w {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		rw := displayWidth(string(r))
		if n+rw > w-3 {
			break
		}
		b.WriteRune(r)
		n += rw
	}
	return b.String() + "..."
}

// displayWidth counts terminal columns: East Asian wide and fullwidth
// characters take two.
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}
	return n
}

// diagnosticWriter shares ASCII hierarchy, terminal width and 16-color styling
// between table, top and SQL profiles. Values are escaped before wrapping.
type diagnosticWriter struct {
	w     io.Writer
	width int
	pal   palette
	err   error
}

func newDiagnosticWriter(w io.Writer) *diagnosticWriter {
	return &diagnosticWriter{w: w, width: termWidth(w), pal: paletteFor(w)}
}

func (h *diagnosticWriter) line(prefix, text string) {
	text = domainASCII(text)
	if prefix == "+- " || prefix == "|  " || prefix == "  " {
		prefix = ""
	}
	if strings.HasPrefix(prefix, "|  ") {
		prefix = strings.TrimPrefix(prefix, "|  ")
	}
	available := max(1, h.width-len(prefix)-2)
	for {
		part := text
		if len(part) > available {
			cut := strings.LastIndexByte(part[:available+1], ' ')
			if cut <= 0 {
				cut = available
			}
			part, text = part[:cut], strings.TrimLeft(part[cut:], " ")
		} else {
			text = ""
		}
		if h.err == nil {
			_, h.err = fmt.Fprintln(h.w, "  "+prefix+part)
		}
		if text == "" {
			break
		}
		prefix = strings.Repeat(" ", len(prefix))
	}
}

func (h *diagnosticWriter) section(label, detail string) {
	if h.err == nil {
		h.err = writeSection(h.w, h.pal, label)
	}
	if detail != "" {
		h.line("", detail)
	}
}

// SetTableDiagnostics preserves table's JSON contract and existing findings.
func (r *Report) SetTableDiagnostics(i facts.TableInfos, z facts.TableSizes, s facts.TableStats, x facts.TableIndexes, l facts.FreezeLimits, found bool) {
	r.layout = func(r *Report, w io.Writer) error {
		h := newDiagnosticWriter(w)
		h.section("TABLE", "")
		if i.Status != facts.StatusOK {
			h.line("+- ", string(i.Status)+": "+i.Reason)
			return h.err
		}
		if !found || len(i.Rows) != 1 {
			h.line("+- ", "not found or not a table")
			return h.err
		}
		t := i.Rows[0]
		persist := map[string]string{"p": "permanent", "u": "unlogged", "t": "temporary"}[t.Relpersistence]
		if persist == "" {
			persist = cell(t.Relpersistence)
		}
		h.line("+- ", t.Schemaname+"."+t.Relname+" ("+relkind(t.Relkind)+", "+persist+")")
		h.line("|  ", fmt.Sprintf("oid=%d estimated rows=%g pages=%d reloptions=%s", t.OID, t.Reltuples, t.Relpages, strings.Join(t.Reloptions, ",")))
		h.section("1 SIZE / STORAGE", "")
		catalogOnly := r.Data[facts.TableSizeID].Meta["mode"] == "catalog-only"
		if catalogOnly {
			if t.Relkind == "p" {
				h.line("+- ", "catalog-only: partition parent has no local heap (sys_class.relpages ignored; storage lives in leaf partitions; use kbdiag object partition)")
			} else {
				bs := t.BlockSize
				if bs <= 0 {
					bs = 8192
				}
				est := "unknown"
				if t.Relpages >= 0 {
					est = size(float64(int64(t.Relpages) * bs))
				}
				h.line("+- ", fmt.Sprintf("catalog-only (estimated): heap=%s (sys_class.relpages=%d); exact total/indexes/TOAST skipped to avoid AccessShareLock", est, t.Relpages))
			}
		} else if z.Status == facts.StatusOK && len(z.Rows) > 0 {
			v := z.Rows[0]
			h.line("+- ", fmt.Sprintf("total=%s heap=%s indexes=%s TOAST=%s", size(float64(v.TotalBytes)), size(float64(v.TableBytes)), size(float64(v.IndexBytes)), sizeOf(v.ToastBytes)))
		} else {
			h.line("+- ", "unavailable: "+string(z.Status)+" "+z.Reason)
		}
		if t.Relkind == "p" {
			h.line("+- ", "partition parent: no heap of its own; these sizes exclude child storage")
		} else {
			h.line("+- ", "relation-local storage; partition leaves report their own heap/indexes/TOAST")
		}
		dbArg := ""
		if r.targetContext().Endpoint == "" {
			dbArg = dbScopeArg(r.Context.Database)
		}
		scope, safeScope := objScopeArgs([]string{t.Schemaname}, false)
		if t.Relkind == "p" {
			target := ""
			if t.ChildSchema != nil && t.ChildName != nil {
				target = tableTarget(*t.ChildSchema, *t.ChildName)
			}
			if target != "" {
				modeArg := ""
				if catalogOnly {
					modeArg = " --catalog-only"
				}
				writeNextLine(w, h.pal, r, "  ", "kbdiag object table"+dbArg+modeArg+" "+target, "inspect one direct partition", h.width)
			} else {
				h.line("", "No directly addressable partition; check schema access and partition names.")
			}
		}
		for _, clue := range rule.TableClues(i, s, x, l) {
			h.section(clue.Title, clue.Detail)
			next := clue.Next
			if strings.Contains(next, "kbdiag maint vacuum") {
				if safeScope {
					next = strings.ReplaceAll(next, "kbdiag maint vacuum", "kbdiag maint vacuum"+dbArg+scope)
				} else {
					next = "Inspect raw schema identifiers with --json before reviewing vacuum coverage"
				}
			}
			if dbArg != "" && strings.Contains(next, "kbdiag maint freeze") {
				next = strings.ReplaceAll(next, "kbdiag maint freeze", "kbdiag maint freeze"+dbArg)
			}
			if strings.HasPrefix(next, "kbdiag ") && r.targetContext().Endpoint != "" {
				writeNextLine(w, h.pal, r, "  ", next, "", h.width)
			} else {
				h.line("", "note: "+next)
			}
		}
		idxSubtitle := "counters are cumulative, node-local; reset time is unknown"
		if r.Data[facts.TableIndexesID].Meta["mode"] == "catalog-only" {
			idxSubtitle = "catalog-only: sizes estimated from relpages; definitions skipped to avoid AccessShareLock; counters are cumulative, node-local"
		}
		h.section("INDEX DETAILS", idxSubtitle)
		if x.Status != facts.StatusOK {
			h.line("  ", "unavailable: "+string(x.Status)+" "+x.Reason)
		} else if len(x.Rows) > 0 {
			cols := []TableCol{
				{Title: "index", Align: AlignLeft},
				{Title: "size", Align: AlignRight},
				{Title: "scans", Align: AlignRight},
				{Title: "valid", Align: AlignLeft},
				{Title: "pk", Align: AlignLeft},
				{Title: "unique", Align: AlignLeft},
				{Title: "definition", Align: AlignLeft},
			}
			var rows [][]string
			for _, idx := range x.Rows {
				rows = append(rows, []string{
					idx.Name,
					sizeOf(idx.Bytes),
					cell(idx.IdxScan),
					fmt.Sprint(idx.IsValid),
					fmt.Sprint(idx.IsPrimary),
					fmt.Sprint(idx.IsUnique),
					idx.Definition,
				})
			}
			if h.err == nil {
				h.err = writeAlignedTable(h.w, "  ", cols, rows, h.width)
			}
		}
		if h.err == nil {
			h.err = writeCompactFindings(h.w, h.pal, r.Findings, h.width)
		}
		var next []nextEntry
		if t.Relkind == "p" {
			if target := tableTarget(t.Schemaname, t.Relname); target != "" {
				next = append(next, nextEntry{Command: "kbdiag object partition" + dbArg + " --tree --bounds " + target, Note: "inspect partition hierarchy and bounds"})
			}
		}
		for _, f := range r.Findings {
			for _, n := range f.Next {
				next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
			}
		}
		if h.err == nil {
			if t.Relkind == "p" && len(next) > 2 {
				next = next[:2]
			}
			h.err = writeNextSection(h.w, h.pal, r, next, h.width)
		}
		return h.err
	}
}
