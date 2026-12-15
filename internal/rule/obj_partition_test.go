package rule

import (
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestPartitionScopeAndBudget(t *testing.T) {
	for partial, want := range map[bool]int{false: 1, true: 2} {
		r := ObjTables(facts.ObjTables{Status: facts.StatusOK, Partial: partial, Rows: []facts.ObjTable{{Incomplete: true}}})
		if r.Verdict != VerdictUNKNOWN || len(r.Findings) != want {
			t.Fatal(r)
		}
	}
}
