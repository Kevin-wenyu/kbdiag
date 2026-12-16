package report

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// maxCell caps long text (SQL) in the text table; --json has the full value.
const maxCell = 60

func (r *Report) WriteText(w io.Writer) error { return r.WriteTextAt(w, "") }

// WriteTextAt adds a credential-free transport target to text only. The JSON
// context and stable operation ID remain independent of the CLI route.
func (r *Report) WriteTextAt(w io.Writer, endpoint string) error {
	if err := writeTextHeader(r, w, endpoint); err != nil {
		return err
	}
	switch r.Command {
	case "wal.retention", "space.db", "space.tablespace", "repl", "slots", "cluster", "wal", "archive", "checkpoint", "vacuum", "freeze", "params", "license", "status", "space", "progress", "seq", "ha.summary", "maint.summary", "inst.summary":
		statusReady := r.Command == "status"
		if statusReady || r.layout != nil || r.slots != nil || strings.HasSuffix(r.Command, ".summary") {
			text := *r
			if statusReady && text.layout == nil {
				text.layout = func(r *Report, w io.Writer) error { return r.writeStatus(w) }
			}
			return renderDomainBody(&text, w)
		}
	}
	if r.Command == "check" && r.layout != nil {
		text := *r
		return text.layout(&text, w)
	}
	pal := paletteFor(w)
	width := termWidth(w)
	if r.locks != nil && (r.locks.opts.FilterPID != 0 || r.locks.opts.FilterTable != "") {
		_ = writeSection(w, pal, "GLOBAL FINDINGS")
		writeWrappedLine(w, pal, "  Verdict and findings cover all collected locks; focus filters only the chain below.", "    ", "")
	}
	// Render body sections first, then unified FINDINGS and NEXT (except legacy
	// custom layouts that handle their own NEXT/FINDINGS internally).
	var bodyErr error
	switch {
	case r.sessions != nil:
		bodyErr = r.sessions.write(r, w, r.Data[facts.SessionActivityID])
	case r.slots != nil:
		bodyErr = r.slots.write(w)
	case r.waits != nil:
		bodyErr = r.waits.write(r, w)
	case r.txn != nil:
		bodyErr = r.txn.write(r, w)
	case r.session != nil:
		bodyErr = r.session.write(r, w)
	case r.locks != nil:
		bodyErr = r.locks.write(r, w, r.Data[facts.LockListID])
	case r.layout != nil:
		bodyErr = r.layout(r, w)
	case r.Command == "status":
		bodyErr = r.writeStatus(w)
	default:
		bodyErr = r.writeTables(w)
	}
	if bodyErr != nil {
		return bodyErr
	}
	// Legacy locks/sessions/txn/obj/table/top/sql.show emit their own NEXT or
	// embed findings; standalone table/default reports render unified FINDINGS + NEXT here.
	if r.sessions == nil && r.slots == nil && r.waits == nil && r.txn == nil && r.session == nil && r.locks == nil && r.layout == nil && r.Command != "status" {
		if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
			return err
		}
		var next []nextEntry
		for _, f := range r.Findings {
			for _, n := range f.Next {
				next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
			}
		}
		if err := writeNextSection(w, pal, r, next, width); err != nil {
			return err
		}
	}
	return nil
}

func hasProbe(r *Report, id string) bool {
	_, ok := r.Data[id]
	return ok
}

// writeNotOK prints a probe that was not collected, with its reason.
func writeNotOK(w io.Writer, id string, p Probe) {
	reason := ""
	if p.Reason != nil {
		reason = *p.Reason
	}
	writeNotOKAs(w, id, p.Status, reason)
}

// writeTables prints each probe as a table, in probe_id order.
func (r *Report) writeTables(w io.Writer) error {
	pal := paletteFor(w)
	width := termWidth(w)
	ids := make([]string, 0, len(r.Data))
	for id := range r.Data {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := r.Data[id]
		if err := writeSection(w, pal, strings.ToUpper(strings.ReplaceAll(id, ".", " "))); err != nil {
			return err
		}
		if p.Status != "ok" {
			reason := ""
			if p.Reason != nil {
				reason = *p.Reason
			}
			_ = writeKVBlock(w, "  ", []kvItem{{Key: "status", Value: string(p.Status)}, {Key: "reason", Value: reason}}, width)
			continue
		}
		if len(p.Rows) == 0 {
			fmt.Fprintln(w, "  No rows observed")
			continue
		}
		cols := make([]TableCol, len(p.Columns))
		for i, colName := range p.Columns {
			align := AlignLeft
			if strings.HasSuffix(colName, "_bytes") || strings.HasSuffix(colName, "_s") || strings.HasSuffix(colName, "_count") || colName == "calls" || colName == "rows" {
				align = AlignRight
			}
			cols[i] = TableCol{Title: colName, Align: align}
		}
		rowsOut := make([][]string, len(p.Rows))
		for rIdx, row := range p.Rows {
			cells := make([]string, len(row))
			for i, v := range row {
				cells[i] = cell(v)
				if i < len(p.Columns) && strings.HasSuffix(p.Columns[i], "_bytes") {
					cells[i] = bytesCell(v)
				}
			}
			rowsOut[rIdx] = cells
		}
		if err := writeAlignedTable(w, "  ", cols, rowsOut, width); err != nil {
			return err
		}
		if p.Truncated > 0 {
			fmt.Fprintf(w, "  ... %d more rows not shown (use --limit 0 to show all)\n", p.Truncated)
		}
	}
	return nil
}

