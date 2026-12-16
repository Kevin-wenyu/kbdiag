package report

import (
	"fmt"
	"io"
	"strings"
)

// Align specifies explicit column alignment in borderless aligned tables.
// Callers must declare alignment explicitly rather than inferring from values,
// because numeric identifiers such as PID, XID, OID, and query_id are left-aligned.
type Align int

const (
	AlignLeft Align = iota
	AlignRight
)

// TableCol describes one column in a borderless aligned table.
type TableCol struct {
	Title string
	Align Align
}

type kvItem struct {
	Key   string
	Value string
}

type nextEntry struct {
	Command string
	SQL     string
	Note    string
}

// displayCommandLabel translates legacy internal Report.Command operation IDs
// into canonical CLI labels for text headers without changing JSON report.command.
func displayCommandLabel(op string) string {
	switch op {
	case "profile":
		return "status sample"
	case "progress":
		return "session progress"
	case "vacuum":
		return "maint vacuum"
	case "freeze":
		return "maint freeze"
	case "checkpoint":
		return "wal checkpoint"
	case "repl":
		return "ha repl"
	case "slots":
		return "ha slots"
	case "cluster":
		return "ha cluster"
	case "wal.retention", "space.db", "space.tablespace":
		return strings.ReplaceAll(op, ".", " ")

	case "sessions":
		return "session"
	case "locks":
		return "lock"
	case "waits":
		return "session waits"
	case "top":
		return "sql top"
	case "sql.show":
		return "sql show"
	case "obj.summary":
		return "object summary"
	case "obj.partition":
		return "object partition"
	case "obj.tables":
		return "object table"
	case "obj.indexes":
		return "object index"
	case "seq":
		return "object seq"
	case "table":
		return "object table"
	case "top-objects":
		return "object top"
	case "params":
		return "server params"
	case "license":
		return "server license"
	case "archive":
		return "wal archive"
	case "inst", "inst.summary":
		return "server"
	case "inst.ext":
		return "server ext"
	case "ha.summary":
		return "ha"
	case "maint.summary":
		return "maint"
	default:
		return op
	}
}

func writeSection(w io.Writer, pal palette, title string) error {
	clean := domainASCII(strings.ToUpper(strings.TrimSpace(title)))
	if clean == "" {
		return nil
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, pal.bold(clean)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, strings.Repeat("-", len(clean)))
	return err
}

func padAligned(s string, width int, align Align) string {
	n := displayWidth(s)
	if n >= width {
		return s
	}
	pad := strings.Repeat(" ", width-n)
	if align == AlignRight {
		return pad + s
	}
	return s + pad
}

func writeKVBlock(w io.Writer, indent string, items []kvItem, width int) error {
	if len(items) == 0 {
		return nil
	}
	type cleanKV struct {
		key, val string
	}
	cleaned := make([]cleanKV, 0, len(items))
	maxKey := 0
	for _, it := range items {
		k := domainASCII(escapeControl(strings.TrimSpace(it.Key)))
		v := domainASCII(escapeControl(strings.TrimSpace(it.Value)))
		if v == "" {
			v = "-"
		}
		cleaned = append(cleaned, cleanKV{key: k, val: v})
		if len(k) > maxKey {
			maxKey = len(k)
		}
	}
	valIndent := strings.Repeat(" ", len(indent)+maxKey+3)
	for _, it := range cleaned {
		prefix := indent + padAligned(it.key, maxKey, AlignLeft) + " : "
		cont := valIndent
		if width > 0 && len(cont)+12 > width {
			cont = indent + "  "
		}
		for _, line := range wrapPlainText(prefix+it.val, cont, width) {
			if _, err := fmt.Fprintln(w, strings.TrimRight(line, " ")); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeAlignedTable(w io.Writer, indent string, cols []TableCol, rows [][]string, width int) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, indent+"No rows observed")
		return err
	}
	if len(cols) == 0 {
		return nil
	}
	titles := make([]string, len(cols))
	widths := make([]int, len(cols))
	for i, c := range cols {
		t := domainASCII(escapeControl(c.Title))
		titles[i] = t
		widths[i] = len(t)
	}
	cleanRows := make([][]string, len(rows))
	for rIdx, row := range rows {
		cr := make([]string, len(cols))
		for cIdx := range cols {
			val := "-"
			if cIdx < len(row) {
				escaped := domainASCII(escapeControl(row[cIdx]))
				if escaped != "" {
					val = escaped
				}
			}
			cr[cIdx] = val
			if len(val) > widths[cIdx] {
				widths[cIdx] = len(val)
			}
		}
		cleanRows[rIdx] = cr
	}

	total := len(indent) + max(0, len(cols)-1)*2
	for _, cw := range widths {
		total += cw
	}

	if width <= 0 || total <= width {
		var hdr, ul strings.Builder
		hdr.WriteString(indent)
		ul.WriteString(indent)
		for i, c := range cols {
			hdr.WriteString(padAligned(titles[i], widths[i], c.Align))
			ul.WriteString(strings.Repeat("-", widths[i]))
			if i < len(cols)-1 {
				hdr.WriteString("  ")
				ul.WriteString("  ")
			}
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(hdr.String(), " ")); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(ul.String(), " ")); err != nil {
			return err
		}
		for _, cr := range cleanRows {
			var line strings.Builder
			line.WriteString(indent)
			for i, c := range cols {
				line.WriteString(padAligned(cr[i], widths[i], c.Align))
				if i < len(cols)-1 {
					line.WriteString("  ")
				}
			}
			if _, err := fmt.Fprintln(w, strings.TrimRight(line.String(), " ")); err != nil {
				return err
			}
		}
		return nil
	}

	// Narrow fallback: aligned KV cards that gracefully wrap long quoted identifiers.
	for rIdx, cr := range cleanRows {
		if _, err := fmt.Fprintf(w, "%srow %d\n", indent, rIdx+1); err != nil {
			return err
		}
		items := make([]kvItem, len(cols))
		for i := range cols {
			items[i] = kvItem{Key: titles[i], Value: cr[i]}
		}
		if err := writeKVBlock(w, indent+"  ", items, width); err != nil {
			return err
		}
	}
	return nil
}

