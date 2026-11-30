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
	fmt.Fprintf(w, "\n[SUMMARY]\n  %d FAIL, %d WARN | covered %d/9 | missing %d\n", fails, warns, covered, len(missing))
	if len(missing) > 0 {
		fmt.Fprintln(w, "[COVERAGE]\n  Missing domains: "+strings.Join(missing, ", "))
	}
	if len(r.Findings) > 0 {
		fmt.Fprintln(w, "\n[FINDINGS]")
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
			fmt.Fprintln(w, "    "+fitWidth(escapeControl(checkSummary(row)), width-4))
			fmt.Fprintln(w, "    "+pal.cyan(fmt.Sprint(row[4])))
			continue
		}
		summary := fitWidth(escapeControl(checkSummary(row)), width-len(prefix)-len(suffix))
		fmt.Fprintf(w, "  %s | %s | %s | %s%s\n", row[0], row[1], pal.verdict(fmt.Sprint(row[2])), summary, suffix)
	}
	seen := map[string]bool{}
	for _, row := range r.Data[CheckDomainsID].Rows {
		if row[1] == "ok" && row[2] == "OK" {
			continue
		}
		cmd := fmt.Sprint(row[4])
		if !seen[cmd] && len(seen) < 3 {
			if len(seen) == 0 {
				fmt.Fprintln(w, "\n[NEXT]")
			}
			fmt.Fprintf(w, "  %s  # %s: inspect findings or restore coverage\n", pal.cyan(cmd), row[0])
			seen[cmd] = true
		}
	}
	return nil
}

func checkSummary(row []any) string {
	s := fmt.Sprint(row[3])
	if row[1] != "ok" || row[2] == "UNKNOWN" {
		s = strings.ReplaceAll(s, "no WARN/FAIL findings", "incomplete evidence")
	} else {
		s = strings.ReplaceAll(s, "no WARN/FAIL findings", "within collected thresholds")
	}
	return s
}
