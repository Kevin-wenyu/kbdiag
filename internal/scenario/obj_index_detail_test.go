package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestCollectObjIndexDetailResolution(t *testing.T) {
	candidates := []facts.ObjIndex{
		{OID: 1, Schema: "a", Name: "idx", TableSchema: "a", TableName: "orders"},
		{OID: 2, Schema: "b", Name: "idx", TableSchema: "b", TableName: "orders"},
		{OID: 3, Schema: "b", Name: "other"},
	}
	for _, tc := range []struct {
		target         string
		matches, calls int
	}{
		{"missing", 0, 0}, {"idx", 2, 0}, {"a.idx", 1, 1}, {`"b"."idx"`, 1, 1},
	} {
		t.Run(tc.target, func(t *testing.T) {
			calls, listCalls := 0, 0
			list, d := collectObjIndexDetail(context.Background(), tc.target, facts.ObjIndexesOptions{AllSchemas: true, Exact: true, Limit: 1, Unused: true, Invalid: true},
				func(o facts.ObjIndexesOptions) facts.ObjIndexes {
					listCalls++
					if o.Exact || o.Limit != 0 || o.Unused || o.Invalid || !o.AllSchemas || o.Target != tc.target {
						t.Fatalf("resolution options: %+v", o)
					}
					return facts.ObjIndexes{Status: facts.StatusOK, Rows: candidates}
				}, func(oid uint32, exact bool) facts.ObjIndexDetail {
					calls++
					if !exact {
						t.Fatal("exact not forwarded")
					}
					n := int64(8192)
					return facts.ObjIndexDetail{Status: facts.StatusOK, Exact: true, Rows: []facts.ObjIndexDetailRow{{OID: oid, ExactBytes: &n, IsValid: true, IsReady: true, IsLive: true}}}
				})
			if calls != tc.calls || listCalls != 1 || len(list.Rows) != tc.matches || d.Status != facts.StatusOK {
				t.Fatalf("calls=%d list=%+v detail=%+v", calls, list, d)
			}
			if calls == 0 {
				if len(d.Rows) != 0 || d.Rows == nil {
					t.Fatalf("missing/ambiguous rows=%#v", d.Rows)
				}
				r := ObjIndexDetail(objContext(), tc.target, list, d)
				if r.Verdict != rule.VerdictUNKNOWN || report.ExitCode(r.Verdict) != 3 {
					t.Fatalf("verdict=%s", r.Verdict)
				}
				if tc.matches > 1 {
					for _, s := range []string{"a.idx", "b.idx", "oid=1", "oid=2"} {
						if !strings.Contains(r.Findings[0].Symptom, s) {
							t.Fatalf("candidate %s missing: %+v", s, r.Findings)
						}
					}
				}
			} else if list.ExactComputed != 1 || !list.Exact || list.Rows[0].ExactBytes == nil || *list.Rows[0].ExactBytes != 8192 {
				t.Fatalf("projection: %+v", list)
			}
		})
	}
}

func TestCollectObjIndexDetailPartial(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "invalid"}[invalid], func(t *testing.T) {
			list, d := collectObjIndexDetail(context.Background(), "idx", facts.ObjIndexesOptions{Exact: true},
				func(facts.ObjIndexesOptions) facts.ObjIndexes {
					return facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{{OID: 1, Name: "idx"}}}
				},
				func(uint32, bool) facts.ObjIndexDetail {
					return facts.ObjIndexDetail{Status: facts.StatusOK, Exact: true, ExactPartial: true, ExactError: "lock timeout", DefError: "definition timeout", Rows: []facts.ObjIndexDetailRow{{OID: 1, Name: "idx", IsValid: !invalid, IsReady: true, IsLive: true}}}
				})
			if list.Status != facts.StatusOK || !list.Partial || len(list.Rows) != 1 || len(d.Rows) != 1 || list.Rows[0].ExactBytes != nil || list.ExactComputed != 0 {
				t.Fatalf("partial lost data: %+v %+v", list, d)
			}
			r := ObjIndexDetail(objContext(), "idx", list, d)
			want := rule.VerdictUNKNOWN
			if invalid {
				want = rule.VerdictWARN
			}
			if r.Verdict != want || len(r.Data[facts.ObjIndexDetailID].Rows) != 1 {
				t.Fatalf("partial report=%+v", r)
			}
		})
	}
}

func TestCollectObjIndexDetailScopeAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		opts      facts.ObjIndexesOptions
		status    facts.Status
		wantCalls int
	}{
		{"schema", context.Background(), facts.ObjIndexesOptions{Schemas: []string{"sales"}}, facts.StatusOK, 1},
		{"scope conflict", context.Background(), facts.ObjIndexesOptions{Schemas: []string{"sales"}, AllSchemas: true}, facts.StatusSkipped, 0},
		{"source error", context.Background(), facts.ObjIndexesOptions{}, facts.StatusError, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			list, d := collectObjIndexDetail(tc.ctx, "idx", tc.opts, func(o facts.ObjIndexesOptions) facts.ObjIndexes {
				calls++
				if tc.name == "schema" && (len(o.Schemas) != 1 || o.Schemas[0] != "sales" || o.AllSchemas) {
					t.Fatalf("scope=%+v", o)
				}
				return facts.ObjIndexes{Status: tc.status, Reason: "source error"}
			}, func(uint32, bool) facts.ObjIndexDetail {
				t.Fatal("unexpected detail query")
				return facts.ObjIndexDetail{}
			})
			if calls != tc.wantCalls || d.Status != tc.status || list.Status != tc.status {
				t.Fatalf("calls=%d list=%+v detail=%+v", calls, list, d)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, d := collectObjIndexDetail(ctx, "idx", facts.ObjIndexesOptions{}, func(facts.ObjIndexesOptions) facts.ObjIndexes {
		t.Fatal("query after cancellation")
		return facts.ObjIndexes{}
	}, nil)
	if d.Status != facts.StatusSkipped {
		t.Fatalf("canceled=%+v", d)
	}
}

func TestObjIndexDetailJSONEmptyAndStandby(t *testing.T) {
	for _, standby := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "standby"}[standby], func(t *testing.T) {
			d := facts.ObjIndexDetail{Status: facts.StatusOK, Standby: standby, Target: "idx"}
			if standby {
				d.Rows = []facts.ObjIndexDetailRow{{OID: 1, Name: "idx", IsValid: true, IsReady: true, IsLive: true}}
			}
			r := ObjIndexDetail(objContext(), "idx", facts.ObjIndexes{Status: facts.StatusOK}, d)
			var b bytes.Buffer
			if err := r.WriteJSON(&b); err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Data map[string]struct {
					Status string
					Rows   [][]any
				}
			}
			if err := json.Unmarshal(b.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			p := doc.Data[facts.ObjIndexDetailID]
			if p.Status != "ok" || p.Rows == nil {
				t.Fatalf("JSON contract: %s", b.String())
			}
			if !standby {
				if len(p.Rows) != 0 || r.Verdict != rule.VerdictUNKNOWN {
					t.Fatalf("missing: %s", b.String())
				}
			} else {
				for _, idx := range []int{11, 12, 13, 14, 15} {
					if p.Rows[0][idx] != nil {
						t.Fatalf("counter %d is not NULL: %s", idx, b.String())
					}
				}
			}
		})
	}
}

func TestCollectObjIndexDetailEstimateAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(map[bool]string{false: "estimate", true: "canceled after resolution"}[canceled], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			list, d := collectObjIndexDetail(ctx, "idx", facts.ObjIndexesOptions{}, func(facts.ObjIndexesOptions) facts.ObjIndexes {
				if canceled {
					cancel()
				}
				return facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{{OID: 1, Name: "idx"}}}
			}, func(oid uint32, exact bool) facts.ObjIndexDetail {
				calls++
				if oid != 1 || exact {
					t.Fatalf("oid=%d exact=%t", oid, exact)
				}
				return facts.ObjIndexDetail{Status: facts.StatusOK, Rows: []facts.ObjIndexDetailRow{{OID: oid}}}
			})
			if canceled {
				if calls != 0 || d.Status != facts.StatusSkipped {
					t.Fatalf("query after cancel: %+v", d)
				}
			} else if calls != 1 || list.Exact || list.ExactComputed != 0 || list.Rows[0].ExactBytes != nil {
				t.Fatalf("estimate projection: %+v", list)
			}
		})
	}
}

func TestObjIndexDetailEmptyJSONSnapshot(t *testing.T) {
	r := ObjIndexDetail(objContext(), "missing", facts.ObjIndexes{Status: facts.StatusOK}, facts.ObjIndexDetail{Status: facts.StatusOK})
	raw, err := json.Marshal(r.Data[facts.ObjIndexDetailID])
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"status":"ok","reason":null,"columns":["oid","schema","index_name","table_schema","table_name","table_oid","access_method","tablespace","estimated_bytes","exact_bytes","estimated_rows","idx_scan","idx_tup_read","idx_tup_fetch","table_seq_scan","table_idx_scan","is_primary","is_unique","is_valid","is_ready","is_live","stats_reset","indexdef"],"rows":[],"truncated":0}`
	if string(raw) != want {
		t.Fatalf("JSON snapshot:\n%s\nwant:\n%s", raw, want)
	}
}

func TestObjIndexDetailGolden(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	c := objContext()
	list := facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{
		{OID: 201, Schema: "public", Name: "orders_created_idx", TableSchema: "public", TableName: "orders", EstimatedBytes: 2 << 20, IdxScan: i64(1200), IsValid: true, IsReady: true, IsLive: true},
	}}
	detail := facts.ObjIndexDetail{Status: facts.StatusOK, Rows: []facts.ObjIndexDetailRow{
		{OID: 201, Schema: "public", Name: "orders_created_idx", TableSchema: "public", TableName: "orders", TableOID: 101, AccessMethod: "btree", EstimatedBytes: 2 << 20, EstimatedRows: 50000, IdxScan: i64(1200), IdxTupRead: i64(4500), IdxTupFetch: i64(4000), TableSeqScan: i64(10), TableIdxScan: i64(1200), IsValid: true, IsReady: true, IsLive: true, IndexDef: str("CREATE INDEX orders_created_idx ON public.orders USING btree (created_at)")},
	}}
	assertGolden(t, "obj_index_detail", ObjIndexDetail(c, "public.orders_created_idx", list, detail))
}
