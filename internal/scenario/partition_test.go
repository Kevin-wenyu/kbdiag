package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestPartitionLockTarget(t *testing.T) {
	c := facts.Context{Host: "db-b", Port: 55432, Endpoint: "db-b:55432", Database: "ops", User: "ro", SSLMode: "require"}
	r := TopObjects(c, facts.ObjectTables{Status: facts.StatusSkipped, Reason: "55P03"}, facts.ObjectIndexes{Status: facts.StatusOK}, TopObjectsOptions{})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-h 'db-b'", "-p 55432", "-U 'ro'", "-d 'ops'", "--sslmode 'require'", " lock"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %s: %s", want, b.String())
		}
	}
	if r.Verdict != rule.VerdictUNKNOWN {
		t.Fatal(r.Verdict)
	}
}

func TestPartitionPermissionFailure(t *testing.T) {
	for _, reason := range []string{"42501", "NULL size"} {
		r := TopObjects(objContext(), facts.ObjectTables{Status: facts.StatusError, Reason: reason}, facts.ObjectIndexes{Status: facts.StatusOK}, TopObjectsOptions{})
		if r.Verdict != rule.VerdictUNKNOWN {
			t.Fatal(r.Verdict)
		}
	}
}

func TestPartitionScopeJSON(t *testing.T) {
	r := ObjTables(objContext(), facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{{OID: 1, Relkind: "p", PartitionRole: "parent", Name: "orders", Schema: "sales"}}}, ObjTablesOptions{Schemas: []string{"sales"}})
	var b bytes.Buffer
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "subtree_scope") {
		t.Fatal(b.String())
	}
}

func TestPartitionIncompleteBelowLimit(t *testing.T) {
	r := ObjTables(objContext(), facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{
		{OID: 2, SubtreeBytes: 200},
		{OID: 1, Schema: "sales", Name: "orders", Relkind: "p", PartitionRole: "parent", Incomplete: true},
	}}, ObjTablesOptions{Schemas: []string{"sales"}, Limit: 1})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if r.Verdict != rule.VerdictUNKNOWN || !strings.Contains(b.String(), "incomplete") {
		t.Fatal(b.String())
	}
}

func TestPartitionChildTarget(t *testing.T) {
	c := facts.Context{Endpoint: "db-b:55432", Host: "db-b", Port: 55432, Database: "ops", User: "ro"}
	childSchema, childName := "history", "Q 1"
	r, _ := Table(c, facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{
		{Relkind: "p", Schemaname: "sales", Relname: "orders", ChildSchema: &childSchema, ChildName: &childName},
	}}, facts.TableSizes{}, facts.TableStats{}, facts.TableIndexes{}, facts.FreezeLimits{}, facts.VacuumSettings{})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-h 'db-b'", "-d 'ops'", `'"history"."Q 1"'`} {
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
}

func TestPartitionMissingSizes(t *testing.T) {
	r := TopObjects(objContext(), facts.ObjectTables{Status: facts.StatusOK, Exact: true, Missing: 1, Rows: []facts.ObjectTable{{Relname: "zero"}}}, facts.ObjectIndexes{Status: facts.StatusOK, Exact: true, Missing: 2}, TopObjectsOptions{Limit: 1})
	if r.Verdict != rule.VerdictUNKNOWN || len(r.Data[facts.ObjectTablesID].Rows) != 1 || r.Data[facts.ObjectIndexesID].Meta["missing"] != 2 {
		t.Fatal(r)
	}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "zero") || !strings.Contains(b.String(), "missing=1") || !strings.Contains(b.String(), "missing=2") {
		t.Fatal(b.String())
	}
}

func TestPartitionScopeOnlyAndDeniedTarget(t *testing.T) {
	tbs := facts.ObjTables{Status: facts.StatusOK, Rows: []facts.ObjTable{{OID: 17, Relkind: "p", Name: "orders", Schema: "sales", PartitionRole: "parent", Incomplete: true, SchemaDenied: true}}}
	r := ObjTables(objContext(), tbs, ObjTablesOptions{Schemas: []string{"sales"}})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "scope only") || strings.Contains(b.String(), "drill one table") || r.Verdict != rule.VerdictUNKNOWN {
		t.Fatal(b.String())
	}
	meta := r.Data[facts.ObjTablesID].Meta
	ids, ok := meta["visible_incomplete_oids"].([]uint32)
	if !ok || len(ids) != 1 || ids[0] != 17 || meta["incomplete_subtrees"] != 1 {
		t.Fatal(meta)
	}
}

