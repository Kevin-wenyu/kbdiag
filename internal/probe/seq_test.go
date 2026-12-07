package probe

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
)

func TestSeqListInScopePushesPredicatesToSQL(t *testing.T) {
	for _, tc := range []struct {
		name     string
		schemas  []string
		all      bool
		target   string
		wantSQL  []string
		avoidSQL []string
	}{
		{
			name:    "default scope without target",
			wantSQL: []string{"s.schemaname::text <> ALL(", "s.schemaname::text like p"},
		},
		{
			name:    "schema and qualified target",
			schemas: []string{"scale_s01"},
			target:  "scale_s01.seq_0001",
			wantSQL: []string{"s.schemaname::text = ANY(", "s.schemaname::text = 'scale_s01'", "s.sequencename::text = 'seq_0001'"},
		},
		{
			name:    "all schemas and unqualified target",
			all:     true,
			target:  "Seq_0002",
			wantSQL: []string{"where true", "s.sequencename::text = 'seq_0002'"},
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
					if strings.Contains(q.String, "from sys_sequences") {
						seenSQL = strings.Join(strings.Fields(q.String), " ")
						b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
							{Name: []byte("schemaname"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("sequencename"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("data_type"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("start_value"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("min_value"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("max_value"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("increment_by"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("cycle"), DataTypeOID: 16, DataTypeSize: 1},
							{Name: []byte("cache_size"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("last_value"), DataTypeOID: 20, DataTypeSize: 8},
							{Name: []byte("readable"), DataTypeOID: 16, DataTypeSize: 1},
						}})
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 0")})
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
			got := SeqListInScope(ctx, x, tc.schemas, tc.all, tc.target)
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
