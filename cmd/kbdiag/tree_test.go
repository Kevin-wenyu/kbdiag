package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/conn"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/spf13/cobra"
)

func TestCommandTreeAndWorkflowHelp(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	var names []string
	for _, c := range root.Commands() {
		if !c.Hidden {
			names = append(names, c.Name())
		}
	}
	want := []string{"status", "session", "lock", "txn", "progress", "sql", "space", "object", "vacuum", "freeze", "wal", "checkpoint", "repl", "slots", "cluster", "server", "check"}
	if !slices.Equal(names, want) {
		t.Fatalf("visible commands %v, want %v", names, want)
	}
	var out, err bytes.Buffer
	if code := run([]string{"--help"}, &out, &err); code != 0 {
		t.Fatal(code, err.String())
	}
	previous := -1
	for _, name := range want {
		pos := strings.Index(out.String(), "  "+name+" ")
		if pos <= previous {
			t.Errorf("help command %s out of workflow order: %s", name, out.String())
		}
		previous = pos
	}
	for _, name := range []string{"maint", "ha", "inst", "params", "license", "top", "top-objects", "seq", "archive", "waits", "table"} {
		c, rest, err := root.Find([]string{name})
		if err != nil || len(rest) > 0 || !c.Hidden {
			t.Errorf("missing hidden compatibility handler %s", name)
		}
	}
	for _, path := range [][]string{{"session", "waits"}, {"session", "progress"}, {"sql", "top"}, {"sql", "show"}, {"obj", "summary"}, {"obj", "table"}, {"obj", "index"}, {"obj", "seq"}, {"wal", "archive"}, {"wal", "checkpoint"}, {"maint", "vacuum"}, {"maint", "freeze"}, {"ha", "repl"}, {"ha", "slots"}, {"ha", "cluster"}, {"inst", "params"}, {"inst", "license"}} {
		c, rest, err := root.Find(path)
		if err != nil || len(rest) > 0 || c == root {
			t.Errorf("path %v: %v %v", path, rest, err)
		}
	}
}

func TestLockTreeOptionsWithoutPID(t *testing.T) {
	for _, args := range [][]string{nil, {"123"}} {
		cmd := newLockTree(&globalFlags{}, &bytes.Buffer{})
		if err := cmd.ParseFlags([]string{"--tree", "--table=kb_s1.lock_t", "--limit=7", "--lock-wait-warn=2"}); err != nil {
			t.Fatal(err)
		}
		o := lockTreeOptions(cmd, args)
		if !o.Tree || o.FilterTable != "kb_s1.lock_t" || o.Limit != 7 || o.Thresholds.LockWaitWarnS != 2 {
			t.Fatalf("lock flags lost for args %v: %+v", args, o)
		}
		wantPID := int32(0)
		if len(args) > 0 {
			wantPID = 123
		}
		if o.FilterPID != wantPID {
			t.Fatalf("PID=%d, want %d", o.FilterPID, wantPID)
		}
	}
}

func TestNewRoutesValidateBeforeConnecting(t *testing.T) {
	socket := t.TempDir()
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"session"}, 69}, {[]string{"sessions"}, 69}, {[]string{"session", "2147483647"}, 69},
		{[]string{"session", "0"}, 64}, {[]string{"session", "2147483648"}, 64}, {[]string{"session", "wait"}, 64}, {[]string{"session", "progres"}, 64},
		{[]string{"session", "1", "--sort=bad"}, 64}, {[]string{"session", "1", "--state=bad"}, 64},
		{[]string{"session", "waits"}, 69}, {[]string{"session", "waits", "1"}, 64}, {[]string{"session", "progress"}, 69},
		{[]string{"lock"}, 69}, {[]string{"locks", "123"}, 69}, {[]string{"lock", "0"}, 64}, {[]string{"lock", "--limit=-1"}, 64},
		{[]string{"lock", "--lock-wait-warn=NaN"}, 64}, {[]string{"txn", "--xact-warn=Inf"}, 64},
		{[]string{"sql"}, 69}, {[]string{"sql", "top", "--by=mean", "--sql-db=app", "--sql-user=reader", "-d", "test", "-U", "system"}, 69},
		{[]string{"sql", "--by=wrong"}, 64}, {[]string{"sql", "to"}, 64}, {[]string{"sql", "show"}, 64},
		{[]string{"cluster", "--events-limit=-1"}, 64}, {[]string{"cluster", "--events-limit=0"}, 69}, {[]string{"sql", "show", "--id=0"}, 69}, {[]string{"sql", "show", "--id=-9223372036854775808"}, 69},
		{[]string{"sql", "show", "--id=9223372036854775807", "--json", "--debug"}, 69},
		{[]string{"sql", "show", "--id=9223372036854775808"}, 64}, {[]string{"sql", "show", "--id=-9223372036854775809"}, 64},
		{[]string{"sql", "show", "--id=0", "1"}, 64}, {[]string{"sql", "show", "--id="}, 64},
		{[]string{"sql", "show", "--id=0x10"}, 64}, {[]string{"sql", "show", "--id=1_000"}, 64}, {[]string{"sql", "show", "--id=1.0"}, 64},
		{[]string{"sql", "show", "--id= 1"}, 64}, {[]string{"sql", "show", "--json", "--", "-123"}, 69},
		{[]string{"obj", "tabel"}, 64}, {[]string{"obj", "tables"}, 69}, {[]string{"obj", "indexes"}, 69},
		{[]string{"obj", "index"}, 69}, {[]string{"obj", "seq"}, 69},
		{[]string{"obj", "--schema=app", "--all-schemas"}, 64},
		{[]string{"obj", "summary", "--schema=app", "--all-schemas"}, 64},
		{[]string{"obj", "table", "--schema=tenant", "public.t"}, 64},
		{[]string{"obj", "index", "--schema=tenant", "public.i"}, 64},
		{[]string{"obj", "seq", "--schema=tenant", "public.s"}, 64},
		{[]string{"obj", "table", "--schema=public", "public.t"}, 69},
		{[]string{"obj", "table", "--schema=tenant", `"My.Schema"."t"`}, 64},
		{[]string{"obj", "table", " "}, 64}, {[]string{"obj", "table", "one", "two"}, 64},
		{[]string{"wal", "archiv"}, 64}, {[]string{"ha", "repl", "oops"}, 64}, {[]string{"maint", "freeze", "--limit=-1"}, 64},
		{[]string{"inst", "params", "--port=65536"}, 64}, {[]string{"check", "--total-timeout=0"}, 64},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			args := append([]string{"--host", socket}, tc.args...)
			var out, err bytes.Buffer
			if code := run(args, &out, &err); code != tc.code {
				t.Fatalf("exit %d, want %d: %s", code, tc.code, err.String())
			}
			if out.Len() != 0 {
				t.Errorf("unexpected stdout %q", out.String())
			}
		})
	}
	var out, err bytes.Buffer
	run([]string{"session", "wait"}, &out, &err)
	if !strings.Contains(err.String(), "Did you mean?") || !strings.Contains(err.String(), "waits") {
		t.Errorf("missing suggestions: %s", err.String())
	}
}

