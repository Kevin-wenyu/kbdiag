package rule

import (
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestPartitionForest(t *testing.T) {
	rows := []facts.Partition{
		{OID: 1, Schema: "a", Name: "r", Kind: "p", Strategy: "RANGE", Keys: []string{"trade_day"}, Bytes: 999, DefaultOID: 4},
		{OID: 2, Parent: 1, Schema: "a", Name: "b", Kind: "p", Strategy: "HASH", Keys: []string{"account_id"}, Bytes: 999},
		{OID: 3, Parent: 2, Schema: "b", Name: "l", Kind: "r", Bytes: 5},
		{OID: 4, Parent: 1, Schema: "a", Name: "d", Kind: "r", Bytes: 8},
		{OID: 5, Schema: "b", Name: "other", Kind: "p", Strategy: "LIST", Keys: []string{"region"}},
	}

	// Default non-system scope includes both "a" and "b": zero double-counting,
	// three-tier accounting, no scope gap.
	vAll := PartitionForest(rows, facts.PartitionOptions{})
	if len(vAll.Roots) != 2 || vAll.Reason != "" || vAll.ScopeGap {
		t.Fatalf("unexpected default scope view: %+v", vAll)
	}
	r := vAll.Roots[0]
	if r.Name != "r" || r.Role != "root" || r.Branches != 1 || r.Leaves != 2 || r.Depth != 2 ||
		len(r.Children) != 2 || r.Second != 1 || !r.Cross || !r.HasDefault ||
		r.Total != 13 || r.Scoped != 13 || r.OutOfScopeLeaves != 0 {
		t.Fatalf("unexpected root rollup: %+v", r)
	}
	if vAll.TotalRoots != 2 || vAll.TotalBranches != 1 || vAll.TotalLeaves != 2 {
		t.Fatalf("unexpected tier totals: roots=%d branches=%d leaves=%d", vAll.TotalRoots, vAll.TotalBranches, vAll.TotalLeaves)
	}

	// Scoped to schema "a": leaf "b.l" is outside scope -> MUST flag ScopeGap and degrade Reason.
	o := facts.PartitionOptions{Schemas: []string{"a"}}
	v := PartitionForest(rows, o)
	if len(v.Roots) != 1 || !v.ScopeGap || v.Reason == "" {
		t.Fatalf("expected scope gap degradation for cross-schema leaf, got: %+v", v)
	}
	r = v.Roots[0]
	if r.OutOfScopeLeaves != 1 || !r.ScopeGap || r.Total != 13 || r.Scoped != 8 {
		t.Fatalf("unexpected scoped root: %+v", r)
	}

	// Scoped to schema "b": root "a.r" is outside scope, leaf "b.l" is in scope -> OrphanedInScope > 0.
	vB := PartitionForest(rows, facts.PartitionOptions{Schemas: []string{"b"}})
	if vB.OrphanedInScope != 1 || vB.Reason == "" {
		t.Fatalf("expected orphaned in-scope leaf degradation, got: %+v", vB)
	}

	// Expression partition key is gracefully annotated (no error), unknown strategy degrades.
	exprRows := []facts.Partition{
		{OID: 10, Schema: "a", Name: "expr_root", Kind: "p", Strategy: "RANGE", Keys: []string{"<expression>"}},
		{OID: 11, Parent: 10, Schema: "a", Name: "expr_leaf", Kind: "r", Bytes: 16},
	}
	if ve := PartitionForest(exprRows, facts.PartitionOptions{}); ve.Reason != "" || len(ve.Roots) != 1 {
		t.Fatalf("expression key should not fail verdict: %+v", ve)
	}
	exprRows[0].Strategy = "-"
	if vu := PartitionForest(exprRows, facts.PartitionOptions{}); vu.Reason == "" {
		t.Fatal("unknown strategy must degrade verdict")
	}

	// Hidden branch, unknown/foreign leaf bytes, missing parent, cycle.
	rows[1].Hidden = true
	if PartitionForest(rows, facts.PartitionOptions{AllSchemas: true}).Reason == "" {
		t.Fatal("masked branch must degrade")
	}
	rows[1].Hidden = false
	rows[2].Bytes = -1
	if PartitionForest(rows, facts.PartitionOptions{AllSchemas: true}).Reason == "" {
		t.Fatal("partial bytes must degrade")
	}
	rows[2].Bytes = 5
	rows[1].Parent = 88
	if PartitionForest(rows, facts.PartitionOptions{AllSchemas: true}).Reason == "" {
		t.Fatal("missing parent must degrade")
	}
	rows[1].Parent = 1
	rows[0].Parent = 2
	if PartitionForest(rows, facts.PartitionOptions{AllSchemas: true}).Reason == "" {
		t.Fatal("cycle must degrade")
	}
}
