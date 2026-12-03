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
	width := max(20, termWidth(w))
	fmt.Fprintf(w, "\n[SUMMARY]\n  %d FAIL, %d WARN | covered %d/9 | missing %d\n", fails, warns, covered, len(missing))
	if len(missing) > 0 {
		_ = domainLine(w, "  Missing domains: "+strings.Join(missing, ", "), width)
	}
	if len(r.Findings) > 0 {
		fmt.Fprintln(w, "\n[FINDINGS]")
	}
	for _, f := range r.Findings {
		fmt.Fprintf(w, "  %s %s\n", pal.verdict(string(f.Level)), escapeControl(f.ID))
		_ = domainLine(w, "    "+f.Symptom, width)
	}
	fmt.Fprintf(w, "\n%s\n", pal.bold("[DOMAIN MATRIX]"))
	if width < 60 {
		fmt.Fprintln(w, "  DOMAIN | STATUS | VERDICT\n    SUMMARY\n    DRILLDOWN")
	} else {
		fmt.Fprintln(w, "  DOMAIN | STATUS | VERDICT | SUMMARY | DRILLDOWN")
	}
	for _, row := range r.Data[CheckDomainsID].Rows {
		prefix := fmt.Sprintf("  %s | %s | %s | ", row[0], row[1], row[2])
		summaryText := checkSummary(row)
		suffix := " | " + fmt.Sprint(row[4])
		if width >= 60 && len(prefix)+len(domainASCII(summaryText))+len(suffix) <= width {
			fmt.Fprintf(w, "  %s | %s | %s | %s%s\n", row[0], row[1], pal.verdict(fmt.Sprint(row[2])), domainASCII(summaryText), suffix)
			continue
		}
		fmt.Fprintf(w, "  %s | %s | %s\n", row[0], row[1], pal.verdict(fmt.Sprint(row[2])))
		_ = domainLine(w, "    "+summaryText, width)
		fmt.Fprintln(w, "    "+pal.cyan(fmt.Sprint(row[4])))
	}
	seen := map[string]bool{}
	var nextLines []string
	// Prioritize confirmed FAIL and WARN domains ahead of missing coverage so a
	// 3-item coverage cap never hides an active incident.
	for tier := 0; tier < 3; tier++ {
		for _, row := range r.Data[CheckDomainsID].Rows {
			status, verdict, cmd := fmt.Sprint(row[1]), fmt.Sprint(row[2]), fmt.Sprint(row[4])
			if status == "ok" && verdict == "OK" {
				continue
			}
			matchesTier := (tier == 0 && verdict == "FAIL") ||
				(tier == 1 && verdict == "WARN") ||
				(tier == 2 && verdict != "FAIL" && verdict != "WARN")
			if !matchesTier || seen[cmd] {
				continue
			}
			if tier == 2 && len(seen) >= 3 {
				continue
			}
			seen[cmd] = true
			note := "inspect findings or restore coverage"
			if verdict == "FAIL" || verdict == "WARN" {
				note = "investigate " + verdict + " finding"
			}
			nextLines = append(nextLines, fmt.Sprintf("  %s  # %s: %s", pal.cyan(cmd), row[0], note))
		}
	}
	if len(nextLines) > 0 {
		fmt.Fprintln(w, "\n[NEXT]")
		for _, nl := range nextLines {
			fmt.Fprintln(w, nl)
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
