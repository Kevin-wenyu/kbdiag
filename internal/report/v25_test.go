package report

import (
	"strings"
	"testing"
)

func TestParseWALFileTLI(t *testing.T) {
	for _, tc := range []struct {
		name string
		want uint32
	}{
		{"", 0}, {"00000003", 0}, {"00000003garbage", 0},
		{"000000000000000000000001", 0}, {"0000000g0000000000000001", 0},
		{"00000003000000000000000Z", 0}, {"000000030000000000000001.partial", 0},
		{"0000000a0000000000000001", 10}, {"FFFFFFFF0000000000000001", 0xffffffff},
	} {
		if got, ok := parseWALFileTLI(tc.name); got != tc.want || ok != (tc.want != 0) {
			t.Errorf("%q: got %d,%t want %d", tc.name, got, ok, tc.want)
		}
	}
}

func TestHACrossNodeNote(t *testing.T) {
	var out strings.Builder
	node := strings.Repeat("节点", 22)
	r := &Report{Findings: []Finding{{Next: []Next{{Command: "kbdiag status", Note: "run on " + node + "\x1b\u202e: check the role"}}}}}
	if err := writeConstitutionNext(&out, r, nil, 60, 4); err != nil {
		t.Fatal(err)
	}
	var note strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n")[2:] {
		if displayWidth(line) > 60 || !strings.HasPrefix(strings.TrimSpace(line), "#") || strings.ContainsAny(line, "\x1b\u202e") {
			t.Fatal(line)
		}
		note.WriteString(strings.TrimPrefix(strings.TrimSpace(line), "# "))
	}
	if !strings.Contains(note.String(), node) {
		t.Fatal(out.String())
	}
}

func TestConstitutionNextSQLWrappingAndRemoteIsolation(t *testing.T) {
	var out strings.Builder
	r := &Report{
		Context: Context{Endpoint: "db.example.org:54321", User: "system", Database: "prod"},
		Findings: []Finding{{Next: []Next{
			{Kind: "fix", SQL: "ALTER SEQUENCE public.orders_id_seq AS bigint", Note: "the column it feeds must become bigint first (ALTER TABLE ... ALTER COLUMN ... TYPE bigint rewrites the table)\x1b\u202e"},
			{Kind: "fix", SQL: "ALTER SEQUENCE public.orders_id_seq AS bigint", Note: "duplicate must be skipped"},
		}}},
	}
	if err := writeConstitutionNext(&out, r, nil, 60, 4); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Count(got, "ALTER SEQUENCE public.orders_id_seq AS bigint") != 1 {
		t.Fatalf("expected single deduplicated SQL entry:\n%s", got)
	}
	if strings.Contains(got, "-h ") || strings.Contains(got, "db.example.org") || strings.ContainsAny(got, "\x1b\u202e") {
		t.Fatalf("SQL step mutated with connection flags or unescaped control chars:\n%s", got)
	}
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected wrapped comment lines at 60 cols:\n%s", got)
	}
	for _, line := range lines[2:] {
		if displayWidth(line) > 60 || !strings.HasPrefix(strings.TrimSpace(line), "# ") {
			t.Fatalf("invalid wrapped SQL comment line: %q\n%s", line, got)
		}
	}
}
