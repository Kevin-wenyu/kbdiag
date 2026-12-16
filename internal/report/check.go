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
	if err := writeSection(w, pal, "SUMMARY"); err != nil {
		return err
	}
	summaryItems := []kvItem{
		{Key: "findings", Value: fmt.Sprintf("%d FAIL, %d WARN", fails, warns)},
		{Key: "recovery", Value: "unverified (coverage measures evidence only)"},
		{Key: "coverage", Value: fmt.Sprintf("%d/%d covered, %d missing", covered, len(r.Data[CheckDomainsID].Rows), len(missing))},
	}
	if len(missing) > 0 {
		summaryItems = append(summaryItems, kvItem{Key: "missing", Value: strings.Join(missing, ", ")})
	}
	if err := writeKVBlock(w, "  ", summaryItems, width); err != nil {
		return err
	}
	if err := writeSection(w, pal, "DOMAIN MATRIX"); err != nil {
		return err
	}
	cols := []TableCol{
		{Title: "DOMAIN", Align: AlignLeft},
		{Title: "STATUS", Align: AlignLeft},
		{Title: "VERDICT", Align: AlignLeft},
		{Title: "SUMMARY", Align: AlignLeft},
		{Title: "DRILLDOWN", Align: AlignLeft},
	}
	matrixRows := make([][]string, 0, len(r.Data[CheckDomainsID].Rows))
	for _, row := range r.Data[CheckDomainsID].Rows {
		matrixRows = append(matrixRows, []string{
			fmt.Sprint(row[0]),
			fmt.Sprint(row[1]),
			fmt.Sprint(row[2]),
			checkSummary(row),
			fmt.Sprint(row[4]),
		})
	}
	if err := writeAlignedTable(w, "  ", cols, matrixRows, width); err != nil {
		return err
	}
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	restricted := len(r.Redacted) > 0
	for _, p := range r.Data {
		if p.Reason != nil && (strings.Contains(*p.Reason, "42501") || strings.Contains(*p.Reason, "insufficient_privilege")) {
			restricted = true
		}
	}
	if restricted {
		writeWrappedLine(w, pal, "  Access: ask the DBA to verify sys_monitor membership and permissions for the probes listed under COVERAGE / REDACTED before retrying.", "    ", "")
	}
	seen := map[string]bool{}
	var nextEntries []nextEntry
	// Prioritize confirmed FAIL and WARN domains ahead of missing coverage so a
	// two-action cap never hides an active incident.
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
			if tier == 2 && restricted {
				continue
			}
			seen[cmd] = true
			note := "inspect findings or restore coverage"
			if verdict == "FAIL" || verdict == "WARN" {
				note = "investigate " + verdict + " finding"
			}
			nextEntries = append(nextEntries, nextEntry{Command: cmd, Note: fmt.Sprintf("%s: %s", row[0], note)})
		}
	}
	return writeNextSection(w, pal, r, nextEntries, width)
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
