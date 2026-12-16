package probe

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"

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

func TestObjScopeAllSchemasAndBudget(t *testing.T) {
	pred, args := objScope(nil, true)
	if pred != "where true" || args != nil {
		t.Fatalf("objScope(nil, true) = (%q, %#v), want (\"where true\", nil)", pred, args)
	}
	for _, sqlTmpl := range []struct {
		name, tmpl, want string
	}{
		{"summary", objSummarySQL, "left join sys_class c"},
		{"tables", objTablesSQL, "where true\nand c.relkind in"},
		{"indexes", objIndexesSQL, "where true\nand t.relkind <> 't'"},
	} {
		built := strings.Replace(sqlTmpl.tmpl, "%s", pred, 1)
		if !strings.Contains(built, sqlTmpl.want) {
			t.Errorf("%s SQL missing %q:\n%s", sqlTmpl.name, sqlTmpl.want, built)
		}
	}
	if objBudget(0) != 0 || objBudget(-1) != 0 || objBudget(7) != 7 {
		t.Errorf("unexpected objBudget results")
	}
	defPred, defArgs := objScope(nil, false)
	if !strings.Contains(defPred, `escape '\'`) {
		t.Fatalf("expected explicit LIKE escape in objScope predicate: %s", defPred)
	}
	if pats := defArgs[1].([]string); !slices.Contains(pats, `pg\_temp%`) || !slices.Contains(pats, `pg\_toast\_temp%`) {
		t.Fatalf("expected escaped underscore patterns, got %#v", pats)
	}
}

func TestObjIndexesFiltersTargetBeforeExactBudget(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var exactCalls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		b := pgproto3.NewBackend(c, c)
		if _, err := b.ReceiveStartupMessage(); err != nil {
			return
		}
		b.Send(&pgproto3.AuthenticationOk{})
		b.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "12.1"})
		b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
		b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		_ = b.Flush()
		for {
			m, err := b.Receive()
			if err != nil {
				return
			}
			q, ok := m.(*pgproto3.Query)
			if !ok {
				return
			}
			switch {
			case strings.Contains(q.String, "from sys_index"):
				b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
					{Name: []byte("nspname"), DataTypeOID: 25, DataTypeSize: -1},
					{Name: []byte("relname"), DataTypeOID: 25, DataTypeSize: -1},
					{Name: []byte("tnsp"), DataTypeOID: 25, DataTypeSize: -1},
					{Name: []byte("trel"), DataTypeOID: 25, DataTypeSize: -1},
					{Name: []byte("oid"), DataTypeOID: 26, DataTypeSize: 4},
					{Name: []byte("est"), DataTypeOID: 20, DataTypeSize: 8},
					{Name: []byte("scans"), DataTypeOID: 20, DataTypeSize: 8},
					{Name: []byte("pk"), DataTypeOID: 16, DataTypeSize: 1},
					{Name: []byte("uq"), DataTypeOID: 16, DataTypeSize: 1},
					{Name: []byte("valid"), DataTypeOID: 16, DataTypeSize: 1},
					{Name: []byte("ready"), DataTypeOID: 16, DataTypeSize: 1},
					{Name: []byte("live"), DataTypeOID: 16, DataTypeSize: 1},
					{Name: []byte("part"), DataTypeOID: 25, DataTypeSize: -1},
				}})
				for _, r := range [][]string{
					{"public", "a_idx", "public", "t", "10", "8192", "1", "f", "f", "t", "t", "t", "none"},
					{"public", "b_idx", "public", "t", "20", "8192", "1", "f", "f", "f", "f", "t", "none"},
					{"public", "z_idx", "public", "t", "30", "8192", "1", "f", "f", "t", "t", "t", "none"},
				} {
					vals := make([][]byte, len(r))
					for i, s := range r {
						vals[i] = []byte(s)
					}
					b.Send(&pgproto3.DataRow{Values: vals})
				}
				b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 3")})
			case strings.Contains(q.String, "sys_is_in_recovery"):
				b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("r"), DataTypeOID: 16, DataTypeSize: 1}}})
				b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("f")}})
				b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
			case strings.Contains(q.String, "pg_relation_size"):
				exactCalls.Add(1)
				b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("sz"), DataTypeOID: 20, DataTypeSize: 8}}})
				b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("24576")}})
				b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
			}
			b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			_ = b.Flush()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cfg, _ := pgx.ParseConfig("postgres://user@" + ln.Addr().String() + "/test?sslmode=disable")
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	x, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = x.Close(ctx); <-done }()
	got := ObjIndexes(ctx, x, facts.ObjIndexesOptions{Exact: true, ExactBudget: 1, Target: "z_idx"})
	if got.Status != facts.StatusOK || len(got.Rows) != 1 || got.Rows[0].Name != "z_idx" || got.Rows[0].ExactBytes == nil || *got.Rows[0].ExactBytes != 24576 {
		t.Fatalf("expected z_idx with exact bytes, got %+v", got)
	}
	if !slices.Equal([]int32{exactCalls.Load()}, []int32{1}) {
		t.Fatalf("expected 1 pg_relation_size call, got %d", exactCalls.Load())
	}
}

