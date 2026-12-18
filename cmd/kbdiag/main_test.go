package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Kevin-wenyu/kbdiag/internal/conn"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
)

func TestExitCodesWithoutDatabase(t *testing.T) {
	sock := t.TempDir() // no KES socket here
	cases := []struct {
		name string
		args []string
		code int
		out  bool // anything on stdout
	}{
		{"help", []string{"--help"}, 0, true},
		{"status help", []string{"status", "--help"}, 0, true},
		{"host shorthand", []string{"-h", sock, "status"}, 69, false},
		{"host shorthand after command", []string{"status", "-h", sock}, 69, false},
		{"unknown command", []string{"nosuch"}, 64, false},
		{"unknown flag", []string{"sessions", "--nosuch"}, 64, false},
		{"bad flag value", []string{"sessions", "--limit", "x"}, 64, false},
		{"sessions --active is gone", []string{"sessions", "--active"}, 64, false},
		{"sessions --all cannot connect", []string{"sessions", "--all", "--host", sock}, 69, false},
		{"extra argument", []string{"sessions", "extra"}, 64, false},
		{"zero timeout would disable statement_timeout", []string{"sessions", "--timeout", "0s"}, 64, false},
		{"negative timeout", []string{"sessions", "--timeout", "-1s"}, 64, false},
		{"cannot connect", []string{"sessions", "--host", sock}, 69, false},
		{"cannot connect, json", []string{"sessions", "--json", "--host", sock}, 69, false},
		{"session without pid lists sessions", []string{"session", "--host", sock}, 69, false},
		{"session with two pids", []string{"session", "1", "2"}, 64, false},
		{"session pid not a number", []string{"session", "abc"}, 64, false},
		{"session pid zero", []string{"session", "0"}, 64, false},
		{"session pid negative", []string{"session", "--", "-5"}, 64, false},
		{"session pid overflows int32", []string{"session", "2147483648"}, 64, false},
		{"txn --xact-fail is gone", []string{"txn", "--xact-fail", "60"}, 64, false},
		{"txn --prepared-fail is gone", []string{"txn", "--prepared-fail", "60"}, 64, false},
		{"txn --prepared-warn cannot connect", []string{"txn", "--prepared-warn", "60", "--host", sock}, 69, false},
		{"status has no threshold flags", []string{"status", "--conn-warn", "80"}, 64, false},
		{"status has no conn-fail", []string{"status", "--conn-fail", "100"}, 64, false},
		{"status takes no argument", []string{"status", "x"}, 64, false},
		{"locks bad limit", []string{"locks", "--limit", "x"}, 64, false},
		{"waits takes no argument", []string{"waits", "x"}, 64, false},
		{"session cannot connect", []string{"session", "1", "--host", sock}, 69, false},
		{"locks cannot connect", []string{"locks", "--host", sock}, 69, false},
		{"txn cannot connect", []string{"txn", "--host", sock}, 69, false},
		{"waits cannot connect", []string{"waits", "--host", sock}, 69, false},
		{"status cannot connect", []string{"status", "--host", sock}, 69, false},
		{"slots cannot connect", []string{"slots", "--host", sock}, 69, false},
		{"space takes no argument", []string{"space", "x"}, 64, false},
		{"space cannot connect", []string{"space", "--host", sock}, 69, false},
		{"freeze cannot connect", []string{"freeze", "--host", sock}, 69, false},
		{"params cannot connect", []string{"params", "--host", sock}, 69, false},
		{"vacuum takes no argument", []string{"vacuum", "x"}, 64, false},
		{"archive takes no argument", []string{"archive", "x"}, 64, false},
		{"repl takes no argument", []string{"repl", "x"}, 64, false},
		{"cluster takes no argument", []string{"cluster", "x"}, 64, false},
		{"top-objects bad limit", []string{"top-objects", "--limit", "x"}, 64, false},
		{"progress takes no argument", []string{"progress", "x"}, 64, false},
		{"progress cannot connect", []string{"progress", "--host", sock}, 69, false},
		{"checkpoint takes no argument", []string{"checkpoint", "x"}, 64, false},
		{"checkpoint cannot connect", []string{"checkpoint", "--host", sock}, 69, false},
		{"wal takes no argument", []string{"wal", "x"}, 64, false},
		{"wal cannot connect", []string{"wal", "--host", sock}, 69, false},
		{"seq bad limit", []string{"seq", "--limit", "x"}, 64, false},
		{"seq cannot connect", []string{"seq", "--host", sock}, 69, false},
		{"freeze bad limit", []string{"freeze", "--limit", "x"}, 64, false},
		{"vacuum cannot connect", []string{"vacuum", "--host", sock}, 69, false},
		{"archive cannot connect", []string{"archive", "--host", sock}, 69, false},
		{"object table target rejects --exact before connect", []string{"object", "table", "public.orders", "--exact", "--host", sock}, 64, false},
		{"object table target rejects --limit=20 before connect", []string{"object", "table", "public.orders", "--limit=20", "--host", sock}, 64, false},
		{"object table target without list flags connects", []string{"object", "table", "public.orders", "--host", sock}, 69, false},
		{"params has no pattern", []string{"params", "work_mem"}, 64, false},
		{"repl cannot connect", []string{"repl", "--host", sock}, 69, false},
		{"cluster cannot connect", []string{"cluster", "--host", sock}, 69, false},
		{"cluster -d cannot connect", []string{"cluster", "-d", "esrep", "--host", sock}, 69, false},
		{"top-objects cannot connect", []string{"top-objects", "--host", sock}, 69, false},
		{"table without a name", []string{"table"}, 64, false},
		{"table with an empty name", []string{"table", " "}, 64, false},
		{"table with two names", []string{"table", "a", "b"}, 64, false},
		{"table cannot connect", []string{"table", "t", "--host", sock}, 69, false},
		{"top bad order", []string{"top", "--by", "size"}, 64, false},
		{"top cannot connect", []string{"top", "--by", "mean", "--host", sock}, 69, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr)
			if code != c.code {
				t.Errorf("exit = %d, want %d (stderr: %s)", code, c.code, stderr.String())
			}
			if got := stdout.Len() > 0; got != c.out {
				t.Errorf("stdout written = %v, want %v: %q", got, c.out, stdout.String())
			}
			if c.code != 0 && stderr.Len() == 0 {
				t.Error("error must be explained on stderr")
			}
		})
	}
}