// Exercise Execute as well as Find: a route must render its own help and
// execute its handler rather than falling back to the root usage page.
func TestObjectLeafHelpRoutes(t *testing.T) {
	for _, leaf := range []string{"summary", "table", "tables", "index", "indexes", "seq"} {
		t.Run(leaf, func(t *testing.T) {
			var out, err bytes.Buffer
			if code := run([]string{"obj", leaf, "--help"}, &out, &err); code != 0 {
				t.Fatalf("exit %d: %s", code, err.String())
			}
			canonical := map[string]string{"tables": "table", "indexes": "index"}[leaf]
			if canonical == "" {
				canonical = leaf
			}
			if !strings.Contains(out.String(), "Usage:\n  kbdiag object "+canonical) {
				t.Fatalf("wrong help route: %s", out.String())
			}
			if err.Len() != 0 {
				t.Errorf("unexpected stderr: %s", err.String())
			}
		})
	}
}

func TestGlobalFlagsAreNeverShadowed(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c != root {
			if c.PersistentPreRunE != nil {
				t.Errorf("%s overrides global budget/debug hook", c.CommandPath())
			}
			for _, name := range []string{"user", "dbname"} {
				if c.LocalNonPersistentFlags().Lookup(name) != nil {
					t.Errorf("%s shadows --%s", c.CommandPath(), name)
				}
			}
		}
		for _, child := range c.Commands() {
			walk(child)
		}
	}
	walk(root)
	if cobra.EnablePrefixMatching {
		t.Error("prefix matching enabled")
	}
}

func TestCredentialFreeEndpoints(t *testing.T) {
	for _, tc := range []struct {
		cfg  conn.Config
		want string
	}{
		{conn.Config{Port: 54321}, "/tmp/.s.KINGBASE.54321"},
		{conn.Config{Host: "/run/kes/", Port: 54322}, "/run/kes/.s.KINGBASE.54322"},
		{conn.Config{Host: "db.example", Port: 54321, User: "secret-user", DBName: "secret-db"}, "db.example:54321"},
		{conn.Config{Host: "::1", Port: 54322}, "[::1]:54322"},
	} {
		if got := tc.cfg.Endpoint(); got != tc.want {
			t.Errorf("endpoint=%q, want %q", got, tc.want)
		}
	}
}

