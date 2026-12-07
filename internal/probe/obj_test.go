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
	if objBudget(0) != 20 || objBudget(-1) != 20 || objBudget(7) != 7 {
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
	pred, args = objTargetPredicate("IDX_One", "n.nspname::text", "c.relname::text", 3)
	if pred != " and c.relname::text = $3" || !slices.Equal(argsAsStrings(args), []string{"idx_one"}) {
		t.Fatalf("unqualified = (%q, %#v)", pred, args)
	}
	pred, args = objTargetPredicate(`"Sales.Q1"."MixCase"`, "n.nspname::text", "c.relname::text", 2)
	if pred != " and n.nspname::text = $2 and c.relname::text = $3" || !slices.Equal(argsAsStrings(args), []string{"Sales.Q1", "MixCase"}) {
		t.Fatalf("quoted qualified = (%q, %#v)", pred, args)
	}
	pred, args = objTargetPredicate("bad target", "n.nspname::text", "c.relname::text", 1)
	if !strings.Contains(pred, "|| '.' ||") || !slices.Equal(argsAsStrings(args), []string{"bad target"}) {
		t.Fatalf("fallback = (%q, %#v)", pred, args)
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
