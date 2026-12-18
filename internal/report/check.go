package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// CheckDomainsID records coverage separately from each domain's judgment.
const CheckDomainsID = "check.domains"

var CheckDomainColumns = []string{"domain", "status", "verdict", "summary", "drilldown"}

func (r *Report) SetCheck() { r.constitution = (*Report).writeCheck }

// Evidence links findings to domains without relying on finding order or text.
var checkDomain = map[string]string{
	facts.InstInfoID: "connections", facts.LicenseInfoID: "license",
	facts.SpaceDiskID: "disk", facts.SpaceWALID: "disk",
	facts.InstDownstreamsID: "replication", facts.InstUpstreamID: "replication", facts.ReplSyncID: "replication", facts.ReplReplayID: "replication",
	facts.SlotListID: "slots", facts.ArchiveStatusID: "archive", facts.ArchiveReadyID: "archive",
	facts.FreezeDatabasesID: "freeze", facts.FreezeLimitsID: "freeze", facts.LockListID: "locks",
	facts.SessionActivityID: "txn", facts.TxnPreparedID: "txn", facts.ObjIndexesID: "indexes",
}

func (r *Report) writeCheck(w io.Writer) error {
	width := max(20, termWidth(w))
	missing := r.missingProbes()
	restricted := len(r.Redacted) > 0
	retry := map[string]bool{}
	known := map[string]bool{}
	for id, why := range missing {
		known[checkDomain[id]] = true
		if strings.Contains(why, "42501") || strings.Contains(why, "insufficient_privilege") || strings.HasPrefix(why, "masked=") {
			restricted = true
		} else {
			retry[checkDomain[id]] = true
		}
	}
	domains := r.Data[CheckDomainsID].Rows
	if len(domains) == 0 {
		missing[CheckDomainsID] = "no row returned"
	}
	headers := []string{"DOMAIN", "STATUS", "VERDICT"}
	if width >= 100 {
		headers = append(headers, "DRILLDOWN")
	}
	var rows [][]string
	var subs []string
	var steps, sql []Next
	summaries := map[string]string{}
	counts := map[string]int{}
	for _, level := range []string{"FAIL", "WARN"} {
		for _, f := range r.Findings {
			if string(f.Level) != level {
				continue
			}
			counts[level]++
			for _, e := range f.Evidence {
				name := checkDomain[e.ProbeID]
				if summaries[name] == "" {
					summaries[name] = f.Symptom
				}
			}
			for _, n := range f.Next {
				if n.Command != "" {
					if otherNode(n.Note) {
						// New binds check findings for JSON and HTML. Undo only its exact prefix on this text copy.
						action, ok := strings.CutPrefix(n.Command, withConnectionTarget("kbdiag ", r.connTarget))
						if !ok || strings.HasPrefix(action, "-") {
							continue // Fall back to the domain drilldown below.
						}
						n.Command = "kbdiag " + action
					}
					steps = append(steps, n)
				} else if n.SQL != "" {
					sql = append(sql, n)
				}
			}
		}
		for _, row := range domains {
			if len(row) >= 5 && row[2] == level {
				steps = append(steps, Next{Command: fmt.Sprint(row[4])})
			}
		}
	}
	covered := 0
	for _, row := range domains {
		if len(row) < 5 {
			missing[CheckDomainsID] = "incomplete domain row"
			continue
		}
		name, status, verdict, summary, cmd := fmt.Sprint(row[0]), fmt.Sprint(row[1]), fmt.Sprint(row[2]), fmt.Sprint(row[3]), fmt.Sprint(row[4])
		if status == "ok" {
			covered++
		}
		_, gap, hasGap := strings.Cut(summary, "; missing: ")
		if status != "ok" || verdict == "UNKNOWN" || hasGap {
			if !hasGap {
				gap = summary
			}
			if gap == "" || gap == "no WARN/FAIL findings" {
				gap = "incomplete evidence"
			}
			localGap := !hasGap || strings.Contains(gap, "no row") || strings.Contains(gap, "segment size") || strings.Contains(gap, "not_applicable")
			if !known[name] || localGap {
				missing[name] = gap
			}
			if retry[name] || !known[name] || localGap {
				steps = append(steps, Next{Command: cmd})
			}
		}
		cells := []string{escapeControl(name), escapeControl(status), escapeControl(verdict)}
		if width >= 100 {
			cells = append(cells, escapeControl(cmd))
		}
		rows = append(rows, cells)
		var details []string
		if status != "ok" || verdict != "OK" {
			if first := summaries[name]; first != "" {
				summary = first
				if hasGap {
					summary += "; missing: " + gap
				}
			}
			details = append(details, strings.ReplaceAll(summary, "no WARN/FAIL findings", "incomplete evidence"))
		}
		if name == "archive" {
			p := r.Data[facts.ArchiveReadyID]
			ready := "unavailable"
			if p.Status == facts.StatusOK && len(p.Rows) > 0 {
				ready = fullCell(p.rows()[0]["ready"])
			}
			details = append(details, "archive.ready="+ready)
		}
		if width < 100 && (status != "ok" || verdict != "OK") {
			details = append(details, cmd)
		}
		sub := ""
		if len(details) > 0 {
			sub = "    " + escapeControl(strings.Join(details, "; "))
		}
		subs = append(subs, sub)
	}
	if err := writeConstitutionHeader(w, r, "check", width, missing); err != nil {
		return err
	}
	if restricted {
		if err := sessionLine(w, "  Access: ask the DBA to verify sys_monitor membership and probe permissions."); err != nil {
			return err
		}
	}
	if err := viewSection(w, "SUMMARY"); err != nil {
		return err
	}
	if err := writeViewKV(w, []viewKVItem{
		{"version", r.Context.Version},
		{"findings", fmt.Sprintf("%d FAIL, %d WARN", counts["FAIL"], counts["WARN"])},
		{"recovery", "unverified (coverage measures evidence only)"},
		{"coverage", fmt.Sprintf("%d/10 covered, %d missing", covered, 10-covered)},
	}); err != nil {
		return err
	}
	if err := viewSection(w, "DOMAIN MATRIX"); err != nil {
		return err
	}
	if err := writeTableWithSublines(w, "  ", palette{}, headers, rows, subs); err != nil {
		return err
	}
	if len(steps)+len(sql) == 0 {
		return nil
	}
	return writeNextSteps(w, r, append(steps, sql...), width, 0)
}
