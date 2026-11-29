package report

import (
	"fmt"
	"io"
	"strings"
)

// CheckDomainsID records coverage separately from each domain's judgment.
const CheckDomainsID = "check.domains"

var CheckDomainColumns = []string{"domain", "status", "verdict", "summary", "drilldown"}

func (r *Report) SetCheck() { r.layout = (*Report).writeCheck }

func (r *Report) writeCheck(w io.Writer) error {
	pal := paletteFor(w)
	covered := 0
	var missing []string
	for _, row := range r.Data[CheckDomainsID].Rows {
		if row[1] == "ok" {
			covered++
		} else {
			missing = append(missing, fmt.Sprint(row[0]))
		}
	}
	fails, warns := 0, 0
	for _, f := range r.Findings {
		if f.Level == "FAIL" {
			fails++
		}
		if f.Level == "WARN" {
			warns++
		}
	}
	fmt.Fprintf(w, "%s\n  %s | %d FAIL, %d WARN | covered %d/9 | missing %d\n", pal.bold("[OVERVIEW]"), pal.verdict(string(r.Verdict)), fails, warns, covered, len(missing))
	fmt.Fprintf(w, "  %s | %s | %s@%s | %s\n", escapeControl(r.Context.Version), escapeControl(r.Context.Role), escapeControl(r.Context.User), escapeControl(r.Context.Location), escapeControl(r.Context.CollectedAt))
	if len(missing) > 0 {
		fmt.Fprintln(w, "  Missing domains: "+strings.Join(missing, ", "))
	}
	fmt.Fprintf(w, "\n%s\n", pal.bold("[FINDINGS]"))
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "  No WARN/FAIL findings in collected evidence.")
	}
	for _, f := range r.Findings {
		fmt.Fprintf(w, "  %s %s\n    %s\n", pal.verdict(string(f.Level)), escapeControl(f.ID), escapeControl(f.Symptom))
	}
	fmt.Fprintf(w, "\n%s\n", pal.bold("[DOMAIN MATRIX]"))
	width := termWidth(w)
	if width < 60 {
		fmt.Fprintln(w, "  DOMAIN | STATUS | VERDICT\n    SUMMARY | DRILLDOWN")
	} else {
		fmt.Fprintln(w, "  DOMAIN | STATUS | VERDICT | SUMMARY | DRILLDOWN")
	}
	for _, row := range r.Data[CheckDomainsID].Rows {
		// Summary owns the remaining width; coverage and drilldown stay visible.
		prefix := fmt.Sprintf("  %s | %s | %s | ", row[0], row[1], row[2])
		suffix := " | " + fmt.Sprint(row[4])
		if len(prefix)+len(suffix)+12 > width {
			fmt.Fprintf(w, "  %s | %s | %s\n", row[0], row[1], pal.verdict(fmt.Sprint(row[2])))
			fmt.Fprintln(w, "    "+fitWidth(escapeControl(fmt.Sprint(row[3])), width-4))
			fmt.Fprintln(w, "    "+pal.cyan(fmt.Sprint(row[4])))
			continue
		}
		summary := fitWidth(escapeControl(fmt.Sprint(row[3])), width-len(prefix)-len(suffix))
		fmt.Fprintf(w, "  %s | %s | %s | %s%s\n", row[0], row[1], pal.verdict(fmt.Sprint(row[2])), summary, suffix)
	}
	fmt.Fprintf(w, "\n%s\n", pal.bold("[NEXT]"))
	seen := map[string]bool{}
	for _, row := range r.Data[CheckDomainsID].Rows {
		if row[1] == "ok" && row[2] == "OK" {
			continue
		}
		cmd := fmt.Sprint(row[4])
		if !seen[cmd] {
			fmt.Fprintf(w, "  %s  # %s: inspect findings or restore coverage\n", pal.cyan(cmd), row[0])
			seen[cmd] = true
		}
	}
	if len(seen) == 0 {
		fmt.Fprintln(w, "  kbdiag sessions  # inspect current activity")
	}
	writeRedacted(w, r.Redacted)
	return nil
}
