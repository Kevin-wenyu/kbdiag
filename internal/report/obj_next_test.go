package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestObjNextCommandsIncludeExecutable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(*bytes.Buffer, *Report) error
	}{
		{"summary", func(b *bytes.Buffer, r *Report) error {
			return writeObjSummary(b, r, facts.ObjSummary{Status: facts.StatusOK}, facts.ObjSummaryOptions{})
		}},
		{"tables", func(b *bytes.Buffer, r *Report) error {
			return writeObjTables(b, r, facts.ObjTables{Status: facts.StatusOK}, facts.ObjTablesOptions{})
		}},
		{"indexes", func(b *bytes.Buffer, r *Report) error {
			return writeObjIndexes(b, r, facts.ObjIndexes{Status: facts.StatusOK}, facts.ObjIndexesOptions{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := tc.write(&b, &Report{}); err != nil {
				t.Fatal(err)
			}
			_, next, ok := strings.Cut(b.String(), "NEXT\n")
			if !ok {
				t.Fatal("missing NEXT section")
			}
			for _, line := range strings.Split(strings.TrimSpace(next), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "kbdiag object ") {
					t.Errorf("not an executable kbdiag command: %q", line)
				}
			}
		})
	}
}

func TestObjNextPreservesNonDefaultDatabase(t *testing.T) {
	for _, db := range []string{"", "test", "kbdiag_lab_shop"} {
		var b bytes.Buffer
		r := &Report{Context: Context{Database: db}}
		if err := writeObjSummary(&b, r, facts.ObjSummary{Status: facts.StatusOK}, facts.ObjSummaryOptions{Schemas: []string{"public"}}); err != nil {
			t.Fatal(err)
		}
		_, next, ok := strings.Cut(b.String(), "NEXT\n")
		if !ok {
			t.Fatalf("db=%q: missing NEXT section", db)
		}
		wantFlag := db == "kbdiag_lab_shop"
		if strings.Contains(next, "-d kbdiag_lab_shop") != wantFlag {
			t.Fatalf("db=%q: unexpected NEXT:\n%s", db, next)
		}
		if (db == "" || db == "test") && strings.Contains(next, " -d ") {
			t.Fatalf("db=%q: unexpected -d flag in NEXT:\n%s", db, next)
		}
	}
}

func TestObjTablesNoDoubleCountAndSummaryRetryNext(t *testing.T) {
	// Table list header must report len(t.Rows), never len(t.Rows)+Truncated.
	var b bytes.Buffer
	r := &Report{
		Context: Context{Database: "test"},
		Data: map[string]Probe{
			facts.ObjTablesID: {Status: facts.StatusOK, Truncated: 2},
		},
	}
	rows := []facts.ObjTable{
		{Schema: "public", Name: "t1", Relkind: "r"},
		{Schema: "public", Name: "t2", Relkind: "r"},
		{Schema: "public", Name: "t3", Relkind: "r"},
	}
	if err := writeObjTables(&b, r, facts.ObjTables{Status: facts.StatusOK, Rows: rows}, facts.ObjTablesOptions{Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "  rows : 3  (by=size)") || strings.Contains(b.String(), "5  (by=size)") {
		t.Fatalf("header double-counted truncated rows:\n%s", b.String())
	}

	// Non-OK obj.summary must still emit retry NEXT.
	b.Reset()
	if err := writeObjSummary(&b, &Report{}, facts.ObjSummary{Status: facts.StatusError, Reason: "boom"}, facts.ObjSummaryOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "NEXT\n  kbdiag object summary") {
		t.Fatalf("missing reachable retry NEXT on failed obj.summary:\n%s", b.String())
	}

	// Budget exhaustion doubles budget >= 50; non-budget partial suggests lock check.
	b.Reset()
	if err := writeObjSummary(&b, &Report{}, facts.ObjSummary{Status: facts.StatusOK, Exact: true, Partial: true, ExactBudget: 100, ExactComputed: 100, SkippedCount: 5}, facts.ObjSummaryOptions{Exact: true, ExactBudget: 100}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "--exact-budget 200") {
		t.Fatalf("expected budget escalation >= 200 for exhausted 100-budget:\n%s", b.String())
	}
}

func TestObjDeadRatio(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	zero, one, three := int64(0), int64(1), int64(3)
	for _, tc := range []struct {
		live, dead *int64
		want       string
	}{{&three, &one, "25.0%"}, {nil, &one, "-"}, {&one, nil, "-"}, {&zero, &zero, "-"}} {
		var b bytes.Buffer
		if err := writeObjTables(&b, &Report{}, facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{{Schema: "销售", Name: "订单", LiveTuples: tc.live, DeadTuples: tc.dead}}}, facts.ObjTablesOptions{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "DEAD%="+tc.want) || !strings.Contains(b.String(), "销售.订单") {
			t.Fatal(b.String())
		}
	}
}
func TestObjectCoverageLabels(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	r := &Report{Command: "table", Data: map[string]Probe{}}
	reason := "table.info was not collected"
	for _, id := range []string{
		facts.ObjSummaryID, facts.ObjTablesID, facts.ObjIndexesID, facts.ObjIndexDetailID,
		facts.TableInfoID, facts.TableSizeID, facts.TableStatsID, facts.TableIndexesID,
		facts.PartitionSummaryID, facts.PartitionSchemasID, facts.PartitionBoundsID, facts.PartitionNodesID, facts.SeqListID,
		facts.FreezeLimitsID, facts.VacuumSettingsID,
	} {
		r.Data[id] = Probe{Status: facts.StatusSkipped, Reason: &reason}
	}
	lines := r.coverageLines(r.missingProbes())
	if len(lines) != 1 || strings.Contains(lines[0], ".") || !strings.Contains(lines[0], "missing relation metadata") {
		t.Fatal(lines)
	}
}
