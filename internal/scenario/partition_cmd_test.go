package scenario

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func compositePartitionFixture() facts.Partitions {
	return facts.Partitions{
		Status: facts.StatusOK,
		Rows: []facts.Partition{
			// 2-level composite: RANGE -> HASH and RANGE -> LIST + DEFAULT + cross-schema leaves.
			// Deliberately set non-zero Bytes on root/branch to verify zero double-counting.
			{OID: 100, Schema: "xpart_p", Name: "audit24_trade", Kind: "p", Strategy: "RANGE", Keys: []string{"trade_day"}, DefaultOID: 107, Bytes: 999999},
			{OID: 101, Parent: 100, Schema: "xpart_p", Name: "audit24_jan", Kind: "p", Strategy: "HASH", Keys: []string{"account_id"}, Bytes: 888888},
			{OID: 102, Parent: 101, Schema: "xpart_p", Name: "audit24_h0", Kind: "r", Bytes: 16384},
			{OID: 103, Parent: 101, Schema: "xpart_c", Name: "audit24_h1", Kind: "r", Bytes: 32768},
			{OID: 104, Parent: 100, Schema: "xpart_c", Name: "audit24_feb", Kind: "p", Strategy: "LIST", Keys: []string{"region"}, DefaultOID: 106, Bytes: 777777},
			{OID: 105, Parent: 104, Schema: "xpart_c", Name: "audit24_east", Kind: "r", Bytes: 8192},
			{OID: 106, Parent: 104, Schema: "xpart_p", Name: "audit24_other", Kind: "r", Bytes: 8192},
			{OID: 107, Parent: 100, Schema: "xpart_c", Name: "audit24_default", Kind: "r", Bytes: 24576},
		},
	}
}

