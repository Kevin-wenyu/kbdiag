package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func leafSize(n int64, partial bool) string {
	if partial {
		return "unknown"
	}
	return size(float64(n))
}

func partitionKey(n *rule.PartitionNode) string {
	if n.Role == "leaf" {
		return "-"
	}
	return n.Strategy + " (" + strings.Join(n.Keys, ", ") + ")"
}

func (r *Report) SetPartitions(v rule.PartitionView, o facts.PartitionOptions, b facts.PartitionBounds) {
	r.constitution = func(r *Report, w io.Writer) error {
		width := termWidth(w)
		if err := writeConstitutionHeader(w, r, "object partition", width, r.missingProbes()); err != nil {
			return err
		}
		p := r.Data[facts.PartitionSummaryID]
		if p.Status != facts.StatusOK {
			return nil
		}
		if err := viewSection(w, "PARTITION SUMMARY"); err != nil {
			return err
		}
		scope := "non-system"
		if o.AllSchemas {
			scope = "all"
		} else if len(o.Schemas) > 0 {
			scope = strings.Join(o.Schemas, ", ")
		}
		if err := writeViewKV(w, []viewKVItem{
			{"Counts", fmt.Sprintf("roots=%d  branches=%d  leaves=%d", v.TotalRoots, v.TotalBranches, v.TotalLeaves)},
			{"Scope", scope + "  descendants=all schemas"},
			{"Estimate", "Leaf heap estimates only (relpages). Parent/branch pages, indexes and TOAST excluded."},
		}); err != nil {
			return err
		}
		if v.Reason != "" {
			if err := sessionLine(w, "  Incomplete: "+v.Reason); err != nil {
				return err
			}
		}
		if len(v.Roots) == 0 {
			if err := sessionLine(w, "  no matching partitioned tables"); err != nil {
				return err
			}
		}
		for i, n := range v.Roots {
			if i >= len(p.Rows) {
				break
			}
			if err := sessionLine(w, fmt.Sprintf("  %s.%s [%s] %s", n.Schema, n.Name, n.Role, partitionKey(n))); err != nil {
				return err
			}
			line := fmt.Sprintf("depth=%d direct=%d level2=%d branches=%d leaves=%d default=%t cross_schema=%t", n.Depth, len(n.Children), n.Second, n.Branches, n.Leaves, n.HasDefault, n.Cross)
			if n.OutOfScopeLeaves > 0 {
				line += fmt.Sprintf(" out_of_scope_leaves=%d", n.OutOfScopeLeaves)
			}
			if err := sessionLine(w, "    "+line); err != nil {
				return err
			}
			inScopeText := leafSize(n.Scoped, n.Partial)
			if n.ScopeGap {
				inScopeText += " (incomplete: leaves outside scope)"
			}
			if err := sessionLine(w, fmt.Sprintf("    tree=%s  in_scope=%s", leafSize(n.Total, n.Partial), inScopeText)); err != nil {
				return err
			}
		}
		writeTruncated(w, p.Truncated)
		if o.Tree || o.Bounds {
			if err := viewSection(w, "PARTITION TREE"); err != nil {
				return err
			}
			baseLevel := 0
			if len(v.Roots) > 0 {
				baseLevel = v.Roots[0].Level
			}
			for i, n := range v.Nodes {
				if i >= len(r.Data[facts.PartitionNodesID].Rows) {
					break
				}
				detail := partitionKey(n)
				if n.Role == "leaf" {
					detail = leafSize(n.Total, n.Partial)
				} else {
					detail += fmt.Sprintf(" direct=%d level2=%d branches=%d leaves=%d", len(n.Children), n.Second, n.Branches, n.Leaves)
				}
				if o.Bounds && n.Parent != 0 {
					if val, ok := b.Values[n.OID]; ok {
						detail += "  " + val
					} else {
						detail += "  bound=unknown"
					}
				}
				indent := strings.Repeat("  ", min(12, max(0, n.Level-baseLevel)))
				if err := sessionLine(w, "  "+indent+fmt.Sprintf("%s.%s [%s] %s", n.Schema, n.Name, n.Role, detail)); err != nil {
					return err
				}
			}
			writeTruncated(w, r.Data[facts.PartitionNodesID].Truncated)
		}
		if o.Target != "" || o.GroupBy == "schema" {
			if err := viewSection(w, "CAPACITY BY LEAF SCHEMA"); err != nil {
				return err
			}
			if len(v.Distribution) == 0 {
				if err := sessionLine(w, "  no leaf partitions"); err != nil {
					return err
				}
			}
			for i, g := range v.Distribution {
				if i >= len(r.Data[facts.PartitionSchemasID].Rows) {
					break
				}
				note := ""
				if g.OutOfScope {
					note = "  (outside scope)"
				}
				if err := sessionLine(w, fmt.Sprintf("  %s  leaves=%d  heap=%s%s", g.Schema, g.Leaves, leafSize(g.Bytes, g.Partial), note)); err != nil {
					return err
				}
			}
			writeTruncated(w, r.Data[facts.PartitionSchemasID].Truncated)
		}

		dbArg := r.viewDBArg()
		var next []string
		if v.ScopeGap || v.OrphanedInScope > 0 {
			cmd := "kbdiag object partition" + dbArg + " --all-schemas"
			if o.Target != "" && len(v.Roots) > 0 && !v.Roots[0].Hidden {
				if target := tableTarget(v.Roots[0].Schema, v.Roots[0].Name); target != "" {
					if o.Tree {
						cmd += " --tree"
					}
					if o.Bounds {
						cmd += " --bounds"
					}
					cmd += " " + target
				}
			}
			next = append(next, cmd)
		}
		if !o.Tree && len(v.Roots) > 0 {
			n := v.Roots[0]
			if target := tableTarget(n.Schema, n.Name); target != "" && !n.Hidden {
				if scope, ok := scopeArgs(o.Schemas, o.AllSchemas, func(s string) bool { return s != "" && escapeControl(s) == s }); ok {
					next = append(next, "kbdiag object partition"+dbArg+scope+" --tree --bounds "+target)
				}
			}
		}
		return writeConstitutionNext(w, r, next, width, 4)
	}
}
