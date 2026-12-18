package report

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestExitCode(t *testing.T) {
	want := map[rule.Verdict]int{
		rule.VerdictOK: 0, rule.VerdictWARN: 1, rule.VerdictFAIL: 2, rule.VerdictUNKNOWN: 3, "": 3, "bogus": 3,
	}
	for v, code := range want {
		if got := ExitCode(v); got != code {
			t.Errorf("ExitCode(%q) = %d, want %d", v, got, code)
		}
	}
	if ExitUsage != 64 || ExitUnavailable != 69 {
		t.Errorf("usage/unavailable codes changed: %d/%d", ExitUsage, ExitUnavailable)
	}
}

func rows(n int) [][]any {
	out := make([][]any, n)
	for i := range out {
		out[i] = []any{i}
	}
	return out
}

func TestAddProbeTruncation(t *testing.T) {
	cases := []struct {
		name            string
		st              facts.Status
		n, limit        int
		shown, truncate int
	}{
		{"under limit", facts.StatusOK, 3, 5, 3, 0},
		{"at limit", facts.StatusOK, 5, 5, 5, 0},
		{"over limit", facts.StatusOK, 100000, 50, 50, 99950},
		{"no limit", facts.StatusOK, 7, 0, 7, 0},
		{"negative limit means no limit", facts.StatusOK, 7, -1, 7, 0},
		{"empty", facts.StatusOK, 0, 50, 0, 0},
		{"skipped never carries rows", facts.StatusSkipped, 5, 50, 0, 0},
		{"error never carries rows", facts.StatusError, 5, 50, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := New("x", facts.Context{}, rule.Result{})
			r.AddProbe("p", c.st, "", []string{"n"}, rows(c.n), c.limit)
			p := r.Data["p"]
			if len(p.Rows) != c.shown || p.Truncated != c.truncate {
				t.Errorf("rows=%d truncated=%d, want %d/%d", len(p.Rows), p.Truncated, c.shown, c.truncate)
			}
			if p.Rows == nil {
				t.Error("rows must be [] not null")
			}
		})
	}
}

// Empty collections render as [] and an empty reason as null, never omitted.
func TestJSONEmptyShapes(t *testing.T) {
	r := New("sessions", facts.Context{CollectedAt: time.Unix(0, 0)}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	r.AddProbe(facts.SessionActivityID, facts.StatusSkipped, "track_activities=off", facts.SessionColumns, nil, 50)
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"findings", "redacted"} {
		if _, ok := m[k].([]any); !ok {
			t.Errorf("%s = %v, want []", k, m[k])
		}
	}
	p := m["data"].(map[string]any)[facts.SessionActivityID].(map[string]any)
	if p["reason"] != "track_activities=off" || p["status"] != "skipped" {
		t.Errorf("probe = %v", p)
	}
	if _, ok := p["rows"].([]any); !ok {
		t.Errorf("rows = %v, want []", p["rows"])
	}
}

