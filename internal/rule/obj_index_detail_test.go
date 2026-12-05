package rule

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"strings"
	"testing"
)

func TestObjIndexDrill(t *testing.T) {
	valid := facts.ObjIndexDetailRow{OID: 1, Schema: "public", Name: "idx", IsValid: true, IsReady: true, IsLive: true}
	for _, tc := range []struct {
		name   string
		change func(*facts.ObjIndexDetail)
		want   Verdict
		id     string
	}{
		{"healthy", func(d *facts.ObjIndexDetail) {}, VerdictOK, ""},
		{"standby", func(d *facts.ObjIndexDetail) { d.Standby = true }, VerdictOK, ""},
		{"zero_scans", func(d *facts.ObjIndexDetail) { z := int64(0); d.Rows[0].IdxScan = &z }, VerdictOK, ""},
		{"invalid", func(d *facts.ObjIndexDetail) { d.Rows[0].IsValid = false }, VerdictWARN, "obj.index_invalid"},
		{"not_ready", func(d *facts.ObjIndexDetail) { d.Rows[0].IsReady = false }, VerdictWARN, "obj.index_invalid"},
		{"not_live", func(d *facts.ObjIndexDetail) { d.Rows[0].IsLive = false }, VerdictWARN, "obj.index_invalid"},
		{"partial", func(d *facts.ObjIndexDetail) { d.ExactPartial = true; d.ExactError = "lock timeout" }, VerdictUNKNOWN, "obj.index_exact_partial"},
		{"partial_invalid", func(d *facts.ObjIndexDetail) { d.ExactPartial = true; d.Rows[0].IsValid = false }, VerdictWARN, "obj.index_invalid"},
		{"definition_missing", func(d *facts.ObjIndexDetail) { d.DefError = "timeout" }, VerdictUNKNOWN, "obj.index_definition_unavailable"},
		{"not_found", func(d *facts.ObjIndexDetail) { d.Rows = nil }, VerdictUNKNOWN, "obj.index_not_found"},
		{"failed", func(d *facts.ObjIndexDetail) { d.Status = facts.StatusError; d.Rows = nil }, VerdictUNKNOWN, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := facts.ObjIndexDetail{Status: facts.StatusOK, Rows: []facts.ObjIndexDetailRow{valid}}
			tc.change(&d)
			r := ObjIndexDrill("idx", facts.ObjIndexes{Status: facts.StatusOK}, d)
			if r.Verdict != tc.want {
				t.Fatalf("%+v", r)
			}
			if tc.id != "" && (len(r.Findings) == 0 || r.Findings[0].ID != tc.id) {
				t.Fatalf("%+v", r)
			}
			for _, f := range r.Findings {
				if tc.want == VerdictUNKNOWN && f.Level != LevelOK {
					t.Fatalf("unknown finding level %s", f.Level)
				}
			}
			if tc.want == VerdictUNKNOWN {
				if got := Merge(r, Result{Verdict: VerdictFAIL, Findings: []Finding{{Level: LevelFAIL}}}); got.Verdict != VerdictFAIL {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestObjIndexDrillAmbiguous(t *testing.T) {
	d := facts.ObjIndexDetail{Status: facts.StatusOK, Candidates: []facts.ObjIndex{{OID: 1, Schema: "a", Name: "idx", TableSchema: "a", TableName: "tbl"}, {OID: 2, Schema: "b", Name: "idx", TableSchema: "b", TableName: "tbl"}}}
	r := ObjIndexDrill("idx", facts.ObjIndexes{Status: facts.StatusOK}, d)
	if r.Verdict != VerdictUNKNOWN || len(r.Findings) != 1 || r.Findings[0].ID != "obj.index_ambiguous" {
		t.Fatal(r)
	}
	for _, text := range []string{"a.idx (a.tbl, oid=1)", "b.idx (b.tbl, oid=2)", "<schema>.<name>"} {
		if !strings.Contains(r.Findings[0].Symptom, text) {
			t.Fatal(r)
		}
	}
}
