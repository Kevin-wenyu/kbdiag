package scenario

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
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
	for _, s := range []string{"pg_catalog", "sys_catalog", "information_schema", "pg_toast", "sys", "sysmac", "sysaudit", "dbms_sql", "utl_file", "sys_hm", "kdb_schedule"} {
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

func TestObjReportHierarchyAndUTF8(t *testing.T) {
	s := facts.ObjSummary{Status: facts.StatusOK, Rows: []facts.ObjSummaryRow{
		{Schema: "销售", ObjectType: "partitioned_table", PartitionRole: "parent", Objects: 1, EstimatedBytes: 0},
		{Schema: "public", ObjectType: "table", PartitionRole: "leaf", Objects: 2, EstimatedBytes: 4096},
	}}
	rep := ObjSummary(objContext(), s, ObjSummaryOptions{})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	for _, section := range []string{"object summary OK", "销售", "OBJECTS\n", "NEXT\n"} {
		if !strings.Contains(text, section) {
			t.Errorf("missing %s in:\n%s", section, text)
		}
	}
	if strings.Contains(text, "SCOPE\n") {
		t.Fatal(text)
	}
}

func TestObjNarrowWidthAndNotFound(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c := objContext()
	// Missing targeted index must return UNKNOWN instead of OK.
	missing := ObjIndexes(c, facts.ObjIndexes{Status: facts.StatusOK}, ObjIndexesOptions{Target: "public.missing_idx"})
	if missing.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("expected UNKNOWN for missing target index, got verdict=%s findings=%+v", missing.Verdict, missing.Findings)
	}
	var mb strings.Builder
	_ = missing.WriteText(&mb)
	if !strings.Contains(strings.Join(strings.Fields(mb.String()), " "), `no index matching "public.missing_idx"`) {
		t.Fatalf("missing index message absent:\n%s", mb.String())
	}

	// Narrow 60-col output across obj.summary, obj.tables (standby), and obj.indexes (unused + findings).
	sumRep := ObjSummary(c, facts.ObjSummary{Status: facts.StatusOK, Exact: true, ExactBudget: 2, Partial: true, SkippedCount: 3, SkippedReason: "exact size budget exceeded", Rows: []facts.ObjSummaryRow{
		{Schema: "very_long_application_schema_name", ObjectType: "table", PartitionRole: "none", Objects: 5, EstimatedBytes: 65536},
	}}, ObjSummaryOptions{Exact: true, ExactBudget: 2})
	tblRep := ObjTables(facts.Context{Role: "standby", Database: "test"}, facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{
		{Schema: "kb_obj_day3", Name: "orders_partition_2026", Relkind: "r", PartitionRole: "none", EstimatedBytes: 65536, SubtreeBytes: 65536, EstimatedRows: 500, LiveTuples: i64Obj(500), DeadTuples: i64Obj(250), SeqScan: i64Obj(3)},
	}}, ObjTablesOptions{Partitioned: false})
	idxRep := ObjIndexes(facts.Context{Role: "standby", Database: "test"}, facts.ObjIndexes{Status: facts.StatusOK, Standby: true, Rows: []facts.ObjIndex{
		{OID: 1, Schema: "kb_obj_day3", Name: "idx_orders_note_long", TableSchema: "kb_obj_day3", TableName: "orders", EstimatedBytes: 73728, IdxScan: i64Obj(0), IsValid: true, IsReady: true},
	}}, ObjIndexesOptions{Unused: true})
	for _, tc := range []struct {
		name string
		rep  *report.Report
	}{{"summary", sumRep}, {"tables", tblRep}, {"indexes", idxRep}} {
		var b bytes.Buffer
		if err := tc.rep.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(b.String(), "\n") {
			if len(line) > 60 {
				t.Fatalf("%s line exceeded 60 cols (%d): %q\n%s", tc.name, len(line), line, b.String())
			}
		}
	}
	var tb strings.Builder
	_ = tblRep.WriteText(&tb)
	if !strings.Contains(strings.Join(strings.Fields(tb.String()), " "), "do not reflect primary workload") {
		t.Fatalf("standby table note missing:\n%s", tb.String())
	}
}