func TestPartitionCompositeDrilldownAndGolden(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := objContext()
	bounds := facts.PartitionBounds{
		Status: facts.StatusOK,
		Values: map[uint32]string{
			101: "FOR VALUES FROM (20260101) TO (20260201)",
			102: "FOR VALUES WITH (modulus 2, remainder 0)",
			103: "FOR VALUES WITH (modulus 2, remainder 1)",
			104: "FOR VALUES FROM (20260201) TO (20260301)",
			105: "FOR VALUES IN (1, 2)",
			106: "DEFAULT",
			107: "DEFAULT",
		},
	}
	o := facts.PartitionOptions{
		Target:  "xpart_p.audit24_trade",
		Tree:    true,
		Bounds:  true,
		GroupBy: "schema",
	}
	rep := Partition(c, compositePartitionFixture(), o, func(map[uint32]uint32) facts.PartitionBounds { return bounds })
	if rep.Verdict != rule.VerdictOK {
		t.Fatalf("expected OK, got %s", rep.Verdict)
	}
	if rep.Command != "obj.partition" {
		t.Fatalf("Command = %q, want obj.partition", rep.Command)
	}
	meta := rep.Data[facts.PartitionSummaryID].Meta
	if meta["root_count"] != 1 || meta["branch_count"] != 2 || meta["leaf_count"] != 5 {
		t.Fatalf("unexpected three-tier counts in meta: %+v", meta)
	}
	// Total leaf bytes = 16384 + 32768 + 8192 + 8192 + 24576 = 90112 (root/branch bytes ignored).
	row0 := rep.Data[facts.PartitionSummaryID].Rows[0]
	if row0[17] != int64(90112) {
		t.Fatalf("estimated_heap_bytes = %v, want 90112 (zero double-counting)", row0[17])
	}

	var textBuf bytes.Buffer
	if err := rep.WriteText(&textBuf); err != nil {
		t.Fatal(err)
	}
	text := textBuf.String()
	for _, want := range []string{
		"object partition OK",
		"roots=1  branches=2  leaves=5",
		"xpart_p.audit24_trade [root] RANGE (trade_day)",
		"    xpart_p.audit24_jan [branch] HASH (account_id)",
		"      xpart_p.audit24_h0 [leaf] 16 kB  FOR VALUES WITH (modulus 2, remainder 0)",
		"      xpart_c.audit24_h1 [leaf] 32 kB  FOR VALUES WITH (modulus 2, remainder 1)",
		"    xpart_c.audit24_feb [branch] LIST (region)",
		"CAPACITY BY LEAF SCHEMA",
		"xpart_c  leaves=3  heap=64 kB",
		"xpart_p  leaves=2  heap=24 kB",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	assertGolden(t, "partition_tree", rep)
	t.Setenv("COLUMNS", "60")
	bounds.Values[102] = "FOR VALUES IN ('中文分区\x1b')"
	rep = Partition(c, compositePartitionFixture(), o, func(map[uint32]uint32) facts.PartitionBounds { return bounds })
	textBuf.Reset()
	if err := rep.WriteText(&textBuf); err != nil {
		t.Fatal(err)
	}
	narrow := textBuf.String()
	if !strings.Contains(narrow, "中文分区") || strings.Contains(narrow, "\x1b") {
		t.Fatal(narrow)
	}
	for _, line := range strings.Split(narrow, "\n") {
		if textWidth(line) > 60 {
			t.Fatal(line)
		}
	}
	// Verify JSON serialization succeeds and retains stable probe IDs.
	var jsonBuf bytes.Buffer
	if err := rep.WriteJSON(&jsonBuf); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["command"] != "obj.partition" {
		t.Fatalf("json command = %v", decoded["command"])
	}
}

func TestPartitionCrossSchemaScopeDegradesUnknown(t *testing.T) {
	c := objContext()
	o := facts.PartitionOptions{Schemas: []string{"xpart_p"}}
	rep := Partition(c, compositePartitionFixture(), o, func(map[uint32]uint32) facts.PartitionBounds {
		return facts.PartitionBounds{Status: facts.StatusNotApplicable}
	})
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("expected UNKNOWN for cross-schema missing leaves, got %s", rep.Verdict)
	}
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	for _, want := range []string{
		"out_of_scope_leaves=3",
		"incomplete: leaves outside scope",
		"--all-schemas",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestPartitionPartialBoundsDegradePerRow(t *testing.T) {
	c := objContext()
	o := facts.PartitionOptions{Target: "xpart_p.audit24_trade", Tree: true, Bounds: true}
	rep := Partition(c, compositePartitionFixture(), o, func(map[uint32]uint32) facts.PartitionBounds {
		return facts.PartitionBounds{
			Status: facts.StatusSkipped,
			Reason: "1 of 7 partition bounds unavailable via catalog-only decode",
			Values: map[uint32]string{
				101: "FOR VALUES FROM (20260101) TO (20260201)",
			},
		}
	})
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("expected UNKNOWN on partial bounds, got %s", rep.Verdict)
	}
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(buf.String()), " ")
	if !strings.Contains(text, "FOR VALUES FROM (20260101) TO (20260201)") || !strings.Contains(text, "bound=unknown") {
		t.Fatalf("expected preserved bound + per-row bound=unknown:\n%s", buf.String())
	}

	// Verify JSON keeps PRD §5 empty rows on skipped probe while preserving recovered bounds in meta.
	var jbuf bytes.Buffer
	if err := rep.WriteJSON(&jbuf); err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Verdict string `json:"verdict"`
		Data    map[string]struct {
			Status string         `json:"status"`
			Rows   []any          `json:"rows"`
			Meta   map[string]any `json:"meta"`
		} `json:"data"`
	}
	if err := json.Unmarshal(jbuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Verdict != "UNKNOWN" {
		t.Fatalf("json verdict = %q, want UNKNOWN", decoded.Verdict)
	}
	bp := decoded.Data[facts.PartitionBoundsID]
	if bp.Status != string(facts.StatusSkipped) || len(bp.Rows) != 0 {
		t.Fatalf("expected skipped probe with empty rows, got status=%q rows=%d", bp.Status, len(bp.Rows))
	}
	if bp.Meta["partial"] != true {
		t.Fatalf("expected partial=true in bounds meta, got %+v", bp.Meta)
	}
	rec, ok := bp.Meta["recovered_rows"].([]any)
	if !ok || len(rec) != 1 {
		t.Fatalf("expected 1 recovered_row in bounds meta, got %+v", bp.Meta["recovered_rows"])
	}
	first, _ := rec[0].(map[string]any)
	if first["oid"] != float64(101) || first["bound"] != "FOR VALUES FROM (20260101) TO (20260201)" {
		t.Fatalf("unexpected recovered bound row: %+v", first)
	}
}

