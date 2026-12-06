package report

import (
	"bytes"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"io"
	"strings"
	"testing"
)

func TestObjIndexDetailLayout(t *testing.T) {
	def := "CREATE INDEX idx ON public.tbl USING btree (id)"
	d := facts.ObjIndexDetail{Status: facts.StatusOK, Target: "public.idx", Rows: []facts.ObjIndexDetailRow{{OID: 1, Schema: "public", Name: "idx", TableSchema: "public", TableName: "tbl", TableOID: 2, AccessMethod: "btree", EstimatedBytes: 8192, IsValid: true, IsReady: true, IsLive: true, IndexDef: &def}}}
	for _, standby := range []bool{false, true} {
		t.Run(map[bool]string{false: "primary", true: "standby"}[standby], func(t *testing.T) {
			d.Standby = standby
			r := New("obj.indexes", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
			r.SetObjIndexDetail(d)
			if r.slots != nil || r.layout == nil {
				t.Fatal("wrong layout")
			}
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{"INDEX DETAIL", "public.idx oid=1", "table=public.tbl oid=2", "estimated=8192 bytes", "exact=-", "seq_scan=", "idx_scan=", "INDEX DEFINITION", "CREATE INDEX idx"} {
				if !strings.Contains(b.String(), text) {
					t.Errorf("missing %q in %s", text, b.String())
				}
			}
			if standby && !strings.Contains(b.String(), "NULL (standby)") {
				t.Fatal(b.String())
			}
		})
	}
}

func TestObjIndexDetailPreservesLongDefinitionAndWhitespace(t *testing.T) {
	def := "CREATE INDEX idx_long_expr ON public.orders USING btree (customer_id, created_at) WHERE status = 'open  gap' AND notes IS NOT NULL"
	d := facts.ObjIndexDetail{Status: facts.StatusOK, Target: "public.idx_long_expr", Rows: []facts.ObjIndexDetailRow{{
		OID: 1, Schema: "public", Name: "idx_long_expr", TableSchema: "public", TableName: "orders", TableOID: 2,
		AccessMethod: "btree", EstimatedBytes: 8192, IsValid: true, IsReady: true, IsLive: true, IndexDef: &def,
	}}}
	r := New("obj.indexes", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
	r.SetObjIndexDetail(d)
	var b bytes.Buffer
	t.Setenv("COLUMNS", "200")
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), def) {
		t.Fatalf("long IndexDef clipped or whitespace-corrupted:\n%s", b.String())
	}
}

func TestObjIndexDetailEmptyLayoutSnapshot(t *testing.T) {
	r := New("obj.indexes", facts.Context{}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	r.SetObjIndexDetail(facts.ObjIndexDetail{Status: facts.StatusOK, Target: "missing"})
	var b bytes.Buffer
	if err := r.layout(r, &b); err != nil {
		t.Fatal(err)
	}
	const want = "\n[INDEX DETAIL]\n  +- target=missing\n  +- no matching index in the searched schema scope\n"
	if b.String() != want {
		t.Fatalf("got %q want %q", b.String(), want)
	}
}

type indexDetailFailWriter struct{}

func (indexDetailFailWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestObjIndexDetailWriterError(t *testing.T) {
	r := &Report{}
	r.SetObjIndexDetail(facts.ObjIndexDetail{Status: facts.StatusOK})
	if r.layout(r, indexDetailFailWriter{}) == nil {
		t.Fatal("lost writer error")
	}
}

func TestObjIndexDetailPartialAndAmbiguousLayout(t *testing.T) {
	for _, d := range []facts.ObjIndexDetail{
		{Status: facts.StatusOK, ExactPartial: true, ExactError: "lock timeout", DefError: "permission denied"},
		{Status: facts.StatusOK, Candidates: []facts.ObjIndex{{Schema: "a", Name: "i"}, {Schema: "b", Name: "i"}}},
		{Status: facts.StatusSkipped, Reason: "canceled"},
	} {
		r := &Report{}
		r.SetObjIndexDetail(d)
		var b bytes.Buffer
		if err := r.layout(r, &b); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{d.ExactError, d.DefError, d.Reason} {
			if !strings.Contains(b.String(), s) {
				t.Fatal(b.String())
			}
		}
		if len(d.Candidates) > 1 && !strings.Contains(b.String(), "b.i") {
			t.Fatal(b.String())
		}
	}
}
