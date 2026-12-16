package report

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// RenderHASummary renders an already collected HA summary; it never probes.
func RenderHASummary(r *Report, w io.Writer) error { return RenderDomainText(r, w) }

// RenderDomainText supplies the shared Gate 1B hierarchy to the bounded domain
// commands. Existing layouts retain their derived values and ordering. Wide
// lines wrap without discarding evidence; JSON remains independent of text.
func RenderDomainText(r *Report, w io.Writer) error {
	if err := writeTextHeader(r, w, ""); err != nil {
		return err
	}
	return renderDomainBody(r, w)
}

func renderDomainBody(r *Report, w io.Writer) error {
	p := paletteFor(w)
	width := termWidth(w)
	if r.Command == "status" {
		width = min(width, 80)
	}
	line := func(s string) error { return domainLine(w, s, width) }
	section := func(s string) error {
		return writeSection(w, p, s)
	}
	body := domainLayoutBuffer{width: width}
	var err error
	switch {
	case r.slots != nil:
		err = r.slots.write(&body)
	case r.layout != nil:
		err = r.layout(r, &body)
	default:
		err = domainSummaryBody(r, &body)
	}
	if err != nil {
		return err
	}
	inNext := false
	inlineActions := 0
	for _, s := range strings.Split(strings.TrimSpace(body.String()), "\n") {
		if s == "" {
			inNext = false
			continue
		}
		if strings.HasPrefix(s, "No ") {
			inNext = false
			if err := line("  " + s); err != nil {
				return err
			}
			continue
		}
		if !strings.HasPrefix(s, " ") {
			title, rest, found := strings.Cut(s, ": ")
			if !found && strings.HasSuffix(s, ":") {
				title = strings.TrimSuffix(s, ":")
				found = true
			}
			inNext = strings.EqualFold(title, "next")
			if err := section(strings.ToUpper(domainASCII(title))); err != nil {
				return err
			}
			if found {
				trimmed := strings.TrimSpace(rest)
				if inNext {
					cmdPart, notePart, _ := strings.Cut(trimmed, "  # ")
					if inlineActions < 2 {
						writeRawShellNext(w, p, "  ", cmdPart, notePart, width)
						inlineActions++
					}
				} else if err := line("  " + trimmed); err != nil {
					return err
				}
			}
		} else if inNext {
			trimmed := strings.TrimSpace(s)
			cmdPart, notePart, _ := strings.Cut(trimmed, "  # ")
			if inlineActions < 2 {
				writeRawShellNext(w, p, "  ", cmdPart, notePart, width)
				inlineActions++
			}
		} else if err := line(s); err != nil {
			return err
		}
	}
	if len(r.Findings) > 0 {
		findingsToPrint := r.Findings
		truncatedNote := ""
		if strings.HasSuffix(r.Command, ".summary") && len(findingsToPrint) > 8 {
			truncatedNote = fmt.Sprintf("  ... %d more findings; use --json or the domain drilldown", len(findingsToPrint)-8)
			findingsToPrint = findingsToPrint[:8]
		}
		if err := writeCompactFindings(w, p, findingsToPrint, width); err != nil {
			return err
		}
		if truncatedNote != "" {
			if err := line(truncatedNote); err != nil {
				return err
			}
		}
	}
	seen := map[string]bool{}
	var nextEntries []nextEntry
	maxNext := 2 - inlineActions
	for _, f := range r.Findings {
		actions := f.Next
		if f.ID == "params.pending_restart" && len(actions) > 1 {
			if actions[1].Kind == "verify" {
				actions = actions[1:]
			} else {
				actions = actions[:1]
			}
		}
		for _, n := range actions {
			action := n.Command
			if action == "" {
				action = n.SQL
			}
			s := action + "\x00" + n.Note
			if action != "" && !seen[s] && len(seen) < maxNext {
				nextEntries = append(nextEntries, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
				seen[s] = true
			}
		}
	}
	if len(nextEntries) > 0 {
		if err := writeNextSection(w, p, r, nextEntries, width); err != nil {
			return err
		}
	}
	var drilldowns []string
	switch r.Command {
	case "ha.summary":
		drilldowns = []string{"kbdiag cluster", "kbdiag repl", "kbdiag slots", "kbdiag wal", "kbdiag wal archive"}
		if p, ok := r.Data[facts.ClusterNodesID]; ok && r.Context.Database != "esrep" &&
			p.Status != facts.StatusOK && p.Reason != nil && strings.Contains(*p.Reason, "no repmgr schema") {
			drilldowns[0] = "kbdiag cluster -d esrep"
		}
	case "maint.summary":
		drilldowns = []string{"kbdiag vacuum", "kbdiag freeze", "kbdiag checkpoint"}
	case "inst.summary":
		if r.Verdict == "OK" {
			return nil
		}
		drilldowns = []string{"kbdiag server params", "kbdiag server license"}
	}
	if len(drilldowns) > 0 && len(seen) == 0 && inlineActions == 0 {
		var entries []nextEntry
		for _, cmd := range drilldowns {
			entries = append(entries, nextEntry{Command: cmd, Note: "inspect full domain evidence"})
		}
		if err := writeNextSection(w, p, r, entries, width); err != nil {
			return err
		}
	}
	return nil
}

type domainLayoutBuffer struct {
	bytes.Buffer
	width int
}

// domainTable keeps normal tables when they fit and labels each field when
// they do not. This avoids silently clipping a lag, LSN or relation name on a
// narrow terminal. The outer renderer applies ASCII escaping and colors.
func domainTable(w io.Writer, indent string, headers []string, rows [][]string) error {
	if len(rows) == 0 {
		return domainLine(w, indent+"No rows observed", termWidth(w))
	}
	width := termWidth(w)
	if b, ok := w.(*domainLayoutBuffer); ok {
		width = b.width
	}
	if len(headers) == 0 {
		n := 0
		for _, row := range rows {
			n = max(n, len(row))
		}
		if n == 2 && tableFitsWidth(indent, nil, rows, width) {
			return writeTable(w, indent, nil, rows)
		}
		for i, row := range rows {
			if len(row) == 2 {
				if err := domainLine(w, fmt.Sprintf("%s  %s : %s", indent, row[0], row[1]), width); err != nil {
					return err
				}
				continue
			}
			_ = i
			if err := domainLine(w, indent+"  "+strings.Join(row, "  "), width); err != nil {
				return err
			}
		}
		return nil
	}
	cols := make([]TableCol, len(headers))
	for i, h := range headers {
		cols[i] = TableCol{Title: h, Align: AlignLeft}
	}
	return writeAlignedTable(w, indent, cols, rows, width)
}

// domainASCII keeps even server-supplied non-ASCII names readable on legacy
// terminals. Control characters are made visible before line wrapping.
func domainASCII(s string) string {
	var b strings.Builder
	for _, r := range escapeControl(s) {
		if r > 127 {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func domainLine(w io.Writer, s string, width int) error {
	s = domainASCII(s)
	for len(s) > width {
		cut := strings.LastIndexByte(s[:width], ' ')
		if cut < width/2 {
			cut = width
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(s[:cut], " ")); err != nil {
			return err
		}
		s = "    " + strings.TrimLeft(s[cut:], " ")
	}
	_, err := fmt.Fprintln(w, s)
	return err
}

func domainSummaryBody(r *Report, w io.Writer) error {
	ids := make([]string, 0, len(r.Data))
	for id := range r.Data {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := r.Data[id]
		fmt.Fprintf(w, "\n%s: %s, %d rows\n", id, p.Status, len(p.Rows))
		if p.Reason != nil {
			fmt.Fprintf(w, "  %s\n", escapeControl(*p.Reason))
		}
		if p.Status != facts.StatusOK {
			continue
		}
		// The summary is bounded independently of JSON evidence. Detailed lists
		// stay in their leaf commands; singleton identity/scope is never cut.
		for i, row := range p.Rows {
			if i == 2 {
				fmt.Fprintf(w, "  ... %d more rows; use the domain drilldown\n", len(p.Rows)-i)
				break
			}
			var cells []string
			for j, value := range row {
				if j < len(p.Columns) {
					text := cell(value)
					if strings.HasSuffix(p.Columns[j], "_bytes") {
						text = bytesCell(value)
					}
					if id == "inst.identity" || id == "maint.scope" || id == facts.LicenseInfoID ||
						(id == facts.ParamsChangedID && p.Columns[j] == "setting") ||
						(id == facts.InstInfoID && p.Columns[j] == "data_directory") {
						text = fullCell(value)
					}
					cells = append(cells, p.Columns[j]+"="+text)
				}
			}
			fmt.Fprintf(w, "  %s\n", strings.Join(cells, " | "))
		}
		if p.Truncated > 0 {
			fmt.Fprintf(w, "  ... %d more rows not shown\n", p.Truncated)
		}
	}
	return nil
}