// cell formats one value for the text table: NULL as "-", whitespace
// collapsed, long text cut to maxCell runes.
func cell(v any) string {
	s := fullCell(v)
	if rs := []rune(s); len(rs) > maxCell {
		s = string(rs[:maxCell-3]) + "..."
	}
	return s
}

func fullCell(v any) string {
	if v == nil {
		return "-"
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "-"
		}
		v = rv.Elem().Interface()
	}
	return escapeControl(strings.Join(strings.Fields(fmt.Sprint(v)), " "))
}

// escapeControl makes control characters visible, so a query text cannot
// drive the terminal (ESC sequences clearing the screen, recoloring, ...),
// and so do format characters (bidi overrides that reorder what is shown),
// the Unicode line and paragraph separators, and bytes that are not UTF-8
// (a lone 0x9b is CSI on terminals that take 8-bit controls; a SQL_ASCII
// database passes such bytes through unconverted).
func escapeControl(s string) string {
	if utf8.ValidString(s) && strings.IndexFunc(s, hostile) < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case !hostile(r):
			b.WriteRune(r)
		case r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
		i += n
	}
	return b.String()
}

func hostile(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

func versionSensitive(operation string) bool {
	switch operation {
	case "status", "check", "params", "license", "freeze", "inst":
		return true
	}
	return strings.HasPrefix(operation, "inst.") || strings.HasPrefix(operation, "inst ")
}

func databaseScoped(operation string) bool {
	switch operation {
	case "table", "top-objects", "vacuum", "freeze", "seq", "cluster", "obj", "locks", "progress", "top", "sql.show":
		return true
	}
	return strings.HasPrefix(operation, "obj.")
}

func writeTextHeader(r *Report, w io.Writer, endpoint string) error {
	c := r.Context
	parts := []string{}
	if versionSensitive(r.Command) {
		parts = append(parts, escapeControl(c.Version))
	}
	parts = append(parts, escapeControl(c.Role))
	if r.Command == "status" && c.DatabaseMode != "" {
		parts = append(parts, escapeControl(c.DatabaseMode))
	}
	parts = append(parts, escapeControl(c.User)+"@"+escapeControl(c.Location))
	if endpoint != "" {
		parts = append(parts, "endpoint="+escapeControl(endpoint))
	}
	if databaseScoped(r.Command) {
		parts = append(parts, "db="+escapeControl(c.Database))
	}
	parts = append(parts, escapeControl(c.CollectedAt))
	if err := domainLine(w, fmt.Sprintf("%s  %s  (%s)", displayCommandLabel(r.Command), r.Verdict, strings.Join(parts, ", ")), min(80, termWidth(w))); err != nil {
		return err
	}
	return writeCoverage(r, w)
}

func writeCoverage(r *Report, w io.Writer) error {
	pal := paletteFor(w)
	width := termWidth(w)
	ids := make([]string, 0)
	for id, p := range r.Data {
		if p.Status == facts.StatusSkipped || p.Status == facts.StatusError ||
			(r.Command == "status" && id == facts.InstDiskID && p.Status == facts.StatusNotApplicable) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 && len(r.Redacted) == 0 && r.Verdict == "UNKNOWN" {
		if err := writeSection(w, pal, "COVERAGE"); err != nil {
			return err
		}
		if err := domainLine(w, "  Incomplete evidence: some fields cannot be judged; inspect probe details below.", width); err != nil {
			return err
		}
	}
	if len(ids) > 0 {
		if err := writeSection(w, pal, "COVERAGE"); err != nil {
			return err
		}
	}
	for _, id := range ids {
		p := r.Data[id]
		note := reasonOf(p)
		if r.Command == "status" && id == facts.InstDiskID && p.Status == facts.StatusNotApplicable {
			if note != "" {
				note += "; "
			}
			note += "local disk was not inspected"
		}
		if err := domainLine(w, "  "+id+": "+string(p.Status)+" ("+note+")", width); err != nil {
			return err
		}
	}
	if len(r.Redacted) > 0 {
		if err := writeSection(w, pal, "REDACTED"); err != nil {
			return err
		}
	}
	type redactKey struct {
		probe, reason string
		rows          int
	}
	type redactGroup struct {
		key    redactKey
		fields []string
	}
	var groups []redactGroup
	idx := map[redactKey]int{}
	for _, x := range r.Redacted {
		k := redactKey{probe: x.ProbeID, reason: x.Reason, rows: x.RowsAffected}
		if i, ok := idx[k]; ok {
			groups[i].fields = append(groups[i].fields, x.Field)
		} else {
			idx[k] = len(groups)
			groups = append(groups, redactGroup{key: k, fields: []string{x.Field}})
		}
	}
	for _, g := range groups {
		var msg string
		if len(g.fields) == 1 {
			msg = fmt.Sprintf("  %s.%s: %d rows (%s)", g.key.probe, g.fields[0], g.key.rows, g.key.reason)
		} else {
			msg = fmt.Sprintf("  %s: %d rows, %d fields masked (%s: %s)", g.key.probe, g.key.rows, len(g.fields), g.key.reason, strings.Join(g.fields, ", "))
		}
		if err := domainLine(w, msg, termWidth(w)); err != nil {
			return err
		}
	}
	return nil
}
