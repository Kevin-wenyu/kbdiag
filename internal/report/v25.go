package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// The v2.5 "output constitution" views (ha, ha repl, ha slots, ha cluster,
// wal, wal archive, wal checkpoint) own their whole text output: a single
// viewHeader line with top FAIL/WARN/UNKNOWN alerts, plain section titles,
// aligned tables and KV rows that keep UTF-8 (escapeControl only, no
// \uXXXX escaping), and NEXT commands at the bottom. They bypass
// renderDomainBody entirely; the Report.constitution func renders everything.

// writeConstitutionHeader prints the shared header block.
func writeConstitutionHeader(w io.Writer, r *Report, cmd string, width int, missing map[string]string) error {
	_, err := fmt.Fprintln(w, strings.Join(r.viewHeader(cmd, width, missing), "\n"))
	return err
}

// viewSection prints a bare uppercase section title, like "WAITING FOR",
// preceded by a blank line and wrapped like any other output line.
func viewSection(w io.Writer, title string) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	for _, l := range viewLine(title, termWidth(w)) {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}

// viewKVItem is one aligned "key : value" row.
type viewKVItem struct {
	Key   string
	Value string
}

// writeViewKV prints aligned key : value rows. Values keep UTF-8; only
// control/bidi characters are escaped (viewLine). Empty values show "-".
func writeViewKV(w io.Writer, items []viewKVItem) error {
	width := termWidth(w)
	kw := 0
	for _, it := range items {
		kw = max(kw, len(it.Key))
	}
	for _, it := range items {
		v := it.Value
		if v == "" {
			v = "-"
		}
		for _, l := range viewLine(fmt.Sprintf("  %-*s : %s", kw, it.Key, v), width) {
			if _, err := fmt.Fprintln(w, l); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeConstitutionNext renders the NEXT block through nextLines; it is a
// no-op when there are no candidate commands.
func writeConstitutionNext(w io.Writer, r *Report, commands []string, width, limit int) error {
	if len(commands) == 0 {
		return nil
	}
	_, err := fmt.Fprintln(w, strings.Join(r.nextLines(commands, width, limit), "\n"))
	return err
}

// findingsNextCommands collects the Command entries of report findings in
// order, dropping duplicates and SQL-only next steps.
func findingsNextCommands(r *Report) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			if n.Command == "" || seen[n.Command] {
				continue
			}
			seen[n.Command] = true
			out = append(out, n.Command)
		}
	}
	return out
}

// probeStatusLine renders a compact "status (reason)" body line for a probe
// that did not return usable rows; coverage lines already carry the same
// reason, this keeps the section honest inside the body.
func probeStatusLine(p Probe) string {
	s := string(p.Status)
	if p.Reason != nil && *p.Reason != "" {
		return fmt.Sprintf("%s (%s)", s, *p.Reason)
	}
	return s
}

// statusReasonLine is probeStatusLine for facts-level statuses whose Reason
// is a plain string.
func statusReasonLine(status facts.Status, reason string) string {
	s := string(status)
	if reason != "" {
		return fmt.Sprintf("%s (%s)", s, reason)
	}
	return s
}

// upstreamProbeRow returns the first inst.upstream row as a column map, or
// nil when the probe has no usable row.
func upstreamProbeRow(r *Report) map[string]any {
	p := r.Data[facts.InstUpstreamID]
	if p.Status != facts.StatusOK || len(p.Rows) == 0 {
		return nil
	}
	return p.rows()[0]
}

// receivedTLI reads the received_tli column of an inst.upstream probe row;
// missing/NULL reports "" so callers can show "-".
func receivedTLI(row map[string]any) string {
	if row == nil {
		return ""
	}
	if v, ok := number(row["received_tli"]); ok {
		return fmt.Sprintf("%d", int64(v))
	}
	return ""
}

// parseWALFileTLI reads the timeline from a WAL file name's first 8 hex
// digits (e.g. "0000000300000000000000A9" -> 3). Anything shorter, non-hex,
// or timeline 0 is not a TLI and reports ok=false.
func parseWALFileTLI(name string) (uint32, bool) {
	if len(name) < 8 {
		return 0, false
	}
	var t uint64
	for _, c := range name[:8] {
		var d uint64
		switch {
		case c >= '0' && c <= '9':
			d = uint64(c - '0')
		case c >= 'a' && c <= 'f':
			d = uint64(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = uint64(c-'A') + 10
		default:
			return 0, false
		}
		t = t<<4 | d
	}
	if t == 0 || t > 0xFFFFFFFF {
		return 0, false
	}
	return uint32(t), true
}
