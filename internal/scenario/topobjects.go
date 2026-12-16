package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type TopObjectsOptions struct{ Limit int }

// TopObjects only shows; --limit narrows both lists.
func TopObjects(c facts.Context, t facts.ObjectTables, i facts.ObjectIndexes, o TopObjectsOptions) *report.Report {
	rep := report.New("top-objects", c, rule.Display(t.Missing+i.Missing > 0, t.Status, i.Status))
	rep.AddProbe(facts.ObjectTablesID, t.Status, t.Reason, facts.ObjectTableColumns, rows(t.Rows), o.Limit)
	rep.AddProbe(facts.ObjectIndexesID, i.Status, i.Reason, facts.ObjectIndexColumns, rows(i.Rows), o.Limit)
	if (t.Exact || t.Missing > 0) && t.Status == facts.StatusOK {
		rep.SetProbeMeta(facts.ObjectTablesID, map[string]any{"candidates": len(t.Rows) + t.Missing, "missing": t.Missing, "exact": t.Exact})
	}
	if (i.Exact || i.Missing > 0) && i.Status == facts.StatusOK {
		rep.SetProbeMeta(facts.ObjectIndexesID, map[string]any{"candidates": len(i.Rows) + i.Missing, "missing": i.Missing, "exact": i.Exact})
	}
	rep.SetTopObjects()
	return rep
}