func TestJSONEndpointAndNextConnectionTarget(t *testing.T) {
	target := facts.Context{
		Location: "remote", User: "ops'reader", Database: "monitoring", Host: "db.example",
		Port: 55432, Endpoint: "db.example:55432", CollectedAt: time.Unix(0, 0),
	}
	r := New("status", target, rule.Result{Verdict: rule.VerdictWARN, Findings: []rule.Finding{
		{ID: "next", Level: rule.LevelWARN, Next: []rule.Next{
			{Kind: "verify", Command: "kbdiag status", Note: "retry"},
			{Kind: "verify", Command: "kbdiag -d another-db freeze", Note: "inspect a different database"},
		}},
	}})
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Context struct {
			Endpoint string `json:"endpoint"`
		} `json:"context"`
		Findings []struct {
			Next []Next `json:"next"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Context.Endpoint != target.Endpoint {
		t.Fatalf("context.endpoint = %q, want %q", result.Context.Endpoint, target.Endpoint)
	}
	command := result.Findings[0].Next[0].Command
	for _, want := range []string{"-h 'db.example'", "-p 55432", "-U 'ops'\\''reader'", "-d 'monitoring'"} {
		if !strings.Contains(command, want) {
			t.Errorf("next command %q missing %q", command, want)
		}
	}
	if strings.Contains(command, "password") || strings.Contains(command, "secret") {
		t.Errorf("next command contains credential material: %q", command)
	}
	differentDB := result.Findings[0].Next[1].Command
	if !strings.Contains(differentDB, "-d another-db") || strings.Contains(differentDB, "-d 'monitoring'") {
		t.Errorf("existing database scope must be preserved: %q", differentDB)
	}

	localDefaults := facts.Context{
		Location: "local", User: "system", Database: "test", Host: "/tmp",
		Port: 54321, Endpoint: "/tmp/.s.KINGBASE.54321", CollectedAt: time.Unix(0, 0),
	}
	localRep := New("locks", localDefaults, rule.Result{Verdict: rule.VerdictWARN, Findings: []rule.Finding{
		{ID: "lock.waiting", Level: rule.LevelWARN, Next: []rule.Next{
			{Kind: "verify", Command: "kbdiag session 42", Note: "blocker"},
			{Kind: "verify", Command: "kbdiag -d otherdb freeze", Note: "cross-db"},
		}},
	}})
	if got := localRep.Findings[0].Next[0].Command; got != "kbdiag -h '/tmp' -p 54321 -U 'system' -d 'test' session 42" {
		t.Errorf("local defaults next command = %q, want explicit target preserved", got)
	}
	if got := localRep.Findings[0].Next[1].Command; got != "kbdiag -h '/tmp' -p 54321 -U 'system' -d otherdb freeze" {
		t.Errorf("local cross-db next command = %q, want explicit target with preserved -d", got)
	}
}

func TestCell(t *testing.T) {
	s := "select  *\n from   t"
	long := strings.Repeat("é", 100)
	var nilStr *string
	cases := []struct {
		in   any
		want string
	}{
		{nil, "-"},
		{nilStr, "-"},
		{&s, "select * from t"},
		{int32(7), "7"},
		{long, strings.Repeat("é", maxCell-3) + "..."},
		{"\x1b[2Jboom", `\x1b[2Jboom`},
		{"a\x00b\u009bc", `a\x00b\u009bc`},
		{"中文 ok", "中文 ok"},
	}
	for _, c := range cases {
		if got := cell(c.in); got != c.want {
			t.Errorf("cell(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNumber(t *testing.T) {
	i32, f, u := int32(7), 1.5, uint64(9)
	var nilp *float64
	cases := []struct {
		in   any
		want float64
		ok   bool
	}{
		{i32, 7, true}, {&i32, 7, true}, {f, 1.5, true}, {&f, 1.5, true}, {u, 9, true},
		{nil, 0, false}, {nilp, 0, false}, {"7", 0, false},
	}
	for _, c := range cases {
		if got, ok := number(c.in); got != c.want || ok != c.ok {
			t.Errorf("number(%#v) = %v %v", c.in, got, ok)
		}
	}
}

// A reason from the server is escaped like any other cell.
func TestStatusReasonEscaped(t *testing.T) {
	r := New("status", facts.Context{}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	r.AddProbe(facts.InstInfoID, facts.StatusError, "XX000: \x1b[2J", facts.InfoColumns, nil, 0)
	var buf bytes.Buffer
	if err := r.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\x1b") || !strings.Contains(buf.String(), `UNKNOWN  instance: XX000: \x1b[2J`) {
		t.Errorf("text = %q", buf.String())
	}
}

func TestDisplayWidth(t *testing.T) {
	cases := map[string]int{"": 0, "abc": 3, "用户": 4, "报表a": 5, "ｱ": 1, "Ａ": 2, "é": 1, `\x1b`: 4}
	for s, want := range cases {
		if got := displayWidth(s); got != want {
			t.Errorf("displayWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestWriteTable(t *testing.T) {
	var buf bytes.Buffer
	if err := writeTable(&buf, "  ", []string{"a", "名字", "c"}, [][]string{{"xyz", "库", "last"}, {"", "b", ""}}); err != nil {
		t.Fatal(err)
	}
	want := "  a    名字  c\n  xyz  库    last\n       b\n"
	if buf.String() != want {
		t.Errorf("table =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestFitWidth(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"short", 10, "short"}, {"exactly10!", 10, "exactly10!"}, {"eleven chars", 10, "eleven ..."},
		{"长应用名长应用名", 16, "长应用名长应用名"}, {"长应用名长应用名", 10, "长应用..."}, {"a长b", 4, "a长b"}, {"ab长cd", 5, "ab..."},
	}
	for _, c := range cases {
		got := fitWidth(c.in, c.w)
		if got != c.want || displayWidth(got) > c.w {
			t.Errorf("fitWidth(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}

// Bidi overrides and Unicode line separators could reorder or split what a
// reader sees; they are shown as escapes, in cells and in findings alike.
func TestEscapeFormatCharacters(t *testing.T) {
	const rlo, lri, pdi, ls, ps = rune(0x202e), rune(0x2066), rune(0x2069), rune(0x2028), rune(0x2029)
	bs := string(rune(0x5c)) // a backslash, kept out of the literals
	for in, want := range map[string]string{
		"a" + string(rlo) + "b":               "a" + bs + "u202eb",
		"a" + string(lri) + "b" + string(pdi): "a" + bs + "u2066b" + bs + "u2069",
		"a" + string(ls) + "b":                "a" + bs + "u2028b",
		"a" + string(ps) + "b":                "a" + bs + "u2029b",
		"a" + string(rune(0x1b)) + "b":        "a" + bs + "x1bb",
		"a\x9bb":                              "a" + bs + "x9bb", // not UTF-8: 8-bit CSI
		"a" + string(rune(0x9b)) + "b":        "a" + bs + "u009bb",
		"a\ufffdb":                            "a\ufffdb", // a real U+FFFD is text
		"表名":                                  "表名",
		"plain":                               "plain",
	} {
		if got := escapeControl(in); got != want {
			t.Errorf("escapeControl(%q) = %q, want %q", in, got, want)
		}
	}
	r := New("locks", facts.Context{}, rule.Result{Verdict: rule.VerdictWARN, Findings: []rule.Finding{{
		ID: "lock.waiting", Level: rule.LevelWARN, Symptom: "会话 1 等 public." + string(rune(0x1b)) + "[2Jx" + string(rlo) + " 的锁",
		Next: []rule.Next{{Kind: "fix", SQL: "ROLLBACK PREPARED 'g" + string(rune(0x1b)) + "'", Note: "n" + string(ls)}},
	}}})
	var buf bytes.Buffer
	if err := r.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); strings.ContainsAny(out, string([]rune{0x1b, rlo, ls})) {
		t.Errorf("finding text reaches the terminal raw: %q", out)
	}
}

// Whatever the cells hold, the table never panics, every line has the same
// indent, and nothing raw from a hostile cell reaches the terminal.
func FuzzWriteTable(f *testing.F) {
	f.Add("a", "用户", "\x1b[2J", "‮")
	f.Add("", "", "", "")
	f.Add(strings.Repeat("长", 100), "\t", "\n", "é")
	f.Fuzz(func(t *testing.T, a, b, c, d string) {
		var buf bytes.Buffer
		cells := []string{fitWidth(escapeControl(a), maxName), escapeControl(b), escapeControl(c), escapeControl(d)}
		if err := writeTable(&buf, "  ", []string{"h1", "h2", "h3", "h4"}, [][]string{cells, cells}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("%d lines: %q", len(lines), buf.String())
		}
		for _, l := range lines {
			// a row of empty cells is trimmed to nothing, which is fine
			if (l != "" && !strings.HasPrefix(l, "  ")) || strings.IndexFunc(l, hostile) >= 0 {
				t.Errorf("line %q", l)
			}
		}
		if displayWidth(cells[0]) > maxName {
			t.Errorf("name cell %q wider than %d", cells[0], maxName)
		}
	})
}

func FuzzEscapeControl(f *testing.F) {
	f.Add("select 1")
	f.Add("\x1b]0;title\x07")
	f.Add("a b‮")
	f.Fuzz(func(t *testing.T, s string) {
		if out := escapeControl(s); strings.IndexFunc(out, hostile) >= 0 {
			t.Errorf("escapeControl(%q) = %q", s, out)
		}
	})
}

func TestExecTime(t *testing.T) {
	for s, want := range map[float64]string{
		0: "0.00 ms", 0.0000898: "0.09 ms", 0.006562: "6.56 ms", 0.009996: "10 ms", 0.0099949: "9.99 ms", 0.5025: "503 ms",
		0.9994: "999 ms", 0.9996: "1.00 s", 1.75236: "1.75 s", 59.994: "59.99 s", 59.996: "1m 0s", 3725.5: "1h 2m",
	} {
		if got := execTime(s); got != want {
			t.Errorf("execTime(%v) = %q, want %q", s, got, want)
		}
	}
}

func TestV02Formatters(t *testing.T) {
	i := func(v int64) *int64 { return &v }
	var nilInt *int64
	for v, want := range map[any]string{nil: "-", nilInt: "-", i(0): "0 bytes", i(10239): "10239 bytes", i(10240): "10 kB", i(3 << 40): "3072 GB", int64(5 << 50): "5120 TB"} {
		if got := bytesCell(v); got != want {
			t.Errorf("bytesCell(%v) = %q, want %q", v, got, want)
		}
	}
	e, x := "", "x"
	if paramValue(&e) != "''" || paramValue(&x) != "x" || paramValue(nil) != "-" {
		t.Error("paramValue")
	}
	for k, want := range map[string]string{"r": "table", "p": "partitioned", "m": "matview", "t": "toast", "z": "z"} {
		if got := relkind(k); got != want {
			t.Errorf("relkind(%q) = %q", k, got)
		}
	}
	for s, want := range map[*int64]string{nil: "-", i(-5): "0 bytes", i(5 << 20): "5120 kB"} {
		if got := behind(s); got != want {
			t.Errorf("behind = %q, want %q", got, want)
		}
	}
}

// A nil header prints rows only, and rows may be shorter than the widest.
func TestWriteTableNoHeader(t *testing.T) {
	var b bytes.Buffer
	if err := writeTable(&b, "  ", nil, [][]string{{"archived", "35", "last A", "1d ago"}, {"failed", "0"}}); err != nil {
		t.Fatal(err)
	}
	want := "  archived  35  last A  1d ago\n  failed    0\n"
	if b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}

func TestStatementMetrics(t *testing.T) {
	for _, v := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if execTime(v) != "-" {
			t.Errorf("invalid time %v", v)
		}
	}
	for _, tc := range []struct {
		hit, read, calls int64
		ratio, blocks    string
	}{
		{0, 0, 2, "-", "0"}, {9, 1, 0, "90.0%", "-"}, {9, 1, -1, "90.0%", "-"}, {-2, 1, 1, "-", "-"}, {-1, 3, 2, "-", "1"}, {math.MaxInt64, math.MaxInt64, math.MaxInt64, "50.0%", "2"},
	} {
		h, b := blockMetrics(facts.Statement{SharedBlksHit: tc.hit, SharedBlksRead: tc.read, Calls: tc.calls})
		if h != tc.ratio || b != tc.blocks {
			t.Fatalf("%+v: %s %s", tc, h, b)
		}
	}
}
