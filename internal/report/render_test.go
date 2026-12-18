package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestHeaderContextMatrixPreservesJSON(t *testing.T) {
	version := "KingbaseES V009R002C016B0014"
	cases := []struct {
		op          string
		version, db bool
	}{
		{"status", false, true}, {"check", true, false}, {"params", true, false}, {"license", true, false}, {"inst.ext", true, false}, {"freeze", true, true},
		{"sessions", false, false}, {"session", false, false}, {"locks", false, true}, {"txn", false, false}, {"waits", false, false},
		{"table", false, true}, {"top-objects", false, true}, {"obj.summary", false, true}, {"obj.table", false, true}, {"obj.index", false, true}, {"obj.seq", false, true},
		{"vacuum", false, true}, {"seq", false, true}, {"cluster", false, true}, {"top", false, true}, {"progress", false, true},
		{"wal", false, false}, {"space", false, false}, {"archive", false, false}, {"checkpoint", false, false}, {"repl", false, false}, {"slots", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			rep := New(tc.op, facts.Context{Version: version, Role: "primary", Location: "remote", User: "reader", Database: "app", CollectedAt: time.Date(2026, 11, 29, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))}, rule.Result{Verdict: rule.VerdictOK})
			var before, after, text bytes.Buffer
			if err := rep.WriteJSON(&before); err != nil {
				t.Fatal(err)
			}
			if err := rep.WriteTextAt(&text, "[::1]:54322"); err != nil {
				t.Fatal(err)
			}
			header := strings.SplitN(strings.SplitN(text.String(), "\n\n", 2)[0], "\n[", 2)[0]
			if strings.Contains(header, version) != tc.version {
				t.Errorf("version visibility: %s", header)
			}
			if strings.Contains(header, "db=app") != tc.db {
				t.Errorf("database visibility: %s", header)
			}
			wants := []string{displayCommandLabel(tc.op), "reader@remote", "endpoint=[::1]:54322", "2026-11-29T12:00:00+08:00"}
			if tc.op == "status" {
				wants = []string{"status OK", "reader@[::1]:54322", "2026-11-29 12:00:00+08"}
			}
			for _, want := range wants {
				if !strings.Contains(header, want) {
					t.Errorf("header missing %q: %s", want, header)
				}
			}
			if err := rep.WriteJSON(&after); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Bytes(), after.Bytes()) || !strings.Contains(after.String(), version) {
				t.Error("text rendering changed JSON context")
			}
			// JSON command operation ID must remain unchanged regardless of text display label.
			if !strings.Contains(after.String(), `"command": "`+tc.op+`"`) {
				t.Errorf("JSON command operation ID mutated for %q:\n%s", tc.op, after.String())
			}
		})
	}
}

func TestHeaderEscapesMetadata(t *testing.T) {
	rep := New("obj.summary", facts.Context{User: "u\x1b", Database: "db\nforged", Location: "remote", Role: "primary", CollectedAt: time.Unix(0, 0)}, rule.Result{Verdict: rule.VerdictOK})
	var b bytes.Buffer
	rep.WriteTextAt(&b, "host\nforged:54321")
	if strings.Contains(b.String(), "\x1b") || strings.Contains(b.String(), "\nforged") {
		t.Errorf("unescaped header: %q", b.String())
	}
}

func TestCheckEndpointPreservesOverviewAndJSON(t *testing.T) {
	t.Setenv("COLUMNS", "")
	rep := New("check", facts.Context{Database: "app", Version: "KES build", Role: "primary", Location: "local", User: "reader", CollectedAt: time.Unix(0, 0)}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	rep.SetCheck()
	var before, after, text bytes.Buffer
	rep.WriteJSON(&before)
	if err := rep.WriteTextAt(&text, "/tmp/.s.KINGBASE.54322"); err != nil {
		t.Fatal(err)
	}
	rep.WriteJSON(&after)
	if !strings.HasPrefix(text.String(), "check UNKNOWN") || !strings.Contains(text.String(), "KES build") || !strings.Contains(text.String(), "reader@local:54322  db=app") {
		t.Error(text.String())
	}
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Error("check text changed JSON context")
	}
}

