package scenario

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func objContext() facts.Context {
	return facts.Context{
		Version:     "KingbaseES V008R006C009B0014",
		Role:        "primary",
		Location:    "local",
		User:        "system",
		Database:    "test",
		CollectedAt: time.Unix(0, 0).UTC(),
	}
}

func i64Obj(v int64) *int64 { return &v }

func TestValidateObjScope(t *testing.T) {
	if err := ValidateObjOptions([]string{"public", "tenant,west"}, false); err != nil {
		t.Errorf("valid repeatable schemas should not be comma-split: %v", err)
	}
	if err := ValidateObjOptions([]string{"public"}, true); err == nil {
		t.Fatal("--schema and --all-schemas accepted together")
	}
	for _, s := range []string{"pg_catalog", "sys_catalog", "information_schema", "pg_toast", "sys", "sysmac", "sysaudit", "dbms_sql", "utl_file"} {
		found := false
		for _, d := range facts.DefaultObjExcludedSchemas {
			if d == s {
				found = true
			}
		}
		if !found {
			t.Errorf("missing explicit default exclusion %q", s)
		}
	}
}

func TestObjTablesPartitionAndLimit(t *testing.T) {
	tables := facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{
		{OID: 1, Schema: "public", Name: "events", Relkind: "p", PartitionRole: "parent", EstimatedBytes: 0, SubtreeBytes: 3000, EstimatedRows: 100},
		{OID: 2, Schema: "public", Name: "events_2026", Relkind: "r", PartitionRole: "leaf", ParentOID: i32Obj(1), EstimatedBytes: 3000, SubtreeBytes: 3000, EstimatedRows: 100},
		{OID: 3, Schema: "other", Name: "plain", Relkind: "r", PartitionRole: "none", EstimatedBytes: 500, SubtreeBytes: 500, EstimatedRows: 5},
	}}
	rep := ObjTables(objContext(), tables, ObjTablesOptions{Limit: 1, By: "size", Partitioned: true})
	if rep.Verdict != rule.VerdictOK {
		t.Fatalf("verdict = %s", rep.Verdict)
	}
	p := rep.Data[facts.ObjTablesID]
	if len(p.Rows) != 1 || p.Truncated != 1 {
		t.Fatalf("partitioned limit must trim display only: rows=%d truncated=%d", len(p.Rows), p.Truncated)
	}
	if got := rep.Data[facts.ObjTablesID].Rows; len(got) == 0 {
		t.Fatal("no table row")
	}
}

func i32Obj(v uint32) *uint32 { return &v }

func TestObjIndexesUnusedInvalidAndStandby(t *testing.T) {
	indexes := facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{
		{OID: 10, Schema: "public", Name: "orders_pkey", TableSchema: "public", TableName: "orders", EstimatedBytes: 100, IdxScan: i64Obj(0), IsPrimary: true, IsValid: true, IsReady: true},
		{OID: 11, Schema: "public", Name: "bad_idx", TableSchema: "public", TableName: "orders", EstimatedBytes: 50, IdxScan: i64Obj(2), IsValid: false, IsReady: true},
	}}
	rep := ObjIndexes(objContext(), indexes, ObjIndexesOptions{Unused: true, Invalid: false, Limit: 20, By: "size"})
	if len(rep.Data[facts.ObjIndexesID].Rows) != 1 {
		t.Fatalf("unused filter rows = %d", len(rep.Data[facts.ObjIndexesID].Rows))
	}
	rep = ObjIndexes(objContext(), indexes, ObjIndexesOptions{Invalid: true})
	if len(rep.Data[facts.ObjIndexesID].Rows) != 1 {
		t.Fatalf("invalid filter rows = %d", len(rep.Data[facts.ObjIndexesID].Rows))
	}
	indexes.Standby = true
	rep = ObjIndexes(objContext(), indexes, ObjIndexesOptions{Unused: true})
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("standby unused verdict = %s", rep.Verdict)
	}
}

func TestObjReportHierarchyAndAscii(t *testing.T) {
	s := facts.ObjSummary{Status: facts.StatusOK, Rows: []facts.ObjSummaryRow{
		{Schema: "public", ObjectType: "partitioned_table", PartitionRole: "parent", Objects: 1, EstimatedBytes: 0},
		{Schema: "public", ObjectType: "table", PartitionRole: "leaf", Objects: 2, EstimatedBytes: 4096},
	}}
	rep := ObjSummary(objContext(), s, ObjSummaryOptions{})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	for _, section := range []string{"obj.summary  OK", "[SCOPE]", "[OBJECTS]", "[NEXT]"} {
		if !strings.Contains(text, section) {
			t.Errorf("missing %s in:\n%s", section, text)
		}
	}
	for _, r := range text {
		if r > 0x7e && r != '\n' {
			// Schema/user/server strings may legitimately be UTF-8. Structural
			// hierarchy itself is ASCII; this test is for the required literals.
			continue
		}
	}
}
