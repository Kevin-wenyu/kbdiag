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
	p := paletteFor(w)
	width := termWidth(w)
	line := func(s string) error { return domainLine(w, s, width) }
	section := func(s string) error {
		var label bytes.Buffer
		if err := domainLine(&label, "["+s+"]", width); err != nil {
			return err
		}
		for _, l := range strings.Split(strings.TrimSuffix(label.String(), "\n"), "\n") {
			if _, err := fmt.Fprintln(w, p.bold(l)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := section("OVERVIEW"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "  %s | %s\n", p.verdict(string(r.Verdict)), r.Command); err != nil {
		return err
	}
	metadata := r.Context.Role + " | " + r.Context.User + "@" + r.Context.Location + " | " + r.Context.CollectedAt
	if versionSensitive(r.Command) {
		metadata = r.Context.Version + " | " + metadata
	}
	if databaseScoped(r.Command) || r.Command == "maint.summary" {
		metadata += " | db=" + r.Context.Database
	}
	if err := line("  " + metadata); err != nil {
		return err
	}
	if err := section("FINDINGS"); err != nil {
		return err
	}
	if len(r.Findings) == 0 {
		if err := line("  No WARN/FAIL findings in collected evidence; check probe coverage below."); err != nil {
			return err
		}
	}
	for i, f := range r.Findings {
		if strings.HasSuffix(r.Command, ".summary") && i == 8 {
			if err := line(fmt.Sprintf("  ... %d more findings; use --json or the domain drilldown", len(r.Findings)-i)); err != nil {
				return err
			}
			break
		}
		if err := line("  " + string(f.Level) + " " + f.ID + ": " + f.Symptom); err != nil {
			return err
		}
		if f.Cause != nil {
			if err := line("    cause: " + *f.Cause); err != nil {
				return err
			}
		}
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
	for _, s := range strings.Split(strings.TrimSpace(body.String()), "\n") {
		if s == "" {
			continue
		}
		if !strings.HasPrefix(s, " ") {
			title, rest, found := strings.Cut(s, ":")
			if err := section(strings.ToUpper(domainASCII(title))); err != nil {
				return err
			}
			if found {
				if err := line("  " + strings.TrimSpace(rest)); err != nil {
					return err
				}
			}
		} else if err := line(s); err != nil {
			return err
		}
	}
	if len(r.Redacted) > 0 {
		if err := section("REDACTED"); err != nil {
			return err
		}
		for _, x := range r.Redacted {
			if err := line(fmt.Sprintf("  %s.%s: %d rows (%s)", x.ProbeID, x.Field, x.RowsAffected, x.Reason)); err != nil {
				return err
			}
		}
	}
	if err := section("NEXT"); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			action := n.Command
			if action == "" {
				action = n.SQL
			}
			s := n.Kind + ": " + action + "  # " + n.Note
			if !seen[s] {
				if strings.HasSuffix(r.Command, ".summary") && len(seen) == 8 {
					break
				}
				if err := line("  " + s); err != nil {
					return err
				}
				seen[s] = true
			}
		}
	}
	var drilldowns []string
	switch r.Command {
	case "ha.summary":
		drilldowns = []string{"kbdiag ha cluster", "kbdiag ha repl", "kbdiag ha slots", "kbdiag wal", "kbdiag wal archive"}
		if p, ok := r.Data[facts.ClusterNodesID]; ok && r.Context.Database != "esrep" &&
			p.Status != facts.StatusOK && p.Reason != nil && strings.Contains(*p.Reason, "no repmgr schema") {
			drilldowns[0] = "kbdiag ha cluster -d esrep"
		}
	case "maint.summary":
		drilldowns = []string{"kbdiag maint vacuum", "kbdiag maint freeze", "kbdiag wal checkpoint"}
	case "inst.summary":
		drilldowns = []string{"kbdiag inst params", "kbdiag inst license"}
	}
	for _, cmd := range drilldowns {
		if err := line("  " + cmd + "  # inspect full domain evidence"); err != nil {
			return err
		}
	}
	if len(drilldowns) > 0 {
		return nil
	}
	if len(seen) == 0 {
		return line("  Repeat this command to compare evidence; restore skipped/error probe coverage before judging health.")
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
	width := termWidth(w)
	if b, ok := w.(*domainLayoutBuffer); ok {
		width = b.width
	}
	var widths []int
	for _, row := range append([][]string{headers}, rows...) {
		for i, s := range row {
			for len(widths) <= i {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len(domainASCII(s)))
		}
	}
	total := len(indent) + max(0, len(widths)-1)*2
	for _, n := range widths {
		total += n
	}
	if total <= width {
		return writeTable(w, indent, headers, rows)
	}
	for i, row := range rows {
		if len(headers) > 0 {
			fmt.Fprintf(w, "%srow %d\n", indent, i+1)
		}
		for j, s := range row {
			label := ""
			if j < len(headers) {
				label = headers[j] + ": "
			}
			if len(headers) == 0 && len(row) == 2 {
				if j == 0 {
					continue
				}
				label = row[0] + ": "
			}
			if err := domainLine(w, indent+"  "+label+s, width); err != nil {
				return err
			}
		}
	}
	return nil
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
					if id == "inst.identity" || id == "maint.scope" {
						text = fmt.Sprint(value)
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
