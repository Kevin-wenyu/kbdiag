package rule

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type PartitionNode struct {
	facts.Partition
	Children                                               []*PartitionNode
	Role                                                   string
	Level, Depth, Branches, Second, Leaves                 int
	ScopedLeaves, OutOfScopeLeaves                         int
	Total, Scoped                                          int64
	HasDefault, Cross, Partial, ScopeGap, KeyUnknown       bool
}

type LeafCapacity struct {
	Schema     string
	Leaves     int
	Bytes      int64
	Partial    bool
	OutOfScope bool
}

type PartitionView struct {
	Roots, Nodes                          []*PartitionNode
	Distribution                          []LeafCapacity
	Reason                                string
	Hidden                                int
	TotalRoots, TotalBranches, TotalLeaves int
	ScopeGap                              bool
	OrphanedInScope                       int
}

func PartitionInScope(s string, o facts.PartitionOptions) bool {
	if o.AllSchemas {
		return true
	}
	if len(o.Schemas) > 0 {
		return slices.Contains(o.Schemas, s)
	}
	return !slices.Contains(facts.DefaultObjExcludedSchemas, s) && !strings.HasPrefix(s, "pg_temp") && !strings.HasPrefix(s, "pg_toast_temp")
}

// Link the complete catalog before choosing a scope. A selected parent always
// retains full descendant topology so cross-schema gaps are surfaced and
// degraded to UNKNOWN rather than silently omitted. Only physical leaves
// contribute capacity (root/branch relpages are never added).
func PartitionForest(rows []facts.Partition, o facts.PartitionOptions) PartitionView {
	var v PartitionView
	byID := make(map[uint32]*PartitionNode, len(rows))
	for _, row := range rows {
		if byID[row.OID] != nil {
			return PartitionView{Reason: "duplicate partition edge"}
		}
		byID[row.OID] = &PartitionNode{Partition: row, Role: "leaf"}
	}
	var queue []*PartitionNode
	for _, row := range rows {
		n := byID[row.OID]
		if n.Kind == "p" {
			n.Role = "branch"
		}
		if n.Parent != 0 {
			p := byID[n.Parent]
			if p == nil || p.Kind != "p" {
				return PartitionView{Reason: "incomplete partition topology: missing parent"}
			}
			p.Children = append(p.Children, n)
		} else {
			if n.Kind != "p" {
				return PartitionView{Reason: "orphan partition leaf"}
			}
			n.Role = "root"
			queue = append(queue, n)
		}
	}
	// Breadth first, then reverse for a non-recursive bottom-up reduction.
	for j := 0; j < len(queue); j++ {
		n := queue[j]
		for _, child := range n.Children {
			child.Level = n.Level + 1
		}
		queue = append(queue, n.Children...)
	}
	if len(queue) != len(rows) {
		return PartitionView{Reason: "cycle in partition topology"}
	}
	for i := len(queue) - 1; i >= 0; i-- {
		n := queue[i]
		n.Partial = n.Hidden
		if n.Kind != "p" {
			n.Leaves = 1
			inScope := PartitionInScope(n.Schema, o)
			if inScope {
				n.ScopedLeaves = 1
			} else {
				n.OutOfScopeLeaves = 1
				n.ScopeGap = true
			}
			if n.Bytes < 0 || n.Hidden {
				n.Partial = true
				continue
			}
			n.Total = n.Bytes
			if inScope {
				n.Scoped = n.Bytes
			}
			continue
		}
		// Expression keys (<expression>) are gracefully annotated; only an
		// unrecognized strategy ("-") makes partition metadata incomplete.
		n.KeyUnknown = n.Strategy == "-"
		if n.DefaultOID != 0 {
			d := byID[n.DefaultOID]
			if d == nil || d.Parent != n.OID {
				return PartitionView{Reason: "missing DEFAULT partition edge"}
			}
			n.HasDefault = true
		}
		for _, c := range n.Children {
			n.Total += c.Total
			n.Scoped += c.Scoped
			n.Leaves += c.Leaves
			n.ScopedLeaves += c.ScopedLeaves
			n.OutOfScopeLeaves += c.OutOfScopeLeaves
			n.Second += len(c.Children)
			n.Branches += c.Branches
			if c.Kind == "p" {
				n.Branches++
			}
			n.Depth = max(n.Depth, c.Depth+1)
			n.Cross = n.Cross || c.Cross || n.Schema != c.Schema
			n.HasDefault = n.HasDefault || c.HasDefault
			n.Partial = n.Partial || c.Partial
			n.ScopeGap = n.ScopeGap || c.ScopeGap
			n.KeyUnknown = n.KeyUnknown || c.KeyUnknown
		}
	}
	selectedRootIDs := make(map[uint32]bool)
	for _, n := range queue {
		if !PartitionInScope(n.Schema, o) {
			continue
		}
		if o.Target == "" && n.Role != "root" || o.Target != "" && !facts.MatchSQLTarget(n.Schema, n.Name, o.Target) {
			continue
		}
		v.Roots = append(v.Roots, n)
		selectedRootIDs[n.OID] = true
	}
	if o.Target != "" && len(v.Roots) != 1 {
		return PartitionView{Reason: "target absent, outside scope or ambiguous; qualify a partition relation by schema"}
	}
	slices.SortStableFunc(v.Roots, func(a, b *PartitionNode) int {
		if o.By == "size" {
			if a.Partial != b.Partial {
				if a.Partial {
					return 1
				}
				return -1
			}
			if c := cmp.Compare(b.Total, a.Total); c != 0 {
				return c
			}
		} else {
			if c := cmp.Compare(b.Leaves, a.Leaves); c != 0 {
				return c
			}
		}
		if c := strings.Compare(a.Schema, b.Schema); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	groups := map[string]LeafCapacity{}
	visited := make(map[uint32]bool)
	stack := slices.Clone(v.Roots)
	slices.Reverse(stack)
	for len(stack) > 0 {
		last := len(stack) - 1
		n := stack[last]
		stack = stack[:last]
		visited[n.OID] = true
		switch n.Role {
		case "root":
			v.TotalRoots++
		case "branch":
			v.TotalBranches++
		case "leaf":
			v.TotalLeaves++
		}
		if n.Hidden {
			v.Hidden++
		}
		if n.Partial {
			v.Reason = "some descendants are inaccessible or lack local page estimates"
		}
		if n.ScopeGap {
			v.ScopeGap = true
		}
		if n.KeyUnknown {
			v.Reason = "partition strategy unavailable"
		}
		if o.Tree || o.Bounds {
			v.Nodes = append(v.Nodes, n)
		}
		if n.Role == "leaf" && (o.Target != "" || o.GroupBy == "schema") {
			g := groups[n.Schema]
			g.Schema = n.Schema
			g.Leaves++
			g.Bytes += n.Total
			g.Partial = g.Partial || n.Partial
			g.OutOfScope = !PartitionInScope(n.Schema, o)
			groups[n.Schema] = g
		}
		for j := len(n.Children) - 1; j >= 0; j-- {
			stack = append(stack, n.Children[j])
		}
	}
	if o.Target == "" {
		for _, n := range queue {
			if !visited[n.OID] && n.Role != "root" && PartitionInScope(n.Schema, o) {
				v.OrphanedInScope++
			}
		}
	}
	if v.Reason == "" {
		if v.ScopeGap {
			v.Reason = "some partition leaves lie outside the selected schema scope; rerun with --all-schemas for complete totals"
		} else if v.OrphanedInScope > 0 {
			v.Reason = "some partitions in selected schema belong to parent tables outside scope; rerun with --all-schemas"
		}
	}
	for _, g := range groups {
		v.Distribution = append(v.Distribution, g)
	}
	slices.SortFunc(v.Distribution, func(a, b LeafCapacity) int { return strings.Compare(a.Schema, b.Schema) })
	return v
}
