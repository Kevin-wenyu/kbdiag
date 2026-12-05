package facts

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestObjIndexDetailRowContract(t *testing.T) {
	space, reset, def := "pg_default", "2026-12-01", "CREATE INDEX i ON t (id)"
	size, scan := int64(16384), int64(7)
	row := ObjIndexDetailRow{OID: 42, Schema: "public", Name: "i", TableSchema: "public", TableName: "t", TableOID: 24, AccessMethod: "btree", Tablespace: &space, EstimatedBytes: 8192, ExactBytes: &size, EstimatedRows: 100, IdxScan: &scan, IdxTupRead: &scan, IdxTupFetch: &scan, TableSeqScan: &scan, TableIdxScan: &scan, IsPrimary: true, IsUnique: true, IsValid: true, IsReady: true, IsLive: true, StatsReset: &reset, IndexDef: &def}
	values := row.Row()
	if len(values) != len(ObjIndexDetailColumns) {
		t.Fatalf("columns=%d values=%d", len(ObjIndexDetailColumns), len(values))
	}
	want := []any{uint32(42), "public", "i", "public", "t", uint32(24), "btree", &space, int64(8192), &size, int64(100), &scan, &scan, &scan, &scan, &scan, true, true, true, true, true, &reset, &def}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("row order=%#v", values)
	}
	raw, err := json.Marshal(ObjIndexDetailRow{}.Row())
	if err != nil {
		t.Fatal(err)
	}
	var got []any
	if err = json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{7, 9, 11, 12, 13, 14, 15, 21, 22} {
		if got[i] != nil {
			t.Fatalf("%s=%v, want null", ObjIndexDetailColumns[i], got[i])
		}
	}
}