func TestSortObjSummaryLexicographic(t *testing.T) {
	rows := []facts.ObjSummaryRow{
		{Schema: "b", ObjectType: "a", PartitionRole: "a"},
		{Schema: "a", ObjectType: "b", PartitionRole: "a"},
		{Schema: "a", ObjectType: "a", PartitionRole: "b"},
		{Schema: "a", ObjectType: "a", PartitionRole: "a"},
	}
	sortObjSummary(rows)
	for i, want := range []facts.ObjSummaryRow{
		{Schema: "a", ObjectType: "a", PartitionRole: "a"},
		{Schema: "a", ObjectType: "a", PartitionRole: "b"},
		{Schema: "a", ObjectType: "b", PartitionRole: "a"},
		{Schema: "b", ObjectType: "a", PartitionRole: "a"},
	} {
		if rows[i] != want {
			t.Fatalf("row %d: %+v", i, rows[i])
		}
	}
	sortObjSummary(nil)
}

func TestObjTargetPredicate(t *testing.T) {
	pred, args := objTargetPredicate("", "n.nspname::text", "c.relname::text", 1)
	if pred != "" || args != nil {
		t.Fatalf("empty target = (%q, %#v)", pred, args)
	}
	for _, tc := range []struct {
		name        string
		target      string
		wantPred    string
		wantArgs    []string
		rowSchema   string
		rowName     string
		wantMatch   bool
		otherSchema string
		otherName   string
	}{
		{
			name:        "unqualified case-folded",
			target:      "IDX_One",
			wantPred:    " and c.relname::text = $3",
			wantArgs:    []string{"idx_one"},
			rowSchema:   "public",
			rowName:     "idx_one",
			wantMatch:   true,
			otherSchema: "public",
			otherName:   "idx_two",
		},
		{
			name:        "quoted mixed-case qualified",
			target:      `"MixedSchema"."Mixed_Idx"`,
			wantPred:    " and n.nspname::text = $3 and c.relname::text = $4",
			wantArgs:    []string{"MixedSchema", "Mixed_Idx"},
			rowSchema:   "MixedSchema",
			rowName:     "Mixed_Idx",
			wantMatch:   true,
			otherSchema: "mixedschema",
			otherName:   "mixed_idx",
		},
		{
			name:        "quoted identifier with dot",
			target:      `"a.b"."c.d"`,
			wantPred:    " and n.nspname::text = $3 and c.relname::text = $4",
			wantArgs:    []string{"a.b", "c.d"},
			rowSchema:   "a.b",
			rowName:     "c.d",
			wantMatch:   true,
			otherSchema: "a",
			otherName:   "b.c.d",
		},
		{
			name:        "percent and underscore use exact equality not LIKE",
			target:      `"pct%schema"."under_score%idx"`,
			wantPred:    " and n.nspname::text = $3 and c.relname::text = $4",
			wantArgs:    []string{"pct%schema", "under_score%idx"},
			rowSchema:   "pct%schema",
			rowName:     "under_score%idx",
			wantMatch:   true,
			otherSchema: "pctXschema",
			otherName:   "underXscoreYidx",
		},
		{
			name:        "chinese identifier",
			target:      `"中文模式"."中文_索引"`,
			wantPred:    " and n.nspname::text = $3 and c.relname::text = $4",
			wantArgs:    []string{"中文模式", "中文_索引"},
			rowSchema:   "中文模式",
			rowName:     "中文_索引",
			wantMatch:   true,
			otherSchema: "中文模式",
			otherName:   "中文A索引",
		},
		{
			name:        "fallback literal",
			target:      "bad target",
			wantPred:    " and (c.relname::text = $3 or (n.nspname::text || '.' || c.relname::text) = $3)",
			wantArgs:    []string{"bad target"},
			rowSchema:   "public",
			rowName:     "bad target",
			wantMatch:   true,
			otherSchema: "public",
			otherName:   "bad_target",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pred, args := objTargetPredicate(tc.target, "n.nspname::text", "c.relname::text", 3)
			if pred != tc.wantPred || !slices.Equal(argsAsStrings(args), tc.wantArgs) {
				t.Fatalf("got (%q, %#v), want (%q, %#v)", pred, args, tc.wantPred, tc.wantArgs)
			}
			if strings.Contains(strings.ToLower(pred), "like") {
				t.Fatalf("target predicate must use =, not LIKE: %s", pred)
			}
			if facts.MatchSQLTarget(tc.rowSchema, tc.rowName, tc.target) != tc.wantMatch {
				t.Fatalf("MatchSQLTarget(%q, %q, %q) != %v", tc.rowSchema, tc.rowName, tc.target, tc.wantMatch)
			}
			if facts.MatchSQLTarget(tc.otherSchema, tc.otherName, tc.target) {
				t.Fatalf("MatchSQLTarget(%q, %q, %q) unexpectedly matched", tc.otherSchema, tc.otherName, tc.target)
			}
		})
	}
}

