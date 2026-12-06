package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestPrimitivesSectionKVAndAlignedTable(t *testing.T) {
	var b bytes.Buffer
	if err := writeSection(&b, palette{}, "DATABASE SUMMARY"); err != nil {
		t.Fatal(err)
	}
	if err := writeKVBlock(&b, "  ", []kvItem{
		{Key: "role", Value: "primary"},
		{Key: "wal_position", Value: "0/A4013160"},
	}, 80); err != nil {
		t.Fatal(err)
	}
	cols := []TableCol{
		{Title: "PID", Align: AlignLeft},
		{Title: "DATABASE", Align: AlignLeft},
		{Title: "SIZE", Align: AlignRight},
		{Title: "CONN", Align: AlignRight},
	}
	rows := [][]string{
		{"50448", "kbdiag_lab_shop", "108 MB", "2"},
		{"504", "app", "8192 B", "12"},
	}
	if err := writeSection(&b, palette{}, "DATABASES"); err != nil {
		t.Fatal(err)
	}
	if err := writeAlignedTable(&b, "  ", cols, rows, 80); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	wantParts := []string{
		"\nDATABASE SUMMARY\n----------------\n",
		"  role         : primary\n",
		"  wal_position : 0/A4013160\n",
		"\nDATABASES\n---------\n",
		"  PID    DATABASE           SIZE  CONN\n",
		"  -----  ---------------  ------  ----\n",
		"  50448  kbdiag_lab_shop  108 MB     2\n",
		"  504    app              8192 B    12\n",
	}
	for _, want := range wantParts {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, r := range got {
		if r > 0x7e && r != '\n' {
			t.Fatalf("non-ASCII rune %U in:\n%s", r, got)
		}
	}
}

func TestAlignedTableNarrowCardFallbackAndLongTokenWrap(t *testing.T) {
	var b bytes.Buffer
	cols := []TableCol{
		{Title: "PID", Align: AlignLeft},
		{Title: "RELATION", Align: AlignLeft},
		{Title: "TOTAL", Align: AlignRight},
	}
	longRel := `"very_long_enterprise_schema"."customer_order_settlement_ledger_partition_2026_q4"`
	rows := [][]string{
		{"991", longRel, "42 GB"},
	}
	if err := writeAlignedTable(&b, "  ", cols, rows, 60); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if !strings.Contains(got, "  row 1\n") || !strings.Contains(got, "    PID      : 991\n") || !strings.Contains(got, "    TOTAL    : 42 GB\n") {
		t.Fatalf("unexpected narrow card output:\n%s", got)
	}
	var unwrapped []string
	for _, l := range strings.Split(got, "\n") {
		unwrapped = append(unwrapped, strings.TrimSpace(l))
	}
	if !strings.Contains(strings.Join(unwrapped, ""), longRel) {
		t.Fatalf("lost long relation in narrow card:\n%s", got)
	}
}

func TestDisplayCommandLabelPreservesOperationIDs(t *testing.T) {
	cases := map[string]string{
		"locks":         "lock",
		"sessions":      "session",
		"waits":         "session waits",
		"top":           "sql top",
		"sql.show":      "sql show",
		"obj.summary":   "object summary",
		"obj.tables":    "object table",
		"obj.indexes":   "object index",
		"seq":           "object seq",
		"params":        "server params",
		"license":       "server license",
		"archive":       "wal archive",
		"ha.summary":    "ha",
		"maint.summary": "maint",
		"inst.summary":  "server",
		"profile":       "profile",
	}
	for op, want := range cases {
		if got := displayCommandLabel(op); got != want {
			t.Errorf("displayCommandLabel(%q) = %q, want %q", op, got, want)
		}
	}
}

func TestWriteCompactFindingsAndNextSection(t *testing.T) {
	rep := New("locks", facts.Context{
		Database:   "kbdiag_lab_shop",
		Endpoint:   "/tmp/.s.KINGBASE.54321",
		Host:       "/tmp",
		Port:       54321,
		User:       "system",
		Location:   "local",
	}, rule.Result{
		Verdict: rule.VerdictWARN,
		Findings: []rule.Finding{
			{ID: "lock.chain", Level: rule.LevelWARN, Symptom: "1 session blocked for 15s"},
		},
	})
	var b bytes.Buffer
	if err := writeCompactFindings(&b, palette{}, rep.Findings, 80); err != nil {
		t.Fatal(err)
	}
	if err := writeNextSection(&b, palette{}, rep, []nextEntry{
		{Command: "kbdiag lock --tree", Note: "inspect blocking chain"},
		{Command: "kbdiag lock --tree", Note: "inspect blocking chain"},
	}, 80); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if !strings.Contains(got, "FINDINGS\n--------\n  [WARN] lock.chain  1 session blocked for 15s\n") {
		t.Fatalf("unexpected FINDINGS:\n%s", got)
	}
	if !strings.Contains(got, "NEXT\n----\n  kbdiag -h '/tmp' -p 54321 -U 'system' -d 'kbdiag_lab_shop' lock --tree") {
		t.Fatalf("unexpected NEXT:\n%s", got)
	}
	if strings.Count(got, "kbdiag -h") != 1 {
		t.Fatalf("duplicate NEXT not deduplicated:\n%s", got)
	}
}

func TestWithConnectionTargetIdempotentAndNextDeduplicatesTargetedCommands(t *testing.T) {
	ctx := facts.Context{
		Endpoint: "/tmp/.s.KINGBASE.54321",
		Host:     "/tmp",
		Port:     54321,
		User:     "system",
		Database: "kbdiag_lab_shop",
		Location: "local",
		SSLMode:  "disable",
	}
	once := withConnectionTarget("kbdiag session 123", ctx)
	twice := withConnectionTarget(once, ctx)
	if twice != once {
		t.Fatalf("withConnectionTarget is not idempotent:\n once=%q\ntwice=%q", once, twice)
	}
	if strings.Count(twice, "-h ") != 1 || strings.Count(twice, "-p ") != 1 {
		t.Fatalf("unexpected duplicate host/port flags in %q", twice)
	}

	rep := New("lock", ctx, rule.Result{Verdict: rule.VerdictWARN})
	var b bytes.Buffer
	if err := writeNextSection(&b, palette{}, rep, []nextEntry{
		{Command: "kbdiag session 123", Note: "inspect blocker (1 waiter)"},
		{Command: twice, Note: "inspect blocker (1 waiter)"},
		{Command: twice, Note: "what the blocking session is doing"},
	}, 120); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if strings.Count(got, "inspect blocker (1 waiter)") != 1 {
		t.Fatalf("expected identical targeted and untargeted NEXT entries to collapse into one:\n%s", got)
	}
	if strings.Count(got, "session 123") != 2 {
		t.Fatalf("expected distinct-note NEXT entries to both survive:\n%s", got)
	}
	if strings.Contains(got, "-h '/tmp' -p 54321 -h") {
		t.Fatalf("found duplicated host/port flags in rendered NEXT:\n%s", got)
	}
}
