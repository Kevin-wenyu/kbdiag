package probe

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestParamsCanReadAllUsesUsageAndPropagatesError(t *testing.T) {
	if !strings.Contains(paramsCanReadAllSQL, "pg_has_role(oid, 'USAGE')") || strings.Contains(paramsCanReadAllSQL, "'MEMBER'") {
		t.Fatalf("visibility SQL must check USAGE rather than MEMBER: %s", paramsCanReadAllSQL)
	}

	run := func(t *testing.T, visResp func(*pgproto3.Backend)) facts.ParamsChanged {
		t.Helper()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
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
			if b.Flush() != nil {
				return
			}
			for {
				m, err := b.Receive()
				if err != nil {
					return
				}
				switch q := m.(type) {
				case *pgproto3.Query:
					if strings.Contains(q.String, "from sys_settings") {
						b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
							{Name: []byte("name"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("setting"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("unit"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("source"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("sourcefile"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("sourceline"), DataTypeOID: 23, DataTypeSize: 4},
							{Name: []byte("boot_val"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("reset_val"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("context"), DataTypeOID: 25, DataTypeSize: -1},
							{Name: []byte("pending_restart"), DataTypeOID: 16, DataTypeSize: 1},
						}})
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 0")})
					} else {
						visResp(b)
					}
					b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					if b.Flush() != nil {
						return
					}
				case *pgproto3.Terminate:
					return
				}
			}
		}()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cfg, err := pgx.ParseConfig("postgres://user@" + ln.Addr().String() + "/test?sslmode=disable")
		if err != nil {
			t.Fatal(err)
		}
		cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		x, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = x.Close(ctx); <-done }()
		return ParamsChanged(ctx, x)
	}

	t.Run("restricted empty result sets Restricted=true", func(t *testing.T) {
		got := run(t, func(b *pgproto3.Backend) {
			b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("can_read_all"), DataTypeOID: 16, DataTypeSize: 1}}})
			b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("f")}})
			b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
		})
		if got.Status != facts.StatusOK || !got.Restricted || len(got.Rows) != 0 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("visibility query error propagates as non-OK", func(t *testing.T) {
		got := run(t, func(b *pgproto3.Backend) {
			b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "57014", Message: "canceling statement due to statement timeout"})
		})
		if got.Status != facts.StatusSkipped || !strings.Contains(got.Reason, "timeout 57014") {
			t.Fatalf("expected skipped timeout status when visibility check fails, got status=%s reason=%q", got.Status, got.Reason)
		}
	})
}