func TestConnectErrorNamesKingbaseSocket(t *testing.T) {
	var stdout, stderr bytes.Buffer
	run([]string{"sessions", "--host", t.TempDir()}, &stdout, &stderr)
	if !strings.Contains(stderr.String(), ".s.KINGBASE.54321") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestVersionIncludesAuthor(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	got := stdout.String()
	if !strings.Contains(got, "kbdiag version ") || !strings.Contains(got, "Author: Kevin (https://github.com/Kevin-wenyu/kbdiag)") {
		t.Errorf("--version output = %q", got)
	}
}

func TestConnectionEnvironmentPriority(t *testing.T) {
	for _, key := range []string{
		"KINGBASE_HOST", "PGHOST", "KINGBASE_PORT", "PGPORT", "KINGBASE_USER", "PGUSER",
		"KINGBASE_DATABASE", "PGDATABASE", "KINGBASE_PASSWORD", "PGPASSWORD", "PGSSLMODE",
	} {
		t.Setenv(key, "")
	}
	defaults := conn.Config{Port: 54321, User: "system", DBName: "test"}
	if err := applyConnectionEnvironment(&defaults, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if defaults.Host != "" || defaults.Port != 54321 || defaults.User != "system" || defaults.DBName != "test" {
		t.Fatalf("defaults changed without environment: %+v", defaults)
	}

	t.Setenv("KINGBASE_HOST", "kes-primary")
	t.Setenv("PGHOST", "pg-host")
	t.Setenv("KINGBASE_PORT", "55432")
	t.Setenv("PGPORT", "5433")
	t.Setenv("KINGBASE_USER", "kb_reader")
	t.Setenv("PGUSER", "pg_reader")
	t.Setenv("KINGBASE_DATABASE", "monitoring")
	t.Setenv("PGDATABASE", "postgres")
	t.Setenv("KINGBASE_PASSWORD", "kb-secret")
	t.Setenv("PGPASSWORD", "pg-secret")
	t.Setenv("PGSSLMODE", "verify-full")
	envConfig := conn.Config{Port: 54321, User: "system", DBName: "test"}
	if err := applyConnectionEnvironment(&envConfig, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if envConfig.Host != "kes-primary" || envConfig.Port != 55432 || envConfig.User != "kb_reader" ||
		envConfig.DBName != "monitoring" || envConfig.Password != "kb-secret" || envConfig.SSLMode != "verify-full" {
		t.Fatalf("KINGBASE_ values must win over PG* aliases: %+v", envConfig)
	}

	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	flags := root.PersistentFlags()
	for name, value := range map[string]string{
		"host": "cli-host", "port": "6543", "user": "cli-user", "dbname": "cli-db", "sslmode": "require",
	} {
		if err := flags.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	cliConfig := conn.Config{Port: 6543, Host: "cli-host", User: "cli-user", DBName: "cli-db", SSLMode: "require"}
	if err := applyConnectionEnvironment(&cliConfig, flags.Changed); err != nil {
		t.Fatal(err)
	}
	if cliConfig.Host != "cli-host" || cliConfig.Port != 6543 || cliConfig.User != "cli-user" ||
		cliConfig.DBName != "cli-db" || cliConfig.SSLMode != "require" || cliConfig.Password != "kb-secret" {
		t.Fatalf("explicit flags must win over environment: %+v", cliConfig)
	}
}

func TestPasswordFlagRejectsNonTTY(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	previousStdin := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = previousStdin }()
	var stderr bytes.Buffer
	code := run([]string{"sessions", "-W"}, &bytes.Buffer{}, &stderr)
	if code != report.ExitUsage || !strings.Contains(stderr.String(), "interactive TTY") {
		t.Fatalf("non-TTY -W result = %d, %q", code, stderr.String())
	}
}

func TestConnectionErrorExplainsScramSM3(t *testing.T) {
	err := (&globalFlags{}).connectionError(t.Context(), os.ErrInvalid)
	if err.Error() != os.ErrInvalid.Error() {
		t.Fatalf("unrelated connection error changed: %v", err)
	}
	err = (&globalFlags{}).connectionError(t.Context(), errors.New("server requests SCRAM-SM3 authentication"))
	for _, want := range []string{"SCRAM-SM3", "does not include", "Unix socket", "trusted/compatible"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("SCRAM-SM3 hint missing %q: %v", want, err)
		}
	}
}

func TestStatusDatabaseProbeSkipsWhenBudgetExpired(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := statusDatabases(ctx, nil, time.Second)
	if got.Status != facts.StatusSkipped || !strings.Contains(got.Reason, "budget exhausted") {
		t.Fatalf("statusDatabases() = %+v, want safe skipped result", got)
	}
}

func TestPromptPasswordWithSttyReadsAndRestores(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	if _, err := writer.WriteString("s3cr3t\r\n"); err != nil {
		t.Fatal(err)
	}
	var sttyCalls [][]string
	runner := func(_ *os.File, args ...string) ([]byte, error) {
		sttyCalls = append(sttyCalls, append([]string(nil), args...))
		if len(args) == 1 && args[0] == "-g" {
			return []byte("saved-tty-state\n"), nil
		}
		return nil, nil
	}
	var stderr bytes.Buffer
	got, err := promptPasswordWithStty(context.Background(), reader, &stderr, runner)
	if err != nil {
		t.Fatalf("promptPasswordWithStty() error = %v", err)
	}
	if got != "s3cr3t" {
		t.Fatalf("password = %q, want %q", got, "s3cr3t")
	}
	if len(sttyCalls) != 3 || sttyCalls[0][0] != "-g" || sttyCalls[1][0] != "-echo" || sttyCalls[2][0] != "saved-tty-state" {
		t.Fatalf("unexpected stty sequence: %#v", sttyCalls)
	}
}

func TestPromptPasswordWithSttyCancelRestoresAndPreservesError(t *testing.T) {
	t.Run("canceled mid-read restores echo immediately", func(t *testing.T) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		defer writer.Close()

		var sttyCalls [][]string
		runner := func(_ *os.File, args ...string) ([]byte, error) {
			sttyCalls = append(sttyCalls, append([]string(nil), args...))
			if len(args) == 1 && args[0] == "-g" {
				return []byte("saved-tty\n"), nil
			}
			return nil, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(25*time.Millisecond, cancel)

		var stderr bytes.Buffer
		_, gotErr := promptPasswordWithStty(ctx, reader, &stderr, runner)
		if !errors.Is(gotErr, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", gotErr)
		}
		if len(sttyCalls) != 3 || sttyCalls[2][0] != "saved-tty" {
			t.Fatalf("expected restore call on cancel, got %#v", sttyCalls)
		}
		// Prove no canceled background reader stole subsequent bytes from the pipe.
		if _, err := writer.WriteString("next-input\n"); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len("next-input\n"))
		if n, err := reader.Read(buf); err != nil || string(buf[:n]) != "next-input\n" {
			t.Fatalf("subsequent pipe data consumed or unread: n=%d got=%q err=%v", n, string(buf[:n]), err)
		}
	})

	t.Run("restore error is joined on cancel and normal read", func(t *testing.T) {
		restoreErr := errors.New("stty reset boom")
		for _, tc := range []struct {
			name   string
			cancel bool
		}{
			{name: "normal", cancel: false},
			{name: "cancel", cancel: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				reader, writer, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer reader.Close()
				defer writer.Close()
				if !tc.cancel {
					if _, err := writer.WriteString("pw\n"); err != nil {
						t.Fatal(err)
					}
				}
				runner := func(_ *os.File, args ...string) ([]byte, error) {
					switch args[0] {
					case "-g":
						return []byte("saved-tty\n"), nil
					case "-echo":
						return nil, nil
					case "saved-tty":
						return nil, restoreErr
					default:
						return nil, nil
					}
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.cancel {
					time.AfterFunc(20*time.Millisecond, cancel)
				}
				_, gotErr := promptPasswordWithStty(ctx, reader, &bytes.Buffer{}, runner)
				if !errors.Is(gotErr, restoreErr) {
					t.Fatalf("expected joined restoreErr, got %v", gotErr)
				}
				if tc.cancel && !errors.Is(gotErr, context.Canceled) {
					t.Fatalf("expected context.Canceled alongside restoreErr, got %v", gotErr)
				}
			})
		}
	})
}

func TestV21DrillPreConnectExit64(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "slots empty", args: []string{"slots", "", "--port=54321"}},
		{name: "txn xid zero", args: []string{"txn", "--xid=0", "--port=54321"}},
		{name: "txn xid empty", args: []string{"txn", "--xid=", "--port=54321"}},
		{name: "txn xid whitespace", args: []string{"txn", "--xid= 42 ", "--port=54321"}},
		{name: "txn gid empty", args: []string{"txn", "--gid=", "--port=54321"}},
		{name: "txn xid and gid mutually exclusive", args: []string{"txn", "--xid=42", "--gid=tx1", "--port=54321"}},
		{name: "object index empty", args: []string{"object", "index", "", "--port=54321"}},
		{name: "object index unused conflict", args: []string{"object", "index", "idx_a", "--unused", "--port=54321"}},
		{name: "object index invalid conflict", args: []string{"object", "index", "idx_a", "--invalid", "--port=54321"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, &stdout, &stderr); code != report.ExitUsage {
				t.Fatalf("run(%v) = %d, want %d (stderr=%q)", tc.args, code, report.ExitUsage, stderr.String())
			}
		})
	}
}