func writeCompactFindings(w io.Writer, pal palette, findings []Finding, width int) error {
	if len(findings) == 0 {
		return nil
	}
	if err := writeSection(w, pal, "FINDINGS"); err != nil {
		return err
	}
	for _, f := range findings {
		symptom := sanitizeDiagnostic(domainASCII(escapeControl(f.Symptom)), false)
		tag := "[" + string(f.Level) + "]"
		coloredTag := tag
		switch string(f.Level) {
		case "FAIL":
			coloredTag = pal.red(tag)
		case "WARN":
			coloredTag = pal.yellow(tag)
		default:
			coloredTag = pal.green(tag)
		}
		plainLine := fmt.Sprintf("  %s %s  %s", tag, domainASCII(f.ID), symptom)
		wrapped := wrapPlainText(plainLine, "    ", width)
		for i, line := range wrapped {
			if i == 0 && coloredTag != tag {
				line = strings.Replace(line, tag, coloredTag, 1)
			}
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
		if f.Cause != nil && *f.Cause != "" {
			cause := "    cause: " + sanitizeDiagnostic(domainASCII(escapeControl(*f.Cause)), false)
			for _, line := range wrapPlainText(cause, "      ", width) {
				if _, err := fmt.Fprintln(w, line); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type resolvedNext struct {
	fullCmd string
	badDB   bool
	sql     string
	note    string
}

func writeNextSection(w io.Writer, pal palette, r *Report, entries []nextEntry, width int) error {
	return writeNextBudget(w, pal, r, entries, width, 2)
}

func writeNextBudget(w io.Writer, pal palette, r *Report, entries []nextEntry, width, budget int) error {
	seen := map[string]bool{}
	var resolved []resolvedNext
	for _, e := range entries {
		if len(resolved) >= budget {
			break
		}
		if e.Command != "" {
			fullCmd, ok := r.formatNextCommand(e.Command)
			if !ok {
				if seen["bad_db"] {
					continue
				}
				seen["bad_db"] = true
				resolved = append(resolved, resolvedNext{badDB: true})
				continue
			}
			key := "cmd\x00" + fullCmd
			if seen[key] {
				continue
			}
			seen[key] = true
			resolved = append(resolved, resolvedNext{fullCmd: fullCmd, note: e.Note})
			continue
		}
		if e.SQL == "" {
			continue
		}
		key := "sql\x00" + e.SQL
		if seen[key] {
			continue
		}
		seen[key] = true
		resolved = append(resolved, resolvedNext{sql: e.SQL, note: e.Note})
	}
	if len(resolved) == 0 {
		return nil
	}
	if err := writeSection(w, pal, "NEXT"); err != nil {
		return err
	}
	for _, e := range resolved {
		if e.badDB {
			writeWrappedCommentLines(w, "target database name contains unsupported characters; inspect raw identifiers with --json", "  # ", width)
			continue
		}
		if e.fullCmd != "" {
			writeRawShellNext(w, pal, "  ", e.fullCmd, e.note, width)
			continue
		}
		sqlText := sanitizeDiagnostic(domainASCII(escapeControl(e.sql)), false)
		note := sanitizeDiagnostic(domainASCII(escapeControl(e.note)), false)
		line := "  " + sqlText
		if note != "" {
			line += "  # " + note
		}
		for _, wrapped := range wrapPlainText(line, "    ", width) {
			if _, err := fmt.Fprintln(w, wrapped); err != nil {
				return err
			}
		}
	}
	return nil
}
