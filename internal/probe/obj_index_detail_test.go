package probe

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
)

func TestObjIndexDetailByOID(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		exact, standby, missing, nulls     bool
		profileError, exactError, defError string
	}{
		{name: "primary estimate"},
		{name: "primary exact", exact: true},
		{name: "standby null counters", standby: true, exact: true},
		{name: "nullable primary", nulls: true},
		{name: "missing", missing: true, exact: true},
		{name: "profile error", profileError: "42501", exact: true},
		{name: "exact privilege", exact: true, exactError: "42501"},
		{name: "exact timeout", exact: true, exactError: "55P03"},
		{name: "definition timeout", defError: "55P03"},
		{name: "both optional fail", exact: true, exactError: "57014", defError: "42501"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var profileCalls, exactCalls, defCalls atomic.Int32
			x := indexDetailTestConn(t, func(b *pgproto3.Backend, q string) {
				switch {
				case strings.Contains(q, "pg_relation_size(c.oid)"):
					exactCalls.Add(1)
					if tc.exactError != "" {
						b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: tc.exactError, Message: "exact denied"})
						return
					}
					indexDetailTestRows(b, []uint32{20}, [][]string{{"16384"}})
				case strings.Contains(q, "pg_get_indexdef(c.oid)"):
					defCalls.Add(1)
					if tc.defError != "" {
						b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: tc.defError, Message: "definition denied"})
						return
					}
					indexDetailTestRows(b, []uint32{25}, [][]string{{"CREATE INDEX a_idx ON public.t USING btree (id)"}})
				case strings.Contains(q, "from sys_index i"):
					profileCalls.Add(1)
					if !strings.Contains(strings.ReplaceAll(q, " ", ""), "wherec.oid='42'::oid") {
						t.Errorf("target OID not bound: %s", q)
					}
					if tc.profileError != "" {
						b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: tc.profileError, Message: "profile denied"})
						return
					}
					types := []uint32{26, 25, 25, 25, 25, 26, 25, 25, 20, 20, 20, 20, 20, 20, 20, 16, 16, 16, 16, 16, 25, 16}
					rows := [][]string{}
					if !tc.missing {
						role := "f"
						if tc.standby {
							role = "t"
						}
						// Nonzero wire counters verify standby also clears them in Go.
						rows = append(rows, []string{"42", "public", "a_idx", "public", "t", "24", "btree", "pg_default", "8192", "100", "7", "8", "9", "10", "11", "f", "f", "t", "t", "t", "2026-12-01 00:00:00+00", role})
					}
					if tc.nulls && len(rows) == 1 {
						for _, i := range []int{7, 10, 11, 12, 13, 14, 20} {
							rows[0][i] = "<NULL>"
						}
					}
					indexDetailTestRows(b, types, rows)
				default:
					t.Errorf("unexpected SQL: %s", q)
				}
			})
			got := ObjIndexDetailByOID(t.Context(), x, 42, tc.exact)
			if profileCalls.Load() != 1 {
				t.Fatalf("profile calls=%d", profileCalls.Load())
			}
			if tc.profileError != "" {
				if got.Status == facts.StatusOK || len(got.Rows) != 0 {
					t.Fatalf("profile failure: %+v", got)
				}
			} else if got.Status != facts.StatusOK {
				t.Fatalf("status: %+v", got)
			}
			if tc.missing || tc.profileError != "" {
				if len(got.Rows) != 0 || exactCalls.Load() != 0 || defCalls.Load() != 0 {
					t.Fatalf("absent profile issued optional queries: %+v", got)
				}
				if tc.missing && got.Rows == nil {
					t.Fatal("not-found rows must be []")
				}
				return
			}
			if len(got.Rows) != 1 || got.Rows[0].OID != 42 {
				t.Fatalf("lost profile: %+v", got)
			}
			r := got.Rows[0]
			if tc.nulls && (r.Tablespace != nil || r.StatsReset != nil || got.StatsReset != nil) {
				t.Fatal("SQL NULL must stay nil")
			}
			if got.Standby != tc.standby {
				t.Fatalf("role=%v", got.Standby)
			}
			for i, n := range []*int64{r.IdxScan, r.IdxTupRead, r.IdxTupFetch, r.TableSeqScan, r.TableIdxScan} {
				if (tc.standby || tc.nulls) && n != nil {
					t.Fatalf("standby counter %d=%v", i, n)
				}
				if !tc.standby && !tc.nulls && (n == nil || *n != int64(7+i)) {
					t.Fatalf("primary counter %d=%v", i, n)
				}
			}
			wantExact := int32(0)
			if tc.exact {
				wantExact = 1
			}
			if exactCalls.Load() != wantExact || defCalls.Load() != 1 {
				t.Fatalf("exact=%d def=%d", exactCalls.Load(), defCalls.Load())
			}
			if tc.exactError != "" {
				if !got.ExactPartial || got.ExactError == "" || r.ExactBytes != nil {
					t.Fatalf("exact failure lost: %+v", got)
				}
			} else if tc.exact && (r.ExactBytes == nil || *r.ExactBytes != 16384) {
				t.Fatalf("exact missing: %+v", got)
			}
			if tc.defError != "" {
				if got.DefError == "" || r.IndexDef != nil {
					t.Fatalf("definition failure lost: %+v", got)
				}
			} else if r.IndexDef == nil {
				t.Fatalf("definition missing: %+v", got)
			}
		})
	}
}

func indexDetailTestRows(b *pgproto3.Backend, types []uint32, rows [][]string) {
	fields := make([]pgproto3.FieldDescription, len(types))
	for i, oid := range types {
		fields[i] = pgproto3.FieldDescription{Name: []byte("field"), DataTypeOID: oid, DataTypeSize: -1}
	}
	b.Send(&pgproto3.RowDescription{Fields: fields})
	for _, row := range rows {
		values := make([][]byte, len(row))
		for i, v := range row {
			if v != "<NULL>" {
				values[i] = []byte(v)
			}
		}
		b.Send(&pgproto3.DataRow{Values: values})
	}
	b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
}

func indexDetailTestConn(t *testing.T, respond func(*pgproto3.Backend, string)) *pgx.Conn {
	t.Helper()
	client, server := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer server.Close()
		b := pgproto3.NewBackend(server, server)
		if _, err := b.ReceiveStartupMessage(); err != nil {
			return
		}
		b.Send(&pgproto3.AuthenticationOk{})
		for k, v := range map[string]string{"server_version": "12.1", "client_encoding": "UTF8", "standard_conforming_strings": "on"} {
			b.Send(&pgproto3.ParameterStatus{Name: k, Value: v})
		}
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if b.Flush() != nil {
			return
		}
		for {
			msg, err := b.Receive()
			if err != nil {
				return
			}
			q, ok := msg.(*pgproto3.Query)
			if !ok {
				return
			}
			respond(b, q.String)
			b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			if b.Flush() != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	cfg, err := pgx.ParseConfig("postgres://user@localhost/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return client, nil }
	x, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		cancel()
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Close(context.Background()); _ = server.Close(); <-done; cancel() })
	return x
}

func TestObjIndexDetailSQLSafety(t *testing.T) {
	if strings.Contains(objIndexDetailSQL, "pg_relation_size") || strings.Contains(objIndexDetailSQL, "pg_get_indexdef") || strings.Contains(objIndexDetailSQL, "to_regclass") {
		t.Fatal("optional locks leaked into catalog query")
	}
	if strings.Count(objIndexDetailSQL, "case when not sys_is_in_recovery()") != 5 {
		t.Fatal("every scan counter needs recovery guard")
	}
}
