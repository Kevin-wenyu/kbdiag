package probe

import (
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestObjTableSubtreeDoesNotCountParentCatalogPages(t *testing.T) {
	root, branch := uint32(1), uint32(2)
	rows := []facts.ObjTable{
		{OID: root, Relkind: "p", EstimatedBytes: 240},
		{OID: branch, ParentOID: &root, Relkind: "p", EstimatedBytes: 120},
		{OID: 3, ParentOID: &branch, Relkind: "r", EstimatedBytes: 120},
		{OID: 4, ParentOID: &root, Relkind: "r", EstimatedBytes: 120},
		{OID: 5, Relkind: "r", EstimatedBytes: 80},
	}
	setObjTableSubtreeEstimates(rows)
	for i, want := range []int64{240, 120, 120, 120, 80} {
		if rows[i].SubtreeBytes != want {
			t.Errorf("row %d subtree=%d, want %d", i, rows[i].SubtreeBytes, want)
		}
		if rows[i].Relkind == "p" && rows[i].EstimatedBytes != 0 {
			t.Errorf("partition parent has physical storage: %+v", rows[i])
		}
	}
}