func TestPasswordPromptBudgetAndCancellation(t *testing.T) {
	invalidCases := []struct {
		name string
		args []string
	}{
		{"txn bad xid", []string{"txn", "--xid=0", "-W"}},
		{"slots empty target", []string{"slots", "", "-W"}},
		{"object index unused conflict", []string{"object", "index", "i", "--unused=false", "-W"}},
		{"object index invalid conflict", []string{"object", "index", "i", "--invalid", "-W"}},
		{"object index empty target", []string{"object", "index", "", "-W"}},
		{"session bad pid", []string{"session", "abc", "-W"}},
		{"invalid sslmode flag", []string{"status", "-h", "127.0.0.1", "--sslmode=bogus", "-W"}},
	}
	for _, tc := range invalidCases {
		t.Run("reject before prompt "+tc.name, func(t *testing.T) {
			orig := promptPasswordFn
			prompted := false
			promptPasswordFn = func(context.Context, *os.File, io.Writer) (string, error) {
				prompted = true
				return "", errors.New("should not prompt")
			}
			defer func() { promptPasswordFn = orig }()

			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != report.ExitUsage || prompted {
				t.Fatalf("args=%v code=%d prompted=%t stderr=%q", tc.args, code, prompted, stderr.String())
			}
		})
	}
	t.Run("reject before prompt PGSSLMODE env", func(t *testing.T) {
		t.Setenv("PGSSLMODE", "bogus")
		orig := promptPasswordFn
		prompted := false
		promptPasswordFn = func(context.Context, *os.File, io.Writer) (string, error) {
			prompted = true
			return "", errors.New("should not prompt")
		}
		defer func() { promptPasswordFn = orig }()

		var stdout, stderr bytes.Buffer
		code := run([]string{"status", "-W"}, &stdout, &stderr)
		if code != report.ExitUsage || prompted {
			t.Fatalf("code=%d prompted=%t stderr=%q", code, prompted, stderr.String())
		}
	})

	for _, envCase := range []struct {
		key string
		val string
	}{
		{"PGCONNECT_TIMEOUT", "bogus"},
		{"PGTARGETSESSIONATTRS", "bogus"},
	} {
		for _, sub := range [][]string{
			{"status", "-h", "127.0.0.1", "-W"},
			{"cluster", "-h", "127.0.0.1", "-W"},
		} {
			t.Run("reject before prompt "+envCase.key+" "+sub[0], func(t *testing.T) {
				t.Setenv(envCase.key, envCase.val)
				orig := promptPasswordFn
				prompted := false
				promptPasswordFn = func(context.Context, *os.File, io.Writer) (string, error) {
					prompted = true
					return "", errors.New("should not prompt")
				}
				defer func() { promptPasswordFn = orig }()

				var stdout, stderr bytes.Buffer
				code := run(sub, &stdout, &stderr)
				if code != report.ExitUsage || prompted {
					t.Fatalf("env=%s cmd=%v code=%d prompted=%t stderr=%q", envCase.key, sub, code, prompted, stderr.String())
				}
			})
		}
	}

	for _, tc := range []struct {
		name string
		args []string
		wait time.Duration
	}{
		{"deadline exceeded", []string{"status", "-W", "--total-timeout=25ms"}, 200 * time.Millisecond},
		{"context canceled", []string{"status", "-W", "--total-timeout=5s"}, 25 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orig := promptPasswordFn
			promptPasswordFn = func(ctx context.Context, _ *os.File, _ io.Writer) (string, error) {
				if tc.name == "context canceled" {
					timer := time.AfterFunc(tc.wait, func() {})
					timer.Stop()
					return "", context.Canceled
				}
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(tc.wait):
					return "", errors.New("context deadline did not fire")
				}
			}
			defer func() { promptPasswordFn = orig }()

			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != 3 {
				t.Fatalf("code=%d, want 3 (stderr=%q)", code, stderr.String())
			}
			if strings.Contains(stderr.String(), "--help") {
				t.Fatalf("unexpected usage banner on stderr: %q", stderr.String())
			}
		})
	}
}