func argsAsStrings(args []any) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i], _ = a.(string)
	}
	return out
}

func TestObjIndexesPushesTargetPredicateToSQL(t *testing.T) {
	for _, tc := range []struct {
		name     string
		opts     facts.ObjIndexesOptions
		wantSQL  []string
		avoidSQL []string
	}{
		{
			name:    "qualified target",
			opts:    facts.ObjIndexesOptions{Target: "sales.a_idx"},
			wantSQL: []string{"n.nspname::text = 'sales'", "c.relname::text = 'a_idx'"},
		},
		{
			name:    "unqualified target with all schemas",
			opts:    facts.ObjIndexesOptions{AllSchemas: true, Target: "A_Idx"},
			wantSQL: []string{"where true", "c.relname::text = 'a_idx'"},
		},
		{
			name:     "list mode leaves target predicate absent",
			opts:     facts.ObjIndexesOptions{Schemas: []string{"sales"}},
			wantSQL:  []string{"n.nspname = ANY("},
			avoidSQL: []string{"c.relname::text ="},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			var seenSQL string
			done := make(chan struct{})
			go func() {
				defer close(done)
				c, err := ln.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				b := pgproto3.NewBackend(c, c)
				if _, err := b.ReceiveStartupMessage(); err != nil {
					return
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "12.1"})
				b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				_ = b.Flush()
				for {
					m, err := b.Receive()
					if err != nil {
						return
					}
					q, ok := m.(*pgproto3.Query)
					if !ok {
						return
					}
					switch {
					case strings.Contains(q.String, "from sys_index"):
						seenSQL = strings.Join(strings.Fields(q.String), " ")
						b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
							{Name: []byte("nspname"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("relname"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("tnsp"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("trel"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("oid"), DataTypeOID: 26, DataTypeSize: 4},
							{Name: []byte("est"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("scans"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("pk"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("uq"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("valid"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("ready"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("live"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("part"), DataTypeOID: 25, DataTypeSize: -1},
						}})
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 0")})
					case strings.Contains(q.String, "sys_is_in_recovery"):
						b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("r"), DataTypeOID: 16, DataTypeSize: 1}}})
						b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("f")}})
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
					}
					b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					_ = b.Flush()
				}
			}()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cfg, _ := pgx.ParseConfig("postgres://user@" + ln.Addr().String() + "/test?sslmode=disable")
			cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
			x, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			got := ObjIndexes(ctx, x, tc.opts)
			_ = x.Close(ctx)
			<-done
			if got.Status != facts.StatusOK {
				t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
			}
			for _, w := range tc.wantSQL {
				if !strings.Contains(seenSQL, w) {
					t.Errorf("SQL missing %q:\n%s", w, seenSQL)
				}
			}
			for _, a := range tc.avoidSQL {
				if strings.Contains(seenSQL, a) {
					t.Errorf("SQL unexpectedly contained %q:\n%s", a, seenSQL)
				}
			}
		})
	}
}

func TestPartitionCatalogCoverage(t *testing.T) {
	if !strings.Contains(objTablesSQL, "count(*)") || !strings.Contains(objTablesSQL, "inhparent") {
		t.Fatal("catalog does not count children outside selected schemas")
	}
}

