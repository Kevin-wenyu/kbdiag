package rule

import (
	"fmt"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// ObjIndexDrill judges only the resolved target, never unrelated indexes.
func ObjIndexDrill(target string, list facts.ObjIndexes, detail facts.ObjIndexDetail) Result {
	var fs []Finding
	unknown := list.Status != facts.StatusOK || detail.Status != facts.StatusOK
	if detail.Status != facts.StatusOK {
		return Result{Verdict: verdictOf(fs, true)}
	}
	if len(detail.Candidates) > 1 {
		names := make([]string, 0, len(detail.Candidates))
		for _, c := range detail.Candidates {
			names = append(names, fmt.Sprintf("%s.%s (%s.%s, oid=%d)", c.Schema, c.Name, c.TableSchema, c.TableName, c.OID))
		}
		fs = append(fs, Finding{ID: "obj.index_ambiguous", Level: LevelOK, Symptom: fmt.Sprintf("index %q is ambiguous: %s; specify <schema>.<name>", target, strings.Join(names, "; ")), Evidence: []Evidence{{ProbeID: facts.ObjIndexesID, Fields: map[string]any{"candidates": names}}}})
		return Result{Verdict: verdictOf(fs, true), Findings: fs}
	}
	if len(detail.Rows) == 0 {
		if list.Status == facts.StatusOK {
			fs = append(fs, Finding{ID: "obj.index_not_found", Level: LevelOK, Symptom: fmt.Sprintf("no index matching %q in the searched schema scope", target), Evidence: []Evidence{{ProbeID: facts.ObjIndexDetailID, Fields: map[string]any{"target": target}}}})
		}
		return Result{Verdict: verdictOf(fs, true), Findings: fs}
	}
	for _, row := range detail.Rows {
		if !row.IsValid || !row.IsReady || !row.IsLive {
			fs = append(fs, Finding{ID: "obj.index_invalid", Level: LevelWARN, Symptom: fmt.Sprintf("index %s is invalid, not ready or not live (valid=%t, ready=%t, live=%t)", qualified(row.Schema, row.Name), row.IsValid, row.IsReady, row.IsLive), Evidence: []Evidence{{ProbeID: facts.ObjIndexDetailID, Fields: map[string]any{"oid": row.OID, "schema": row.Schema, "name": row.Name, "is_valid": row.IsValid, "is_ready": row.IsReady, "is_live": row.IsLive}}}})
		}
	}
	if detail.ExactPartial {
		unknown = true
		fields := map[string]any{"exact_partial": true, "reason": detail.ExactError}
		if len(detail.Rows) > 0 {
			fields["oid"] = detail.Rows[0].OID
		}
		fs = append(fs, Finding{ID: "obj.index_exact_partial", Level: LevelOK, Symptom: "exact index size unavailable: " + detail.ExactError, Evidence: []Evidence{{ProbeID: facts.ObjIndexDetailID, Fields: fields}}})
	}
	if detail.DefError != "" {
		unknown = true
		fs = append(fs, Finding{ID: "obj.index_definition_unavailable", Level: LevelOK, Symptom: "index definition unavailable: " + detail.DefError})
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}