func TestSocketCandidates(t *testing.T) {
	dir := socketFixture(t, "65535", "1", "01", "054322", "0", "65536", "54321", "9.lock", "+8", "100", "20", "200", "300")
	name := func(port string) string { return filepath.Join(dir, ".s.KINGBASE."+port) }
	if err := os.Symlink(name("1"), name("2")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name("3"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(name("4"), 0700); err != nil {
		t.Fatal(err)
	}
	g := globalFlags{cfg: conn.Config{Port: 54321}}
	cause := &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}
	got := g.connectionError(t.Context(), cause)
	if !errors.Is(got, cause) || !strings.Contains(got.Error(), "1, 20, 100, 200, 300, ...") || strings.Contains(got.Error(), "65535") {
		t.Fatal(got)
	}
	if ports := socketPorts(dir); len(ports) != 6 || ports[5] != 65535 {
		t.Fatal(ports)
	}
	for _, other := range []error{context.Canceled, context.DeadlineExceeded, syscall.ETIMEDOUT, os.ErrDeadlineExceeded, &pgconn.PgError{Code: "28000"}, &pgconn.PgError{Code: "28P01"}, &pgconn.PgError{Code: "3D000"}, errors.New("SCRAM-SM3")} {
		if got := g.connectionError(t.Context(), errors.Join(other, cause)); strings.Contains(got.Error(), "Hint:") {
			t.Error(got)
		}
	}
	for _, err := range []error{syscall.EACCES, errors.New("connection refused")} {
		if got := g.connectionError(t.Context(), err); got != err {
			t.Error(got)
		}
	}
	for _, cfg := range []conn.Config{{Host: "127.0.0.1", Port: 54321}, {Host: "/custom", Port: 54321}, {Port: 54322}} {
		g.cfg = cfg
		if got := g.connectionError(t.Context(), cause); got != cause {
			t.Error(got)
		}
	}
}

func TestSocketHintEmptyOrCanceled(t *testing.T) {
	dir := socketFixture(t)
	g := globalFlags{cfg: conn.Config{Port: 54321}}
	if got := g.connectionError(t.Context(), syscall.ENOENT); got != syscall.ENOENT {
		t.Fatal(got)
	}
	if ports := socketPorts(filepath.Join(dir, "missing")); len(ports) > 0 {
		t.Fatal(ports)
	}
	ln, err := net.Listen("unix", filepath.Join(dir, ".s.KINGBASE.54322"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := g.connectionError(ctx, syscall.ENOENT); got != syscall.ENOENT {
		t.Fatal(got)
	}
}
