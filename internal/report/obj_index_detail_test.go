package report

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestObjIndexDetailLayout(t *testing.T) {
	def := "CREATE INDEX idx ON public.tbl USING btree (id)"
	d := facts.ObjIndexDetail{Status: facts.StatusOK, Target: "public.idx", Rows: []facts.ObjIndexDetailRow{{OID: 1, Schema: "public", Name: "idx", TableSchema: "public", TableName: "tbl", TableOID: 2, AccessMethod: "btree", EstimatedBytes: 8192, IsValid: true, IsReady: true, IsLive: true, IndexDef: &def}}}
	for _, standby := range []bool{false, true} {
		t.Run(map[bool]string{false: "primary", true: "standby"}[standby], func(t *testing.T) {
			d.Standby = standby
			r := New("obj.indexes", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
			r.SetObjIndexDetail(d)
			if r.slots != nil || r.constitution == nil {
				t.Fatal("wrong layout")
			}
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{"INDEX DETAIL", "public.idx oid=1", "public.tbl oid=2", "estimated=8192 bytes", "exact=-", "seq_scan=", "idx_scan=", "INDEX DEFINITION", "CREATE INDEX idx", `kbdiag object table '"public"."tbl"'`} {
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
	def := "CREATE INDEX 索引_long_expr ON public.orders USING btree (customer_id, created_at) WHERE status = 'open  gap' AND notes IS NOT NULL"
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
	t.Setenv("COLUMNS", "60")
	b.Reset()
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(b.String(), "INDEX DEFINITION\n")
	body, _, _ = strings.Cut(body, "\n\n")
	if !strings.Contains(strings.ReplaceAll(body, "\n    ", ""), def) {
		t.Fatal(b.String())
	}

}

func TestObjIndexDetailEmptyLayoutSnapshot(t *testing.T) {
	t.Setenv("COLUMNS", "")
	r := New("obj.indexes", facts.Context{}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	r.SetObjIndexDetail(facts.ObjIndexDetail{Status: facts.StatusOK, Target: "missing"})
	var b bytes.Buffer
	if err := r.constitution(r, &b); err != nil {
		t.Fatal(err)
	}
	const want = "\nINDEX DETAIL\n  target=missing\n  no matching index in the searched schema scope\n"
	if !strings.HasSuffix(b.String(), want) {
		t.Fatalf("got %q want %q", b.String(), want)
	}
}

type indexDetailFailWriter struct{}

func (indexDetailFailWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestObjIndexDetailWriterError(t *testing.T) {
	r := &Report{}
	r.SetObjIndexDetail(facts.ObjIndexDetail{Status: facts.StatusOK})
	if r.constitution(r, indexDetailFailWriter{}) == nil {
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
		if err := r.constitution(r, &b); err != nil {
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

func TestObjIndexDetailNextOwningTableVariants(t *testing.T) {
	t.Setenv("COLUMNS", "")
	// Non-default database preserved in NEXT when endpoint is unset; parent/leaf use TableSchema/TableName.
	r := New("obj.indexes", facts.Context{Database: "kbdiag_lab_shop"}, rule.Result{Verdict: rule.VerdictOK})
	r.SetObjIndexDetail(facts.ObjIndexDetail{
		Status: facts.StatusOK,
		Target: "idx_part_parent",
		Rows: []facts.ObjIndexDetailRow{{
			OID: 10, Schema: "sales", Name: "idx_part_parent",
			TableSchema: "sales", TableName: "orders_part", TableOID: 11, AccessMethod: "btree",
		}},
	})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `kbdiag object table -d kbdiag_lab_shop '"sales"."orders_part"'`) {
		t.Fatalf("missing owning-table NEXT:\n%s", b.String())
	}

	// Ambiguous match emits no owning-table NEXT.
	amb := New("obj.indexes", facts.Context{Database: "test"}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	amb.SetObjIndexDetail(facts.ObjIndexDetail{
		Status: facts.StatusOK, Target: "idx_dup",
		Candidates: []facts.ObjIndex{{Schema: "s1", Name: "idx_dup", TableSchema: "s1", TableName: "t1"}, {Schema: "s2", Name: "idx_dup", TableSchema: "s2", TableName: "t2"}},
	})
	b.Reset()
	if err := amb.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "kbdiag object table") {
		t.Fatalf("ambiguous index should not emit owning-table NEXT:\n%s", b.String())
	}

	// Non-ASCII owning table falls back to JSON guidance instead of broken command.
	nonASCII := New("obj.indexes", facts.Context{Database: "test"}, rule.Result{Verdict: rule.VerdictOK})
	nonASCII.SetObjIndexDetail(facts.ObjIndexDetail{
		Status: facts.StatusOK, Target: "idx_cn",
		Rows: []facts.ObjIndexDetailRow{{OID: 12, Schema: "public", Name: "idx_cn", TableSchema: "public", TableName: "订单表"}},
	})
	b.Reset()
	if err := nonASCII.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "kbdiag object table") || !strings.Contains(b.String(), "--json") {
		t.Fatalf("expected --json fallback for non-ASCII owning table:\n%s", b.String())
	}
}

// Reject a non-progressing write before a regression can hang the test.
type definitionBuffer struct{ bytes.Buffer }

func (b *definitionBuffer) Write(p []byte) (int, error) {
	if len(bytes.TrimSpace(p)) == 0 {
		return 0, io.ErrNoProgress
	}
	return b.Buffer.Write(p)
}

func TestIndexDefinitionTinyWidth(t *testing.T) {
	const def = "索引_订单表_客户编号 ON 销售.订单 (编号)"
	var b definitionBuffer
	if err := writeDefinition(&b, strings.Repeat(" ", 20), "索引", 20); err != nil || strings.Join(strings.Fields(b.String()), "") != "索引" {
		t.Fatalf("no room for first rune: %q, %v", b.String(), err)
	}
	for width := 1; width <= 5; width++ {
		var b definitionBuffer
		if err := writeDefinition(&b, "  ", def, width); err != nil {
			t.Fatalf("width=%d: %v", width, err)
		}
		if got := strings.ReplaceAll(strings.TrimSuffix(b.String(), "\n"), "\n    ", ""); got != "  "+def {
			t.Fatal(got)
		}
	}
}