func TestTableCatalogOnlyMode(t *testing.T) {
	age := int64(100)
	idxSize := int64(16384)
	scans := int64(42)
	i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{
		OID: 555, Schemaname: "xpart_c", Relname: "orders_xpart_p2", Relkind: "r", Relpersistence: "p",
		Reltuples: 1000, Relpages: 56, XIDAge: &age, BlockSize: 8192,
	}}}
	z := facts.TableSizes{Status: facts.StatusNotApplicable, Reason: "catalog-only: skipped AccessShareLock size probes; see sys_class.relpages estimate"}
	s := facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{NLiveTup: 1000, SeqScan: 5, IdxScan: &scans}}}
	x := facts.TableIndexes{Status: facts.StatusOK, Rows: []facts.TableIndex{{
		Name: "orders_xpart_p2_pkey", Definition: "(catalog-only)", Bytes: &idxSize, IsUnique: true, IsPrimary: true, IsValid: true, IdxScan: &scans,
	}}}
	rep, found := TableWithOptions(facts.Context{Role: "primary", Database: "kbdiag_lab_shop"}, i, z, s, x, freezeLimitsLab(), vacuumSettingsLab(), TableOptions{CatalogOnly: true})
	if !found || rep.Verdict != rule.VerdictOK {
		t.Fatalf("expected found=true and VerdictOK in catalog-only mode, got found=%v verdict=%s", found, rep.Verdict)
	}
	if rep.Data[facts.TableSizeID].Meta["mode"] != "catalog-only" || rep.Data[facts.TableIndexesID].Meta["mode"] != "catalog-only" {
		t.Fatalf("missing catalog-only metadata: size=%+v idx=%+v", rep.Data[facts.TableSizeID].Meta, rep.Data[facts.TableIndexesID].Meta)
	}
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if strings.Contains(text, "definitions:") {
		t.Fatal(text)
	}
	for _, want := range []string{
		"catalog-only (estimated): heap=448 kB (sys_class.relpages=56)",
		"catalog-only: sizes estimated from relpages; definitions skipped to avoid AccessShareLock",
		"INDEXES  (1, cumulative node-local counters)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestTableCatalogOnlyPartitionParentZeroesHeapAndPreservesFlag(t *testing.T) {
	childSchema, childName := "xpart_c", "audit24_jan"
	i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{
		OID: 100, Schemaname: "xpart_p", Relname: "audit24_trade", Relkind: "p", Relpersistence: "p",
		Reltuples: 50000, Relpages: 1024, BlockSize: 8192,
		ChildSchema: &childSchema, ChildName: &childName,
	}}}
	z := facts.TableSizes{Status: facts.StatusNotApplicable, Reason: "catalog-only: skipped AccessShareLock size probes; see sys_class.relpages estimate"}
	s := facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{}}}
	x := facts.TableIndexes{Status: facts.StatusOK}
	rep, found := TableWithOptions(facts.Context{Role: "primary", Database: "kbdiag_lab_shop"}, i, z, s, x, freezeLimitsLab(), vacuumSettingsLab(), TableOptions{CatalogOnly: true})
	if !found || rep.Verdict != rule.VerdictOK {
		t.Fatalf("expected found=true and VerdictOK, got found=%v verdict=%s", found, rep.Verdict)
	}
	meta := rep.Data[facts.TableSizeID].Meta
	if meta["estimated_heap_bytes"] != int64(0) || meta["partition_parent"] != true {
		t.Fatalf("expected estimated_heap_bytes=0 and partition_parent=true for relkind=p, got %+v", meta)
	}
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	joined := strings.NewReplacer("\n    ", " ", "\n  ", " ").Replace(text)
	if strings.Contains(text, "heap=8 MiB") || strings.Contains(text, "heap=8.0 MiB") {
		t.Fatalf("partition parent must not report relpages as local heap:\n%s", text)
	}
	for _, want := range []string{
		"partition parent has no local heap",
		"kbdiag object partition -d kbdiag_lab_shop --tree --bounds",
		"kbdiag object table -d kbdiag_lab_shop --catalog-only",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestObjSummaryNextLinksToPartition(t *testing.T) {
	rep := ObjSummary(objContext(), facts.ObjSummary{
		Status: facts.StatusOK,
		Rows: []facts.ObjSummaryRow{
			{Schema: "xpart_p", ObjectType: "partitioned table", PartitionRole: "parent", Objects: 2, EstimatedBytes: 0},
		},
	}, ObjSummaryOptions{})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "kbdiag object partition") {
		t.Fatalf("expected object summary NEXT to point to kbdiag object partition:\n%s", buf.String())
	}
}
