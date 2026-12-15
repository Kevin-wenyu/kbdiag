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
	// Exact probes already selected and ranked these rows before spending the budget.
	if !t.Exact {
		t.Rows = o.SelectTables(append([]facts.ObjTable(nil), t.Rows...))
	}
	r := rule.ObjTables(t)
	rep := report.New("obj.tables", c, r)
	rep.AddProbe(facts.ObjTablesID, t.Status, t.Reason, facts.ObjTableColumns, rows(t.Rows), o.Limit)
	if t.Status == facts.StatusOK {
		incomplete := 0
		visible := make([]uint32, 0)
		for j, v := range t.Rows {
			if v.Incomplete {
				incomplete++
				if o.Limit <= 0 || j < o.Limit {
					visible = append(visible, v.OID)
				}
			}
		}
		rep.SetProbeMeta(facts.ObjTablesID, map[string]any{
			"subtree_scope": "selected_schemas", "subtree_basis": "catalog_table_pages",
			"schemas": append([]string{}, o.Schemas...), "all_schemas": o.AllSchemas,
			"incomplete_subtrees": incomplete, "visible_incomplete_oids": visible,
		})
	}
	rep.SetObjTables(t, o)
	return rep
}

func ObjIndexes(c facts.Context, i facts.ObjIndexes, o ObjIndexesOptions) *report.Report {
	if invalid := objValidated(o.Schemas, o.AllSchemas); invalid != nil {
		rep := report.New("obj.indexes", c, *invalid)
		rep.SetObjIndexes(i, o)
		return rep
	}
	// Exact probes already selected and ranked these rows before spending the budget.
	if !i.Exact {
		i.Rows = o.SelectIndexes(append([]facts.ObjIndex(nil), i.Rows...), i.Standby)
	}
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

func ValidateObjBy(by string, allowed ...string) error {
	for _, x := range allowed {
		if by == "" || by == x {
			return nil
		}
	}
	return fmt.Errorf("--by must be one of: %v", allowed)
}
