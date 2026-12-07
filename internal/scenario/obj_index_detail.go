package scenario

import (
	"context"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/jackc/pgx/v5"
)

// CollectObjIndexDetail resolves the full schema scope before measuring one index.
func CollectObjIndexDetail(ctx context.Context, x *pgx.Conn, target string, o facts.ObjIndexesOptions) (facts.ObjIndexes, facts.ObjIndexDetail) {
	return collectObjIndexDetail(ctx, target, o,
		func(o facts.ObjIndexesOptions) facts.ObjIndexes { return probe.ObjIndexes(ctx, x, o) },
		func(oid uint32, exact bool) facts.ObjIndexDetail {
			return probe.ObjIndexDetailByOID(ctx, x, oid, exact)
		})
}

func collectObjIndexDetail(ctx context.Context, target string, o facts.ObjIndexesOptions, indexes func(facts.ObjIndexesOptions) facts.ObjIndexes, detail func(uint32, bool) facts.ObjIndexDetail) (facts.ObjIndexes, facts.ObjIndexDetail) {
	d := facts.ObjIndexDetail{Status: facts.StatusOK, Target: target, Exact: o.Exact, Rows: []facts.ObjIndexDetailRow{}}
	if err := ValidateObjOptions(o.Schemas, o.AllSchemas); err != nil {
		d.Status, d.Reason = facts.StatusSkipped, err.Error()
		return facts.ObjIndexes{Status: d.Status, Reason: d.Reason}, d
	}
	if err := ctx.Err(); err != nil {
		d.Status, d.Reason = facts.StatusSkipped, err.Error()
		return facts.ObjIndexes{Status: d.Status, Reason: d.Reason}, d
	}
	scope := o
	scope.Exact, scope.Limit, scope.Unused, scope.Invalid, scope.Target = false, 0, false, false, target
	list := indexes(scope)
	if list.Status != facts.StatusOK {
		d.Status, d.Reason = list.Status, list.Reason
		return list, d
	}
	matches := make([]facts.ObjIndex, 0)
	for _, row := range list.Rows {
		if facts.MatchSQLTarget(row.Schema, row.Name, target) {
			matches = append(matches, row)
		}
	}
	list.Rows = matches
	d.Standby = list.Standby
	d.Candidates = matches
	if len(matches) != 1 {
		return list, d
	}
	if err := ctx.Err(); err != nil {
		d.Status, d.Reason = facts.StatusSkipped, err.Error()
		return list, d
	}
	d = detail(matches[0].OID, o.Exact)
	d.Target, d.Candidates = target, matches
	list.Exact = o.Exact
	if d.Status == facts.StatusOK && len(d.Rows) == 1 {
		v := d.Rows[0]
		list.Rows[0].ExactBytes, list.Rows[0].IdxScan = v.ExactBytes, v.IdxScan
		list.Rows[0].IsValid, list.Rows[0].IsReady, list.Rows[0].IsLive = v.IsValid, v.IsReady, v.IsLive
		list.Rows[0].StatsReset = v.StatsReset
		list.Standby = d.Standby
		if o.Exact && v.ExactBytes != nil {
			list.ExactComputed = 1
		}
	}
	if d.ExactPartial {
		list.Partial, list.SkippedCount, list.SkippedReason = true, 1, d.ExactError
	}
	return list, d
}

func ObjIndexDetail(c facts.Context, target string, list facts.ObjIndexes, detail facts.ObjIndexDetail) *report.Report {
	detail.Target = target
	rep := report.New("obj.indexes", c, rule.ObjIndexDrill(target, list, detail))
	rep.AddProbe(facts.ObjIndexesID, list.Status, list.Reason, facts.ObjIndexColumns, rows(list.Rows), 0)
	rep.AddProbe(facts.ObjIndexDetailID, detail.Status, detail.Reason, facts.ObjIndexDetailColumns, rows(detail.Rows), 0)
	rep.SetObjIndexDetail(detail)
	return rep
}
