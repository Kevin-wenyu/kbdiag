package scenario

import (
	"fmt"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type ObjSummaryOptions = facts.ObjSummaryOptions
type ObjTablesOptions = facts.ObjTablesOptions
type ObjIndexesOptions = facts.ObjIndexesOptions

func ValidateObjOptions(schemas []string, allSchemas bool) error {
	return rule.ValidateObjScope(schemas, allSchemas)
}

func objValidated(oSchemas []string, all bool) *rule.Result {
	if err := ValidateObjOptions(oSchemas, all); err != nil {
		r := rule.Result{Verdict: rule.VerdictUNKNOWN}
		r.Findings = []rule.Finding{{
			ID: "obj.scope.invalid", Level: rule.LevelWARN, Symptom: err.Error(),
		}}
		return &r
	}
	return nil
}

func ObjSummary(c facts.Context, s facts.ObjSummary, o ObjSummaryOptions) *report.Report {
	if invalid := objValidated(o.Schemas, o.AllSchemas); invalid != nil {
		rep := report.New("obj.summary", c, *invalid)
		rep.SetObjSummary(s, o)
		return rep
	}
	r := rule.ObjSummary(s)
	rep := report.New("obj.summary", c, r)
	rep.AddProbe(facts.ObjSummaryID, s.Status, s.Reason, facts.ObjSummaryColumns, rows(s.Rows), 0)
	if s.Status == facts.StatusOK {
		empty := make([]string, len(s.EmptySchemas))
		copy(empty, s.EmptySchemas)
		sort.Strings(empty)
		rep.SetProbeMeta(facts.ObjSummaryID, map[string]any{"empty_schemas": empty})
	}
	rep.SetObjSummary(s, o)
	return rep
}

func ObjTables(c facts.Context, t facts.ObjTables, o ObjTablesOptions) *report.Report {
	if invalid := objValidated(o.Schemas, o.AllSchemas); invalid != nil {
		rep := report.New("obj.tables", c, *invalid)
		rep.SetObjTables(t, o)
		return rep
	}
	rowsOut := append([]facts.ObjTable(nil), t.Rows...)
	switch o.By {
	case "rows":
		sort.SliceStable(rowsOut, func(i, j int) bool {
			if rowsOut[i].EstimatedRows == rowsOut[j].EstimatedRows {
				return rowsOut[i].Schema+"."+rowsOut[i].Name < rowsOut[j].Schema+"."+rowsOut[j].Name
			}
			return rowsOut[i].EstimatedRows > rowsOut[j].EstimatedRows
		})
	case "dead":
		sort.SliceStable(rowsOut, func(i, j int) bool {
			ai := int64Value(rowsOut[i].DeadTuples)
			aj := int64Value(rowsOut[j].DeadTuples)
			if ai == aj {
				return rowsOut[i].Schema+"."+rowsOut[i].Name < rowsOut[j].Schema+"."+rowsOut[j].Name
			}
			return ai > aj
		})
	case "seq_scan":
		sort.SliceStable(rowsOut, func(i, j int) bool {
			ai := int64Value(rowsOut[i].SeqScan)
			aj := int64Value(rowsOut[j].SeqScan)
			if ai == aj {
				return rowsOut[i].Schema+"."+rowsOut[i].Name < rowsOut[j].Schema+"."+rowsOut[j].Name
			}
			return ai > aj
		})
	default:
		sort.SliceStable(rowsOut, func(i, j int) bool {
			if rowsOut[i].SubtreeBytes == rowsOut[j].SubtreeBytes {
				return rowsOut[i].Schema+"."+rowsOut[i].Name < rowsOut[j].Schema+"."+rowsOut[j].Name
			}
			return rowsOut[i].SubtreeBytes > rowsOut[j].SubtreeBytes
		})
	}
	filtered := rowsOut[:0]
	for _, v := range rowsOut {
		if o.Partitioned && v.Relkind != "p" && v.PartitionRole != "leaf" {
			continue
		}
		filtered = append(filtered, v)
	}
	t.Rows = filtered
	r := rule.ObjTables(t)
	rep := report.New("obj.tables", c, r)
	rep.AddProbe(facts.ObjTablesID, t.Status, t.Reason, facts.ObjTableColumns, rows(t.Rows), o.Limit)
	rep.SetObjTables(t, o)
	return rep
}

func ObjIndexes(c facts.Context, i facts.ObjIndexes, o ObjIndexesOptions) *report.Report {
	if invalid := objValidated(o.Schemas, o.AllSchemas); invalid != nil {
		rep := report.New("obj.indexes", c, *invalid)
		rep.SetObjIndexes(i, o)
		return rep
	}
	rowsOut := append([]facts.ObjIndex(nil), i.Rows...)
	if o.By == "scans" {
		sort.SliceStable(rowsOut, func(a, b int) bool {
			ai := int64Value(rowsOut[a].IdxScan)
			aj := int64Value(rowsOut[b].IdxScan)
			if ai == aj {
				return rowsOut[a].Schema+"."+rowsOut[a].Name < rowsOut[b].Schema+"."+rowsOut[b].Name
			}
			return ai > aj
		})
	} else {
		sort.SliceStable(rowsOut, func(a, b int) bool {
			if rowsOut[a].EstimatedBytes == rowsOut[b].EstimatedBytes {
				return rowsOut[a].Schema+"."+rowsOut[a].Name < rowsOut[b].Schema+"."+rowsOut[b].Name
			}
			return rowsOut[a].EstimatedBytes > rowsOut[b].EstimatedBytes
		})
	}
	filtered := rowsOut[:0]
	for _, v := range rowsOut {
		if o.Unused {
			if i.Standby {
				continue
			}
			if v.IdxScan == nil || *v.IdxScan != 0 {
				continue
			}
		}
		if o.Invalid && v.IsValid && v.IsReady {
			continue
		}
		filtered = append(filtered, v)
	}
	i.Rows = filtered
	r := rule.ObjIndexes(i)
	if o.Unused && i.Standby {
		r = rule.Result{Verdict: rule.VerdictUNKNOWN, Findings: []rule.Finding{{
			ID: "obj.indexes.unused_standby", Level: rule.LevelWARN,
			Symptom: "unused index statistics are not reliable on a standby",
		}}}
	}
	if o.Target != "" && i.Status == facts.StatusOK && len(i.Rows) == 0 {
		r.Verdict = rule.VerdictUNKNOWN
	}
	rep := report.New("obj.indexes", c, r)
	rep.AddProbe(facts.ObjIndexesID, i.Status, i.Reason, facts.ObjIndexColumns, rows(i.Rows), o.Limit)
	rep.SetObjIndexes(i, o)
	return rep
}

func int64Value(v *int64) int64 {
	if v == nil {
		return -1
	}
	return *v
}

func ValidateObjBy(by string, allowed ...string) error {
	for _, x := range allowed {
		if by == "" || by == x {
			return nil
		}
	}
	return fmt.Errorf("--by must be one of: %v", allowed)
}
