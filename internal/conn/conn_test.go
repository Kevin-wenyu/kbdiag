package conn

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
)

func TestShortVersion(t *testing.T) {
	cases := map[string]string{
		"KingbaseES V008R006C009B0014 on x86_64-pc-linux-gnu, compiled by gcc (GCC) 4.8.5 20150623 (Red Hat 4.8.5-28), 64-bit": "KingbaseES V008R006C009B0014",
		"KingbaseES V008R006C009B0014": "KingbaseES V008R006C009B0014",
		"KingbaseES":                   "KingbaseES",
		"":                             "",
		"  spaced   out  ":             "spaced out",
	}
	for in, want := range cases {
		if got := shortVersion(in); got != want {
			t.Errorf("shortVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzShortVersion(f *testing.F) {
	f.Add("KingbaseES V008R006C009B0014 on x86_64")
	f.Fuzz(func(t *testing.T, s string) { shortVersion(s) })
}

func TestLocal(t *testing.T) {
	for host, want := range map[string]bool{"": true, "/tmp": true, "/var/run/kes": true, "127.0.0.1": false, "kes-node1": false} {
		if got := (Config{Host: host}).Local(); got != want {
			t.Errorf("Local(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestLoopback(t *testing.T) {
	for host, want := range map[string]bool{"localhost": true, "LocalHost": true, "127.0.0.1": true, "::1": true,
		"": false, "/tmp": false, "127.0.0.2": false, "192.168.105.10": false, "kes-node1": false, "localhost.example.com": false} {
		if got := (Config{Host: host}).Loopback(); got != want {
			t.Errorf("Loopback(%q) = %v, want %v", host, got, want)
		}
	}
}

// statement_timeout=0 means no timeout, so a sub-millisecond value must not
// round down to 0.
func TestTimeoutMillis(t *testing.T) {
	cases := map[time.Duration]int64{
		time.Nanosecond:                    1,
		999 * time.Microsecond:             1,
		time.Millisecond:                   1,
		time.Millisecond + time.Nanosecond: 2,
		10 * time.Second:                   10000,
	}
	for d, want := range cases {
		if got := timeoutMillis(d); got != want {
			t.Errorf("timeoutMillis(%v) = %d, want %d", d, got, want)
		}
	}
}

func TestDSNQuoting(t *testing.T) {
	d := Config{Host: "", Port: 54321, User: `o'brien\x`, DBName: "test db"}.dsn()
	want := `host='/tmp' port='54321' user='o\'brien\\x' dbname='test db'`
	if d != want {
		t.Errorf("dsn = %s, want %s", d, want)
	}
}

// Every connection, socket or TCP, is read-only with lock and statement timeouts.
func TestConnConfigSafety(t *testing.T) {
	for _, host := range []string{"", "127.0.0.1"} {
		cc, err := connConfig(Config{Host: host, Port: 54321, User: "system", DBName: "test", QueryTimeout: 10 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"default_transaction_read_only": "on", "lock_timeout": "500ms", "statement_timeout": "10000"}
		for k, v := range want {
			if cc.RuntimeParams[k] != v {
				t.Errorf("host %q: %s = %q, want %q", host, k, cc.RuntimeParams[k], v)
			}
		}
	}
}

func TestConnConfigIgnoresTargetSessionAttrsAndKeepsPasswordOutOfDSN(t *testing.T) {
	t.Setenv("PGTARGETSESSIONATTRS", "read-write")
	cc, err := connConfig(Config{
		Host: "db.example", Port: 54322, User: "reader", DBName: "app",
		Password: "secret", SSLMode: "disable", QueryTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cc.ValidateConnect != nil {
		t.Fatal("target_session_attrs validation must not reject the forced read-only connection")
	}
	if cc.RuntimeParams["default_transaction_read_only"] != "on" {
		t.Fatal("target_session_attrs handling must retain read-only protection")
	}
	if cc.Password != "secret" {
		t.Error("configured password was not passed to pgx")
	}
	if strings.Contains((Config{Host: "db.example", Port: 54322, User: "reader", DBName: "app", Password: "secret", SSLMode: "disable"}).dsn(), "secret") {
		t.Error("password leaked into connection string")
	}
	if cc.TLSConfig != nil {
		t.Error("sslmode=disable should disable TLS")
	}
	t.Setenv("PGPASSWORD", "environment-secret")
	cc, err = connConfig(Config{Host: "db.example", Port: 54322, User: "reader", DBName: "app", PasswordSet: true})
	if err != nil {
		t.Fatal(err)
	}
	if cc.Password != "" {
		t.Error("explicit empty password must override PGPASSWORD")
	}
}

// A missing socket fails fast, and the error names the KES socket, not .s.PGSQL.
func TestOpenMissingSocket(t *testing.T) {
	_, err := Open(context.Background(), Config{Host: t.TempDir(), Port: 54321, User: "system", DBName: "test", QueryTimeout: time.Second})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), ".s.KINGBASE.54321") || strings.Contains(err.Error(), ".s.PGSQL.") {
		t.Errorf("error = %v", err)
	}
}

func TestOpenSendsReadOnlyStartupParams(t *testing.T) {
	t.Setenv("PGOPTIONS", "-c default_transaction_read_only=off")
	t.Setenv("PGTARGETSESSIONATTRS", "read-write")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	paramsCh := make(chan map[string]string, 1)
	errCh := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer c.Close()
		b := pgproto3.NewBackend(c, c)
		startup, err := b.ReceiveStartupMessage()
		if err != nil {
			errCh <- err
			return
		}
		sm, ok := startup.(*pgproto3.StartupMessage)
		if !ok {
			errCh <- fmt.Errorf("expected StartupMessage, got %T", startup)
			return
		}
		paramsCh <- sm.Parameters
		b.Send(&pgproto3.AuthenticationOk{})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if err := b.Flush(); err != nil {
			errCh <- err
			return
		}
		for {
			msg, err := b.Receive()
			if err != nil {
				errCh <- nil
				return
			}
			if _, ok := msg.(*pgproto3.Terminate); ok {
				errCh <- nil
				return
			}
		}
	}()

	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	x, err := Open(ctx, Config{
		Host:         "127.0.0.1",
		Port:         port,
		User:         "system",
		DBName:       "test",
		SSLMode:      "disable",
		QueryTimeout: 7 * time.Second,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	_ = x.Close(ctx)

	if srvErr := <-errCh; srvErr != nil {
		t.Fatalf("fake server error: %v", srvErr)
	}
	params := <-paramsCh
	for k, want := range map[string]string{
		"default_transaction_read_only": "on",
		"lock_timeout":                  "500ms",
		"statement_timeout":             "7000",
		"application_name":              "kbdiag",
	} {
		if params[k] != want {
			t.Errorf("startup param %s = %q, want %q", k, params[k], want)
		}
	}
	if opt, exists := params["options"]; exists {
		t.Errorf("startup param options leaked PGOPTIONS: %q", opt)
	}
}
