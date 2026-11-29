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
	return objDisplay(t.Status, t.Partial, t.SkippedReason)
}

func ObjIndexes(i facts.ObjIndexes) Result {
	return objDisplay(i.Status, i.Partial, i.SkippedReason)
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