func TestObjSummaryTotalsEmptySchemasAndLongIndexNoTruncate(t *testing.T) {
	sumRep := ObjSummary(objContext(), facts.ObjSummary{
		Status:       facts.StatusOK,
		EmptySchemas: []string{"billing", "audit_empty"},
		Rows: []facts.ObjSummaryRow{
			{Schema: "public", ObjectType: "table", PartitionRole: "none", Objects: 3, EstimatedBytes: 8192},
			{Schema: "public", ObjectType: "index", PartitionRole: "none", Objects: 2, EstimatedBytes: 4096},
		},
	}, ObjSummaryOptions{})
	var sumBuf bytes.Buffer
	if err := sumRep.WriteText(&sumBuf); err != nil {
		t.Fatal(err)
	}
	sumText := sumBuf.String()
	for _, want := range []string{"total: 3 schemas (2 empty), 5 objects, est=12 kB", "empty schemas: billing, audit_empty"} {
		if !strings.Contains(sumText, want) {
			t.Fatalf("missing %q in summary output:\n%s", want, sumText)
		}
	}

	t.Setenv("COLUMNS", "120")
	longIdx := "idx_orders_very_long_composite_customer_created_status"
	idxRep := ObjIndexes(facts.Context{Role: "primary", Database: "kbdiag_lab_shop"}, facts.ObjIndexes{
		Status: facts.StatusOK,
		Rows: []facts.ObjIndex{
			{OID: 1, Schema: "sales", Name: longIdx, TableSchema: "sales", TableName: "orders", EstimatedBytes: 65536, IdxScan: i64Obj(12), IsValid: true, IsReady: true},
		},
	}, ObjIndexesOptions{})
	var idxBuf bytes.Buffer
	if err := idxRep.WriteText(&idxBuf); err != nil {
		t.Fatal(err)
	}
	idxText := idxBuf.String()
	if !strings.Contains(idxText, "sales."+longIdx) || strings.Contains(idxText, "...") {
		t.Fatalf("long index name should not be truncated on 120-col terminal:\n%s", idxText)
	}
	if !strings.Contains(idxText, "kbdiag object table -d kbdiag_lab_shop ") {
		t.Fatalf("expected -d kbdiag_lab_shop in [NEXT]:\n%s", idxText)
	}

	// #17: obj.summary JSON exposes sorted meta.empty_schemas without altering columns/rows.
	meta := sumRep.Data[facts.ObjSummaryID].Meta
	if meta == nil {
		t.Fatalf("expected meta on obj.summary probe")
	}
	gotEmpty, ok := meta["empty_schemas"].([]string)
	if !ok || len(gotEmpty) != 2 || gotEmpty[0] != "audit_empty" || gotEmpty[1] != "billing" {
		t.Fatalf("meta.empty_schemas = %#v, want [audit_empty billing]", meta["empty_schemas"])
	}
	if gotCols := sumRep.Data[facts.ObjSummaryID].Columns; len(gotCols) != len(facts.ObjSummaryColumns) {
		t.Fatalf("columns mutated: %v", gotCols)
	}
	// Empty slice when StatusOK and none empty; omitted when non-OK.
	okNoEmpty := ObjSummary(objContext(), facts.ObjSummary{Status: facts.StatusOK}, ObjSummaryOptions{})
	if s, ok := okNoEmpty.Data[facts.ObjSummaryID].Meta["empty_schemas"].([]string); !ok || s == nil || len(s) != 0 {
		t.Fatalf("expected non-nil empty []string, got %#v", okNoEmpty.Data[facts.ObjSummaryID].Meta)
	}
	errSum := ObjSummary(objContext(), facts.ObjSummary{Status: facts.StatusError, Reason: "boom", EmptySchemas: []string{"ignored"}}, ObjSummaryOptions{})
	if len(errSum.Data[facts.ObjSummaryID].Meta) != 0 {
		t.Fatalf("non-OK obj.summary should omit meta, got %#v", errSum.Data[facts.ObjSummaryID].Meta)
	}
}

func TestObjSummaryTablesIndexesGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := objContext()
	t.Run("summary", func(t *testing.T) {
		s := facts.ObjSummary{
			Status:       facts.StatusOK,
			EmptySchemas: []string{"audit_empty"},
			Rows: []facts.ObjSummaryRow{
				{Schema: "public", ObjectType: "table", PartitionRole: "none", Objects: 4, EstimatedBytes: 16 << 20},
				{Schema: "public", ObjectType: "index", PartitionRole: "none", Objects: 6, EstimatedBytes: 4 << 20},
			},
		}
		assertGolden(t, "obj_summary", ObjSummary(c, s, ObjSummaryOptions{}))
	})
	t.Run("tables", func(t *testing.T) {
		tbls := facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{
			{OID: 101, Schema: "public", Name: "orders", Relkind: "r", PartitionRole: "none", EstimatedBytes: 12 << 20, SubtreeBytes: 12 << 20, EstimatedRows: 50000, LiveTuples: i64Obj(48800), DeadTuples: i64Obj(1200)},
			{OID: 102, Schema: "public", Name: "events", Relkind: "p", PartitionRole: "parent", EstimatedBytes: 0, SubtreeBytes: 8 << 20, EstimatedRows: 30000},
		}}
		assertGolden(t, "obj_tables", ObjTables(c, tbls, ObjTablesOptions{Limit: 20, By: "size"}))
	})
	t.Run("indexes", func(t *testing.T) {
		idxs := facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{
			{OID: 201, Schema: "public", Name: "orders_pkey", TableSchema: "public", TableName: "orders", EstimatedBytes: 2 << 20, IdxScan: i64Obj(420), IsPrimary: true, IsValid: true, IsReady: true},
			{OID: 202, Schema: "public", Name: "orders_bad_idx", TableSchema: "public", TableName: "orders", EstimatedBytes: 512 << 10, IdxScan: i64Obj(0), IsValid: false, IsReady: true},
		}}
		assertGolden(t, "obj_indexes", ObjIndexes(c, idxs, ObjIndexesOptions{Limit: 20, By: "size"}))
	})
}

func TestObjectNumericRightEdges(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	tables := facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{
		{Schema: "s", Name: "a", EstimatedRows: 1000, LiveTuples: i64Obj(120), DeadTuples: i64Obj(30), SeqScan: i64Obj(101)},
		{Schema: "s", Name: "b", EstimatedRows: 5, LiveTuples: i64Obj(4), DeadTuples: i64Obj(1), SeqScan: i64Obj(2)},
	}}
	var b bytes.Buffer
	if err := ObjTables(objContext(), tables, ObjTablesOptions{}).WriteText(&b); err != nil {
		t.Fatal(err)
	}
	var header string
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.HasPrefix(line, "  TABLE ") {
			header = line
		}
		if !strings.HasPrefix(line, "  s.") {
			continue
		}
		for _, col := range []string{"SELF_EST", "SUBTREE_EST", "EXACT", "ROWS", "LIVE", "DEAD", "DEAD%", "SEQ_SCAN"} {
			end := strings.Index(header, col) + len(col)
			if end > len(line) || line[end-1] == ' ' || end < len(line) && line[end] != ' ' {
				t.Fatalf("%s misaligned:\n%s", col, b.String())
			}
		}
	}
	if header == "" {
		t.Fatal(b.String())
	}
}
