package report

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestNextIdentifiersSurviveSQLAndShellQuoting(t *testing.T) {
	for _, name := range []string{"ordinary", "Ord-Item 1", "has'quote", `has"quote`, "$(printf unsafe);--"} {
		t.Run(name, func(t *testing.T) {
			target := tableTarget("KbAdv-Mix", name)
			out, err := exec.Command("sh", "-c", "printf '%s' "+target).Output()
			if err != nil {
				t.Fatal(err)
			}
			want := `"KbAdv-Mix"."` + strings.ReplaceAll(name, `"`, `""`) + `"`
			if string(out) != want {
				t.Fatalf("shell/SQL quoting lost identity: %q != %q", out, want)
			}
			scope, safe := objScopeArgs([]string{name}, false)
			if !safe {
				t.Fatal("printable schema rejected")
			}
			out, err = exec.Command("sh", "-c", "set -- "+scope+`; printf '%s' "$2"`).Output()
			if err != nil || string(out) != name {
				t.Fatalf("schema argument lost: %q %v", out, err)
			}
		})
	}
	for _, bad := range []string{"", "control\nname", "escape\x1b", "中文"} {
		if tableTarget("public", bad) != "" {
			t.Fatalf("offered escaped target %q", bad)
		}
		if _, safe := objScopeArgs([]string{bad}, false); safe {
			t.Fatalf("offered escaped schema %q", bad)
		}
	}
}

func TestDBScopeArg(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"test", ""},
		{"kbdiag_lab_shop", " -d kbdiag_lab_shop"},
		{"app-db.1", " -d app-db.1"},
		{"my db", " -d 'my db'"},
		{"bad\ndb", ""},
		{"中文库", ""},
	}
	for _, tc := range cases {
		if got := dbScopeArg(tc.in); got != tc.want {
			t.Errorf("dbScopeArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWriteNextCommandPreservesSpacesWrapsWithBackslashAndTarget(t *testing.T) {
	r := &Report{
		Context: Context{Endpoint: "/tmp/.s.KINGBASE.54321", User: "ops", Database: "test", Location: "local"},
		connTarget: facts.Context{
			Host: "/tmp", Port: 54321, User: "ops", Database: "test",
			Endpoint: "/tmp/.s.KINGBASE.54321", SSLMode: "require", Location: "local",
		},
	}
	var b strings.Builder
	cmd := `kbdiag object table '"public"."order  items"'`
	writeNextLine(&b, palette{}, r, "  ", cmd, "drill down with long comment explaining table details", 80)
	got := b.String()
	if !strings.Contains(got, `"order  items"`) {
		t.Fatalf("repeated spaces inside quoted identifier corrupted:\n%s", got)
	}
	for _, want := range []string{"-h '/tmp'", "-p 54321", "-U 'ops'", "-d 'test'", "--sslmode 'require'"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing connection flag %q in NEXT:\n%s", want, got)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if len(line) > 80 {
			t.Fatalf("NEXT line exceeded 80 cols (%d): %q\n%s", len(line), line, got)
		}
	}
	// Strip comment lines and evaluate shell continuation tokens.
	var cmdOnly []string
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		cmdOnly = append(cmdOnly, line)
	}
	out, err := exec.Command("sh", "-c", strings.Join(cmdOnly, "\n")+" >/dev/null 2>&1; printf '%s' \"$0\"").Output()
	if err != nil {
		t.Logf("shell syntax probe: %v", err)
	}
	_ = out

	// Non-ASCII database name suppresses executable command instead of dropping -d.
	badDB := &Report{
		Context:    Context{Endpoint: "db:54321", Database: "中文库"},
		connTarget: facts.Context{Endpoint: "db:54321", Database: "中文库", User: "system", Host: "db", Port: 54321},
	}
	b.Reset()
	writeNextLine(&b, palette{}, badDB, "  ", "kbdiag status", "retry", 120)
	if strings.Contains(b.String(), "kbdiag status") {
		t.Fatalf("expected suppressed command for non-ASCII database, got:\n%s", b.String())
	}
}

func TestWrapCommandTokensLongIndivisibleTokenRoundTrip(t *testing.T) {
	longSchema := "very_long_enterprise_analytics_schema"
	longTable := "customer_order_settlement_ledger_2026_q4"
	target := tableTarget(longSchema, longTable)
	r := &Report{
		Context: Context{Endpoint: "db-prod-01.internal:54321", User: "ops_reader", Database: "prod_core", Location: "remote"},
		connTarget: facts.Context{
			Host: "db-prod-01.internal", Port: 54321, User: "ops_reader", Database: "prod_core",
			Endpoint: "db-prod-01.internal:54321", SSLMode: "verify-full", Location: "remote",
		},
	}
	var b strings.Builder
	writeNextLine(&b, palette{}, r, "  ", "kbdiag object table "+target, "inspect oversized quoted relation", 80)
	got := b.String()

	// Every continuation boundary before the final command line must end with " \".
	var cmdLines []string
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		cmdLines = append(cmdLines, line)
	}
	if len(cmdLines) < 2 {
		t.Fatalf("expected wrapped multi-line command at 80 cols, got:\n%s", got)
	}
	for i, line := range cmdLines[:len(cmdLines)-1] {
		if !strings.HasSuffix(line, " \\") {
			t.Fatalf("line %d missing continuation backslash:\n%s", i, got)
		}
	}

	// Verify sh -n parses cleanly and shell reconstruction recovers exact argv tokens.
	script := "set -- " + strings.TrimPrefix(strings.Join(cmdLines, "\n"), "  ") + "\nprintf '%s\\n' \"$@\""
	if err := exec.Command("sh", "-n", "-c", script).Run(); err != nil {
		t.Fatalf("wrapped NEXT failed sh -n (%v):\n%s", err, got)
	}
	out, err := exec.Command("sh", "-c", script).Output()
	if err != nil {
		t.Fatalf("wrapped NEXT failed execution (%v):\n%s", err, got)
	}
	args := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	wantLast := `"` + longSchema + `"."` + longTable + `"`
	if len(args) == 0 || args[len(args)-1] != wantLast {
		t.Fatalf("shell token reconstruction lost target: got %v, want last=%q\n%s", args, wantLast, got)
	}
}

func TestNormalizePublicCommandAndSingleTokenWrap(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"kbdiag -d archive freeze", "kbdiag -d archive maint freeze"},
		{"kbdiag -d maint freeze", "kbdiag -d maint maint freeze"},
		{"kbdiag -d maint maint freeze", "kbdiag -d maint maint freeze"},
		{"kbdiag -h 'db.example' -p 54321 -d maint freeze", "kbdiag -h 'db.example' -p 54321 -d maint maint freeze"},
		{"kbdiag -d freeze object table", "kbdiag -d freeze object table"},
		{"kbdiag freeze", "kbdiag maint freeze"},
	} {
		if got := normalizePublicCommand(tc.in); got != tc.want {
			t.Errorf("normalizePublicCommand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	single := "'" + strings.Repeat("a", 63) + "'"
	lines := wrapShellTokens("  ", single, "    ", 40)
	if len(lines) != 1 || lines[0] != "  "+single || strings.HasSuffix(lines[0], "\\") {
		t.Fatalf("oversized single token should stay intact without continuation slash: %q", lines)
	}
}
