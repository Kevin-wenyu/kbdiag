package probe

import (
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestObjTableSubtreesIgnoreParentAggregatePages(t *testing.T) {
	root, branch := uint32(1), uint32(2)
	// V9 real capture: ANALYZE stored 32 KiB on the parent while each
	// physical leaf had 16 KiB. A nested parent must obey the same rule.
	rows := []facts.ObjTable{
		{OID: root, Relkind: "p", EstimatedBytes: 32768},
		{OID: branch, Relkind: "p", ParentOID: &root, EstimatedBytes: 32768},
		{OID: 3, Relkind: "r", ParentOID: &branch, EstimatedBytes: 16384},
		{OID: 4, Relkind: "r", ParentOID: &branch, EstimatedBytes: 16384},
		{OID: 5, Relkind: "r", EstimatedBytes: 8192},
	}
	setObjTableSubtrees(rows)
	for i, want := range []int64{32768, 32768, 16384, 16384, 8192} {
		if rows[i].SubtreeBytes != want {
			t.Errorf("OID %d subtree=%d, want %d", rows[i].OID, rows[i].SubtreeBytes, want)
		}
		if rows[i].Relkind == "p" && rows[i].EstimatedBytes != 0 {
			t.Errorf("parent %d counts aggregate pages as local storage", rows[i].OID)
		}
	}
}

func TestObjTableSubtreeDoesNotCountParentCatalogPages(t *testing.T) {
	root, branch := uint32(1), uint32(2)
	rows := []facts.ObjTable{
		{OID: root, Relkind: "p", EstimatedBytes: 240},
		{OID: branch, ParentOID: &root, Relkind: "p", EstimatedBytes: 120},
		{OID: 3, ParentOID: &branch, Relkind: "r", EstimatedBytes: 120},
		{OID: 4, ParentOID: &root, Relkind: "r", EstimatedBytes: 120},
		{OID: 5, Relkind: "r", EstimatedBytes: 80},
	}
	setObjTableSubtrees(rows)
	for i, want := range []int64{240, 120, 120, 120, 80} {
		if rows[i].SubtreeBytes != want {
			t.Errorf("row %d subtree=%d, want %d", i, rows[i].SubtreeBytes, want)
		}
		if rows[i].Relkind == "p" && rows[i].EstimatedBytes != 0 {
			t.Errorf("partition parent has physical storage: %+v", rows[i])
		}
	}
}

func TestMarkExactBudgetOverrunAccumulatesSkipped(t *testing.T) {
	partial := true
	skipped := 1
	reason := "some exact table sizes were skipped"
	markExactBudgetOverrun(&partial, &skipped, &reason, 5, 2)
	if !partial || skipped != 4 {
		t.Fatalf("expected skipped=4 (1 failed + 3 unattempted), got partial=%v skipped=%d", partial, skipped)
	}
	if reason == "" {
		t.Fatal("expected non-empty reason")
	}
}
