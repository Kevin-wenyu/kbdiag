package probe

import (
	"context"
	"fmt"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSlotDetailProbe(t *testing.T) {
	for _, tt := range []struct {
		name     string
		cap      string
		row      bool
		xmin     string
		capError bool
	}{
		{"v8 physical nulls", "f", true, "", false},
		{"v9 logical 64bit xid", "t", true, "4294967301", false},
		{"not found", "t", false, "", false},
		{"bad xid", "t", true, "invalid", false},
		{"capability denied", "", false, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			serverErr := make(chan error, 1)
			go func() {
				c := server
				var err error
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				b := pgproto3.NewBackend(c, c)
				if _, err = b.ReceiveStartupMessage(); err != nil {
					serverErr <- err
					return
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "12.1"})
				b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err = b.Flush(); err != nil {
					serverErr <- err
					return
				}
				for n := 0; n < 2; n++ {
					msg, err := b.Receive()
					if err != nil {
						serverErr <- err
						return
					}
					q, ok := msg.(*pgproto3.Query)
					if !ok {
						serverErr <- fmt.Errorf("expected query, got %T", msg)
						return
					}
					if n == 0 {
						if q.String != slotWALStatusSQL {
							serverErr <- fmt.Errorf("capability SQL: %s", q.String)
							return
						}
						if tt.capError {
							b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "42501", Message: "permission denied"})
						} else {
							b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("has"), DataTypeOID: 16, DataTypeSize: 1}}})
							b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte(tt.cap)}})
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
						}
					} else {
						if !strings.Contains(strings.Join(strings.Fields(q.String), " "), "where slot_name = 'target'") || !strings.Contains(q.String, "case when sys_is_in_recovery() then sys_last_wal_replay_lsn()") {
							serverErr <- fmt.Errorf("detail SQL: %s", q.String)
							return
						}
						if (tt.cap == "t") != strings.Contains(q.String, "wal_status::text") {
							serverErr <- fmt.Errorf("wrong wal_status variant: %s", q.String)
							return
						}
						oids := []uint32{25, 25, 25, 25, 16, 16, 23, 25, 25, 20, 25, 25, 20, 25}
						fields := make([]pgproto3.FieldDescription, len(oids))
						for i, oid := range oids {
							fields[i] = pgproto3.FieldDescription{Name: []byte(facts.SlotDetailColumns[i]), DataTypeOID: oid, DataTypeSize: -1}
						}
						b.Send(&pgproto3.RowDescription{Fields: fields})
						if tt.row {
							vals := [][]byte{[]byte("target"), nil, []byte("physical"), nil, []byte("f"), []byte("t"), nil, nil, nil, nil, nil, nil, nil, nil}
							if tt.xmin != "" {
								vals[1] = []byte("test_decoding")
								vals[2] = []byte("logical")
								vals[3] = []byte("test")
								vals[7] = []byte(tt.xmin)
								vals[8] = []byte(tt.xmin)
								vals[13] = []byte("reserved")
							}
							b.Send(&pgproto3.DataRow{Values: vals})
						}
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
					}
					b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					if err = b.Flush(); err != nil {
						serverErr <- err
						return
					}
					if tt.capError {
						break
					}
				}
				serverErr <- nil
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cfg, err := pgx.ParseConfig("postgres://user@localhost/test?sslmode=disable")
			if err != nil {
				t.Fatal(err)
			}
			cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return client, nil }
			cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
			x, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer x.Close(ctx)
			d := SlotDetail(ctx, x, "target")
			if err := <-serverErr; err != nil {
				t.Fatal(err)
			}
			if tt.capError {
				if d.Status != facts.StatusSkipped {
					t.Fatalf("%+v", d)
				}
				return
			}
			if tt.xmin == "invalid" {
				if d.Status != facts.StatusError {
					t.Fatalf("%+v", d)
				}
				return
			}
			if d.Status != facts.StatusOK || d.HasWALStatus != (tt.cap == "t") {
				t.Fatalf("%+v", d)
			}
			if !tt.row {
				if len(d.Rows) != 0 || d.Rows == nil {
					t.Fatalf("%+v", d)
				}
				return
			}
			s := d.Rows[0]
			if tt.cap == "f" {
				if d.WALStatusNote == "" || s.WALStatus != nil || s.Plugin != nil || s.Database != nil || s.ConfirmedFlushLSN != nil || s.RestartLSN != nil || s.RetainedWALBytes != nil {
					t.Fatalf("%+v %+v", d, s)
				}
			} else if s.Xmin == nil || *s.Xmin != 4294967301 || s.CatalogXmin == nil || *s.CatalogXmin != 4294967301 {
				t.Fatalf("%+v", s)
			}
		})
	}
}