func TestPartitionReviewMetadata(t *testing.T) {
	r := TopObjects(objContext(), facts.ObjectTables{Status: facts.StatusOK}, facts.ObjectIndexes{Status: facts.StatusOK, Missing: 1}, TopObjectsOptions{})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if r.Verdict != rule.VerdictUNKNOWN || r.Data[facts.ObjectIndexesID].Meta["missing"] != 1 || !strings.Contains(b.String(), "estimate candidates=1 missing=1") {
		t.Error(b.String())
	}
	rt := ObjTables(objContext(), facts.ObjTables{Status: facts.StatusOK}, ObjTablesOptions{})
	if schemas, ok := rt.Data[facts.ObjTablesID].Meta["schemas"].([]string); !ok || schemas == nil || len(schemas) != 0 {
		t.Error("expected empty schema array")
	}
}

func TestPartitionTableEstimateGap(t *testing.T) {
	r := TopObjects(objContext(), facts.ObjectTables{Status: facts.StatusOK, Missing: 1, Rows: []facts.ObjectTable{{Relname: "zero"}}}, facts.ObjectIndexes{Status: facts.StatusOK}, TopObjectsOptions{})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if r.Verdict != rule.VerdictUNKNOWN || !strings.Contains(b.String(), "estimate candidates=2 missing=1") || !strings.Contains(b.String(), "zero") {
		t.Fatal(b.String())
	}
}

func TestExactSelectionAtDisplay(t *testing.T) {
	tables := ObjTables(objContext(), facts.ObjTables{Status: facts.StatusOK, Exact: true, Rows: []facts.ObjTable{{Name: "plain"}, {PartitionRole: "leaf", Name: "leaf"}}}, ObjTablesOptions{Partitioned: true})
	indexes := ObjIndexes(objContext(), facts.ObjIndexes{Status: facts.StatusOK, Exact: true, Rows: []facts.ObjIndex{{IsReady: true, IsValid: true}, {Name: "broken"}}}, ObjIndexesOptions{Invalid: true})
	if len(tables.Data[facts.ObjTablesID].Rows) != 1 || len(indexes.Data[facts.ObjIndexesID].Rows) != 1 {
		t.Fatal("exact measurements bypassed display filters")
	}
}

func TestNextFollowsInvalidIndexBeyondLimit(t *testing.T) {
	r := ObjIndexes(objContext(), facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{
		{Name: "large", Schema: "public", TableSchema: "public", TableName: "wrong", IsValid: true, IsReady: true, EstimatedBytes: 9999},
		{Name: "bad", Schema: "public", TableSchema: "public", TableName: "owner"},
	}}, ObjIndexesOptions{Limit: 1})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	_, next, _ := strings.Cut(b.String(), "NEXT\n")
	if !strings.Contains(next, `"bad"`) || !strings.Contains(next, `"owner"`) || strings.Contains(next, "wrong") || strings.Count(next, "kbdiag ") != 2 {
		t.Fatal(b.String())
	}
}

func TestReviewIndexScope(t *testing.T) {
	for _, o := range []ObjIndexesOptions{{AllSchemas: true}, {Schemas: []string{"sys_catalog"}}, {Schemas: []string{"sys_catalog", "销售"}}} {
		r := ObjIndexes(objContext(), facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{{Schema: "sys_catalog", Name: "bad", TableSchema: "sys_catalog", TableName: "owner"}}}, o)
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		_, next, _ := strings.Cut(b.String(), "NEXT\n")
		want := "--all-schemas"
		if !o.AllSchemas {
			want = "--schema 'sys_catalog'"
		}
		if !strings.Contains(next, want) {
			t.Fatal(next)
		}
	}
}

func TestReviewSQLIdentity(t *testing.T) {
	id := int64(7)
	db := "销售 库"
	user := "审'计"
	for _, unsafe := range []bool{false, true} {
		if unsafe {
			user = "审\n计"
		}
		r := Top(objContext(), facts.SQLTop{Status: facts.StatusOK, Rows: []facts.Statement{{QueryID: &id, Datname: &db, Username: &user}}}, TopOptions{By: "time"})
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		if unsafe && strings.Contains(b.String(), "sql show") || !unsafe && (!strings.Contains(b.String(), "--sql-db='销售 库'") || !strings.Contains(b.String(), "--sql-user='审'\\''计'")) {
			t.Fatal(b.String())
		}
	}
}