func TestNarrowHeaderPreservesContext(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	rep := New("obj.summary", facts.Context{Version: "KES V9", Role: "primary", User: strings.Repeat("u", 90), Database: "app", Location: "remote", CollectedAt: time.Unix(0, 0)}, rule.Result{Verdict: rule.VerdictOK})
	var text, before, after bytes.Buffer
	rep.WriteJSON(&before)
	if err := rep.WriteTextAt(&text, "db.example:54321"); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(text.String(), "\n") {
		if displayWidth(line) > 80 {
			t.Errorf("header exceeds 80 columns: %q", line)
		}
	}
	flat := strings.ReplaceAll(text.String(), "\n    ", "")
	for _, want := range []string{strings.Repeat("u", 90), "db=app", "endpoint=db.example:54321"} {
		if !strings.Contains(flat, want) {
			t.Errorf("lost metadata %q: %s", want, text.String())
		}
	}
	rep.WriteJSON(&after)
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatal("header changed JSON")
	}
}

func TestOlderXID64BitVs32Bit(t *testing.T) {
	if !olderXID(3_000_000_000, 100, false) {
		t.Error("expected 32-bit wraparound comparison to treat 3B as older than 100")
	}
	if olderXID(3_000_000_000, 100, true) {
		t.Error("expected 64-bit comparison to treat 100 as older than 3B")
	}
	xLow := uint64(100)
	xHigh := uint64(3_000_000_000)
	rep := New("txn", facts.Context{
		Role: "primary",
		Caps: facts.Capabilities{XIDBytes: 8},
	}, rule.Result{Verdict: rule.VerdictOK})
	rep.SetTxn(facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 1, BackendXID: &xHigh},
		{PID: 2, BackendXID: &xLow},
	}}, facts.TxnPrepared{Status: facts.StatusOK}, 10)
	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "oldest observed xid/xmin : 100") {
		t.Fatalf("expected 64-bit oldest xid 100, got:\n%s", b.String())
	}
}

func TestCheckMatrixSeverityAndShortRows(t *testing.T) {
	t.Setenv("COLUMNS", "")
	r := New("check", facts.Context{}, rule.Result{Verdict: rule.VerdictFAIL})
	r.SetCheck()
	ev := []Evidence{{ProbeID: facts.FreezeDatabasesID}}
	r.Findings = []Finding{{Level: "WARN", Symptom: "early warning", Evidence: ev}, {Level: "FAIL", Symptom: "stop line", Evidence: ev}}
	r.AddProbe(CheckDomainsID, facts.StatusOK, "", CheckDomainColumns, [][]any{{"bad"}, {"freeze", "ok", "FAIL", "early warning", "kbdiag maint freeze"}}, 0)
	var out bytes.Buffer
	if err := r.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	_, matrix, _ := strings.Cut(out.String(), "DOMAIN MATRIX\n")
	if !strings.Contains(matrix, "stop line") || strings.Contains(matrix, "early warning") || !strings.Contains(out.String(), "UNKNOWN  domains") {
		t.Fatal(out.String())
	}
}

func TestBuildWrappedAlertsExactFitPreservesOverflowNotice(t *testing.T) {
	first := "WARN  inactive slot " + strings.Repeat("s", 63) + " holding xmin=999999"
	firstLines := wrapStatusLine(first, 24)
	alerts := []outputAlert{
		{level: rule.LevelWARN, line: first},
		{level: rule.LevelWARN, line: "WARN  archive failing  last_failed=30s"},
	}
	got := buildWrappedAlerts(alerts, nil, 24, len(firstLines))
	if len(got) > len(firstLines) {
		t.Fatalf("exceeded maxLines %d: %q", len(firstLines), got)
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "WARN inactive slot") || !strings.Contains(joined, "More  1 WARN") {
		t.Fatalf("expected compacted first warning + More 1 WARN notice, got:\n%s", joined)
	}
}