func TestPartitionCoveragePropagates(t *testing.T) {
	root, mid := uint32(1), uint32(2)
	rows := []facts.ObjTable{
		{OID: root, Relkind: "p", ChildCount: 1},
		{OID: mid, ParentOID: &root, Relkind: "p", ChildCount: 2},
		{OID: 3, ParentOID: &mid, Relkind: "r", EstimatedBytes: 8192},
	}
	setObjTableSubtrees(rows)
	if !rows[0].Incomplete || !rows[1].Incomplete || rows[0].SubtreeBytes != 8192 {
		t.Fatal(rows)
	}
	rows = append(rows, facts.ObjTable{OID: 4, ParentOID: &mid, Relkind: "r", EstimatedBytes: 4096})
	setObjTableSubtrees(rows)
	if rows[0].Incomplete || rows[1].Incomplete || rows[0].SubtreeBytes != 12288 {
		t.Fatal(rows)
	}
}

func TestPartitionExactCandidates(t *testing.T) {
	tbl := facts.ObjTables{Rows: []facts.ObjTable{
		{OID: 1, Relkind: "r", PartitionRole: "none", SubtreeBytes: 999},
		{OID: 2, Relkind: "r", PartitionRole: "leaf", SubtreeBytes: 32, EstimatedRows: 50},
		{OID: 3, Relkind: "r", PartitionRole: "leaf", SubtreeBytes: 64, EstimatedRows: 20},
		{OID: 4, Relkind: "p", PartitionRole: "parent", SubtreeBytes: 96},
	}}
	for by, want := range map[string]uint32{"size": 3, "rows": 2} {
		sample := facts.ObjTables{Rows: slices.Clone(tbl.Rows)}
		rows := tableCandidates(&sample, facts.ObjTablesOptions{Partitioned: true, Exact: true, ExactBudget: 1, Limit: 1, By: by})
		if len(rows) != 2 || rows[0].OID != want {
			t.Fatalf("%s: %v", by, rows)
		}
	}
}

func TestPartitionMissingSizesNotFiltered(t *testing.T) {
	for _, q := range []string{objectTablesExactSQL, objectIndexesExactSQL} {
		if !strings.Contains(q, "order by 4 desc nulls last") {
			t.Fatal("missing sizes must sort last")
		}
		if strings.Contains(q, "where total is not null") || strings.Contains(q, "where bytes is not null") {
			t.Fatal("query silently drops unmeasured candidates")
		}
	}
}

func TestPartitionNullAndZero(t *testing.T) {
	if got := withoutMissing([]int64{0, 0, 3, 0}, []int{0, 3}); !slices.Equal(got, []int64{0, 3}) {
		t.Fatal(got)
	}
}
func TestPartitionIndexBudget(t *testing.T) {
	zero, used := int64(0), int64(42)
	o := facts.ObjIndexesOptions{Unused: true, Invalid: true, Exact: true, ExactBudget: 1, Limit: 1}
	rows := []facts.ObjIndex{{OID: 1, IdxScan: &used}, {OID: 2, IdxScan: &zero, IsReady: true, IsValid: true}, {OID: 3, IdxScan: &zero, EstimatedBytes: 1}, {OID: 4, IdxScan: &zero, EstimatedBytes: 99}}
	if got := o.SelectIndexes(slices.Clone(rows), false); len(got) != 2 || got[0].OID != 4 {
		t.Fatal(got)
	}
	if got := o.SelectIndexes(rows, true); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestPartitionEdgeDomain(t *testing.T) {
	for _, want := range []string{"parent.relkind = 'p'", "child.relkind in ('r','p')", "from partition_edges group by inhparent", "join partition_edges edge"} {
		if !strings.Contains(objTablesSQL, want) {
			t.Errorf("unmatched partition edge domain: %s", want)
		}
	}
}

func TestChildTargetBeforeLimit(t *testing.T) {
	query, _, ok := strings.Cut(tableInfoCatalog, "limit 1")
	for _, name := range []string{"ns.nspname", "d.relname"} {
		if !ok || !strings.Contains(query, name+`::text collate "C" ~ '^[ -~]+$'`) {
			t.Fatalf("child selection must skip unsafe %s before LIMIT", name)
		}
	}
}

func TestObjSummaryExcludesOrdinaryInheritance(t *testing.T) {
	if !strings.Contains(objSummarySQL, "case when c.relispartition") {
		t.Error("summary must restrict parent lookup to declarative partitions")
	}
}

func TestTopObjectsIgnoreParentPages(t *testing.T) {
	for _, tc := range []struct {
		sql  string
		uses int
	}{{objectTablesEstSQL, 2}, {objectTablesExactSQL, 1}} {
		if strings.Count(tc.sql, "case when c.relkind = 'p' then 0 else c.relpages::bigint end") != tc.uses {
			t.Errorf("partition parent pages must be zero in heap and candidate ordering: %s", tc.sql)
		}
	}
}
