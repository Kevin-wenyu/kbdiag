package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func partitionBytes(partial bool, n int64) any {
	if partial {
		return nil
	}
	return n
}

func Partition(c facts.Context, catalog facts.Partitions, o facts.PartitionOptions, loadBounds func(map[uint32]uint32) facts.PartitionBounds) *report.Report {
	if invalid := objValidated(o.Schemas, o.AllSchemas); invalid != nil {
		rep := report.New("obj.partition", c, *invalid)
		rep.SetPartitions(rule.PartitionView{Reason: invalid.Findings[0].Symptom}, o, facts.PartitionBounds{Status: facts.StatusNotApplicable})
		return rep
	}
	v := rule.PartitionForest(catalog.Rows, o)
	st, reason := catalog.Status, catalog.Reason
	if st == facts.StatusOK && v.Reason != "" && len(v.Roots) == 0 && o.Target != "" {
		st, reason = facts.StatusSkipped, v.Reason
	}
	b := facts.PartitionBounds{Status: facts.StatusNotApplicable}
	if o.Bounds && st == facts.StatusOK {
		parents := map[uint32]uint32{}
		for i, n := range v.Nodes {
			if o.Limit > 0 && i >= o.Limit {
				break
			}
			if n.Parent != 0 && !n.Hidden {
				parents[n.OID] = n.Parent
			}
		}
		if len(parents) > 0 {
			b = loadBounds(parents)
		} else {
			b.Status = facts.StatusOK
		}
	}
	r := report.New("obj.partition", c, rule.Display(v.Reason != "", st, b.Status))
	if v.Hidden > 0 {
		r.AddRedacted([]facts.Redaction{{
			ProbeID:      facts.PartitionSummaryID,
			Field:        "estimated_heap_bytes",
			Reason:       facts.ReasonInsufficientPrivilege,
			RowsAffected: v.Hidden,
		}})
	}
	cols := []string{
		"oid", "parent_oid", "schema", "name", "role", "level", "strategy", "keys",
		"default_oid", "has_default", "depth", "direct", "second", "branches",
		"leaves", "out_of_scope_leaves", "cross_schema", "estimated_heap_bytes", "scope_heap_bytes",
	}
	row := func(n *rule.PartitionNode) []any {
		return []any{
			n.OID, n.Parent, n.Schema, n.Name, n.Role, n.Level, n.Strategy, n.Keys,
			n.DefaultOID, n.HasDefault, n.Depth, len(n.Children), n.Second, n.Branches,
			n.Leaves, n.OutOfScopeLeaves, n.Cross,
			partitionBytes(n.Partial, n.Total),
			partitionBytes(n.Partial || n.ScopeGap, n.Scoped),
		}
	}
	var summary, nodes, groups, bounds [][]any
	for _, n := range v.Roots {
		summary = append(summary, row(n))
	}
	r.AddProbe(facts.PartitionSummaryID, st, reason, cols, summary, o.Limit)
	r.SetProbeMeta(facts.PartitionSummaryID, map[string]any{
		"root_count":        v.TotalRoots,
		"branch_count":      v.TotalBranches,
		"leaf_count":        v.TotalLeaves,
		"scope_schemas":     append([]string{}, o.Schemas...),
		"all_schemas":       o.AllSchemas,
		"descendants":       "all schemas",
		"size_method":       "leaf relpages x block_size",
		"incomplete_reason": v.Reason,
		"orphaned_in_scope": v.OrphanedInScope,
	})
	if o.Tree || o.Bounds {
		for _, n := range v.Nodes {
			nodes = append(nodes, row(n))
			if text, ok := b.Values[n.OID]; ok {
				bounds = append(bounds, []any{n.OID, text})
			}
		}
		r.AddProbe(facts.PartitionNodesID, st, reason, cols, nodes, o.Limit)
		if o.Bounds && st == facts.StatusOK {
			r.AddProbe(facts.PartitionBoundsID, b.Status, b.Reason, []string{"oid", "bound"}, bounds, 0)
			if b.Status != facts.StatusOK && len(bounds) > 0 {
				recovered := make([]map[string]any, 0, len(bounds))
				for _, br := range bounds {
					recovered = append(recovered, map[string]any{
						"oid":   br[0],
						"bound": br[1],
					})
				}
				r.SetProbeMeta(facts.PartitionBoundsID, map[string]any{
					"partial":        true,
					"recovered_rows": recovered,
				})
			}
		}
	}
	if o.Target != "" || o.GroupBy == "schema" {
		for _, g := range v.Distribution {
			groups = append(groups, []any{g.Schema, g.Leaves, partitionBytes(g.Partial, g.Bytes), g.OutOfScope})
		}
		r.AddProbe(facts.PartitionSchemasID, st, reason, []string{"schema", "leaves", "estimated_heap_bytes", "out_of_scope"}, groups, o.Limit)
	}
	r.SetPartitions(v, o, b)
	return r
}
