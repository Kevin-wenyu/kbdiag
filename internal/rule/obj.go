package rule

import (
	"fmt"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func ValidateObjScope(schemas []string, allSchemas bool) error {
	if allSchemas && len(schemas) > 0 {
		return fmt.Errorf("--schema and --all-schemas are mutually exclusive")
	}
	for _, s := range schemas {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("--schema requires a non-empty SQL identifier")
		}
	}
	return nil
}

func ObjSummary(s facts.ObjSummary) Result {
	return objDisplay(s.Status, s.Partial, s.SkippedReason)
}

func ObjTables(t facts.ObjTables) Result {
	r := objDisplay(t.Status, t.Partial, t.SkippedReason)
	missing := 0
	for _, v := range t.Rows {
		if v.Incomplete {
			missing++
		}
	}
	if missing > 0 {
		r.Verdict = VerdictUNKNOWN
		r.Findings = append(r.Findings, Finding{ID: "obj.subtree.incomplete", Level: LevelWARN,
			Symptom:  fmt.Sprintf("%d incomplete subtrees: estimates cover selected schemas only", missing),
			Evidence: []Evidence{{ProbeID: facts.ObjTablesID, Fields: map[string]any{"incomplete_subtrees": missing}}}})
	}
	return r
}

func ObjIndexes(i facts.ObjIndexes) Result {
	r := objDisplay(i.Status, i.Partial, i.SkippedReason)
	if i.Status != facts.StatusOK {
		return r
	}
	var fs []Finding
	for _, idx := range i.Rows {
		if idx.IsValid && idx.IsReady {
			continue
		}
		fs = append(fs, Finding{
			ID: "obj.index_invalid", Level: LevelWARN,
			Symptom: fmt.Sprintf("index %s is invalid or not ready (valid=%t, ready=%t)", qualified(idx.Schema, idx.Name), idx.IsValid, idx.IsReady),
			Evidence: []Evidence{{ProbeID: facts.ObjIndexesID, Fields: map[string]any{
				"oid": idx.OID, "schema": idx.Schema, "name": idx.Name, "is_valid": idx.IsValid, "is_ready": idx.IsReady,
			}}},
		})
	}
	if len(fs) > 0 {
		r.Findings = append(r.Findings, fs...)
		r.Verdict = VerdictWARN
	}
	return r
}

func objDisplay(st facts.Status, partial bool, reason string) Result {
	switch st {
	case facts.StatusOK:
		if partial {
			return Result{Verdict: VerdictUNKNOWN, Findings: []Finding{{
				ID: "obj.exact.partial", Level: LevelWARN,
				Symptom:  reason,
				Evidence: []Evidence{{ProbeID: "obj.exact", Fields: map[string]any{"partial": true}}},
			}}}
		}
		return Result{Verdict: VerdictOK}
	case facts.StatusNotApplicable:
		return Result{Verdict: VerdictOK}
	default:
		return Result{Verdict: VerdictUNKNOWN}
	}
}
