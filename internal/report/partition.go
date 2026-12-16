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
	r.layout = func(r *Report, w io.Writer) error {
		h := newDiagnosticWriter(w)
		h.section("PARTITION SUMMARY", "")
		p := r.Data[facts.PartitionSummaryID]
		if p.Status != facts.StatusOK {
			writeNotOK(w, facts.PartitionSummaryID, p)
			return h.err
		}
		scope := "non-system"
		if o.AllSchemas {
			scope = "all"
		} else if len(o.Schemas) > 0 {
			scope = strings.Join(o.Schemas, ", ")
		}
		h.line("", fmt.Sprintf("roots=%d  branches=%d  leaves=%d  scope=%s  descendants=all schemas", v.TotalRoots, v.TotalBranches, v.TotalLeaves, scope))
		h.line("", "Leaf heap estimates only (relpages). Parent/branch pages, indexes and TOAST excluded.")
		if v.Reason != "" {
			h.line("", "Incomplete: "+v.Reason)
		}
		if len(v.Roots) == 0 {
			h.line("", "no matching partitioned tables")
		}
		for i, n := range v.Roots {
			if i >= len(p.Rows) {
				break
			}
			h.line("", fmt.Sprintf("%s.%s [%s] %s", n.Schema, n.Name, n.Role, partitionKey(n)))
			line := fmt.Sprintf("depth=%d direct=%d level2=%d branches=%d leaves=%d default=%t cross_schema=%t", n.Depth, len(n.Children), n.Second, n.Branches, n.Leaves, n.HasDefault, n.Cross)
			if n.OutOfScopeLeaves > 0 {
				line += fmt.Sprintf(" out_of_scope_leaves=%d", n.OutOfScopeLeaves)
			}
			h.line("  ", line)
			inScopeText := leafSize(n.Scoped, n.Partial)
			if n.ScopeGap {
				inScopeText += " (incomplete: leaves outside scope)"
			}
			h.line("  ", fmt.Sprintf("tree=%s  in_scope=%s", leafSize(n.Total, n.Partial), inScopeText))
		}
		writeTruncated(w, p.Truncated)
		if o.Tree || o.Bounds {
			h.section("PARTITION TREE", "")
			if o.Bounds && b.Status != facts.StatusOK {
				writeNotOK(w, facts.PartitionBoundsID, r.Data[facts.PartitionBoundsID])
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
				h.line("", indent+fmt.Sprintf("%s.%s [%s] %s", n.Schema, n.Name, n.Role, detail))
			}
			writeTruncated(w, r.Data[facts.PartitionNodesID].Truncated)
		}
		if o.Target != "" || o.GroupBy == "schema" {
			h.section("CAPACITY BY LEAF SCHEMA", "")
			if len(v.Distribution) == 0 {
				h.line("", "no leaf partitions")
			}
			for i, g := range v.Distribution {
				if i >= len(r.Data[facts.PartitionSchemasID].Rows) {
					break
				}
				note := ""
				if g.OutOfScope {
					note = "  (outside scope)"
				}
				h.line("", fmt.Sprintf("%s  leaves=%d  heap=%s%s", g.Schema, g.Leaves, leafSize(g.Bytes, g.Partial), note))
			}
			writeTruncated(w, r.Data[facts.PartitionSchemasID].Truncated)
		}
		if h.err != nil {
			return h.err
		}
		dbArg := ""
		if r.targetContext().Endpoint == "" {
			dbArg = dbScopeArg(r.Context.Database)
		}
		var next []nextEntry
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
			next = append(next, nextEntry{Command: cmd, Note: "include cross-schema descendants for complete totals"})
		}
		if !o.Tree && len(v.Roots) > 0 {
			n := v.Roots[0]
			if target := tableTarget(n.Schema, n.Name); target != "" && !n.Hidden {
				next = append(next, nextEntry{Command: "kbdiag object partition" + dbArg + " --tree --bounds " + target, Note: "inspect partition hierarchy and bounds"})
			}
		}
		if len(next) > 0 {
			if err := writeNextSection(w, h.pal, r, next, h.width); err != nil {
				return err
			}
		}
		writeRedacted(w, r.Redacted)
		return nil
	}
}