func TestIdentifyDebugMetadataAllowlist(t *testing.T) {
	var out bytes.Buffer
	writeIdentifyMetadata(&out, facts.Context{Version: "KES build", User: "private-user", Database: "private-database", Role: "primary", Caps: facts.Capabilities{FullVersion: "KES build\ncompiler", DatabaseMode: "oracle", ServerVersionNum: 120001, XIDBytes: 8}}, "db.example:54321")
	for _, want := range []string{"probe=identify", `full_version="KES build\ncompiler"`, `database_mode="oracle"`, `endpoint="db.example:54321"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q: %s", want, out.String())
		}
	}
	for _, secret := range []string{"private-user", "private-database", "password", "dsn="} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("unexpected private field %q", secret)
		}
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Error("debug metadata must stay on one escaped line")
	}
}

func TestSQLScopeFiltersRowsWithoutChangingSource(t *testing.T) {
	app, other, alice, bob := "app", "other", "alice", "bob"
	rows := []facts.Statement{{Datname: &app, Username: &alice, Calls: 1}, {Datname: &app, Username: &bob, Calls: 2}, {Datname: &other, Username: &alice, Calls: 3}, {Calls: 4}}
	cases := []struct {
		db, user string
		calls    []int64
	}{{"", "", []int64{1, 2, 3, 4}}, {"app", "", []int64{1, 2}}, {"", "alice", []int64{1, 3}}, {"app", "alice", []int64{1}}, {"missing", "alice", []int64{}}}
	for _, tc := range cases {
		got := filterSQLRows(rows, tc.db, tc.user)
		var calls []int64
		for _, row := range got {
			calls = append(calls, row.Calls)
		}
		if !slices.Equal(calls, tc.calls) {
			t.Errorf("%s/%s: %v", tc.db, tc.user, calls)
		}
	}
	if len(rows) != 4 || rows[1].Calls != 2 {
		t.Error("filter changed original rows")
	}
}

func TestSQLShowHelpDocumentsBothIDForms(t *testing.T) {
	var out, err bytes.Buffer
	if code := run([]string{"sql", "show", "--help"}, &out, &err); code != 0 {
		t.Fatal(code, err.String())
	}
	for _, want := range []string{"--id", "signed-int64", "positional", "kbdiag sql show -- -123", "mutually exclusive"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("help missing %q: %s", want, out.String())
		}
	}
}

func TestParseAndMatchSQLTargetAndSeqExclusions(t *testing.T) {
	if s, n, hs, ok := parseSQLTarget(`"App"."Orders""1"`); !ok || !hs || s != "App" || n != `Orders"1` {
		t.Fatalf("quoted parse got (%q,%q,%v,%v)", s, n, hs, ok)
	}
	if s, n, hs, ok := parseSQLTarget("App.Orders"); !ok || !hs || s != "app" || n != "orders" {
		t.Fatalf("unquoted fold got (%q,%q,%v,%v)", s, n, hs, ok)
	}
	if !matchSQLTarget("app", "idx_a", "App.IDX_A") || matchSQLTarget("other", "idx_a", "app.idx_a") {
		t.Fatal("matchSQLTarget SQL identifier fold failed")
	}
	if !matchSQLTarget("app", "MixIdx", `app."MixIdx"`) || matchSQLTarget("app", "mixidx", `app."MixIdx"`) {
		t.Fatal("matchSQLTarget quoted case preservation failed")
	}
	if !defaultExcludedSchema("pg_catalog") || !defaultExcludedSchema("sys") || !defaultExcludedSchema("pg_temp_3") || defaultExcludedSchema("public") {
		t.Fatal("defaultExcludedSchema unexpected classification")
	}
	amb := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "a", Relname: "t"}, {Schemaname: "b", Relname: "t"}}}
	if oos, matched := applyTableScope(&amb, []string{"a", "b"}); oos || len(amb.Rows) != 0 || len(matched) != 2 {
		t.Fatalf("expected ambiguity clear, got oos=%v matched=%v rows=%d", oos, matched, len(amb.Rows))
	}
	wrong := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "public", Relname: "t"}}}
	if oos, _ := applyTableScope(&wrong, []string{"a", "b"}); !oos || len(wrong.Rows) != 0 {
		t.Fatalf("expected outOfScope clear, got oos=%v rows=%d", oos, len(wrong.Rows))
	}
}

func TestVacuumRejectsConflictingSchemaFlags(t *testing.T) {
	var out, err bytes.Buffer
	if code := run([]string{"vacuum", "--schema", "public", "--all-schemas"}, &out, &err); code != 64 {
		t.Fatalf("expected exit 64 on conflicting flags, got %d (%s)", code, err.String())
	}
	if !strings.Contains(err.String(), "mutually exclusive") {
		t.Fatalf("unexpected error: %s", err.String())
	}
	out.Reset()
	err.Reset()
	if code := run([]string{"vacuum", "--schema", "  "}, &out, &err); code != 64 {
		t.Fatalf("expected exit 64 on blank schema, got %d (%s)", code, err.String())
	}
}

func TestFreezeRejectsConflictingSchemaFlags(t *testing.T) {
	var out, err bytes.Buffer
	if code := run([]string{"freeze", "--schema", "public", "--all-schemas"}, &out, &err); code != 64 {
		t.Fatalf("expected exit 64 on conflicting flags, got %d (%s)", code, err.String())
	}
	if !strings.Contains(err.String(), "mutually exclusive") {
		t.Fatalf("unexpected error: %s", err.String())
	}
	out.Reset()
	err.Reset()
	if code := run([]string{"freeze", "--schema", "  "}, &out, &err); code != 64 {
		t.Fatalf("expected exit 64 on blank schema, got %d (%s)", code, err.String())
	}
}
