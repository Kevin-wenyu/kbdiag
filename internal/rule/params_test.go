package rule

import (
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestParams(t *testing.T) {
	file, line, v := "/data/kingbase.auto.conf", int32(3), "100"
	pending := facts.Param{Name: "max_connections", Setting: &v, Source: "configuration file", Sourcefile: &file, Sourceline: &line, Context: "kingbase", PendingRestart: true}
	clean := facts.Param{Name: "work_mem", Setting: &v, Source: "configuration file", Sourcefile: &file, Sourceline: &line, Context: "user"}
	fromDefault := facts.Param{Name: "max_files_per_process", Setting: &v, Source: "default", Context: "kingbase", PendingRestart: true}
	hidden := clean
	hidden.Sourcefile, hidden.Sourceline = nil, nil
	cases := []struct {
		name    string
		p       facts.ParamsChanged
		verdict Verdict
		n       int
	}{
		{"clean", facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{clean}}, VerdictOK, 0},
		{"pending", facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{clean, pending, pending}}, VerdictWARN, 2},
		{"account without the file: some parameters are not visible", facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{hidden}}, VerdictUNKNOWN, 0},
		{"pending seen by that account still WARN", facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{hidden, pending}}, VerdictWARN, 1},
		{"not collected", facts.ParamsChanged{Status: facts.StatusSkipped}, VerdictUNKNOWN, 0},
		{"nothing changed", facts.ParamsChanged{Status: facts.StatusOK}, VerdictOK, 0},
		{"restricted account with empty visible rows", facts.ParamsChanged{Status: facts.StatusOK, Restricted: true}, VerdictUNKNOWN, 0},
	}
	t.Run("exact SQL quoting for dotted, reserved, quotes and backslashes", func(t *testing.T) {
		p := facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
			{Name: "ext.select", Setting: strPtr(`C:\data\it's`), Source: "default", Context: "kingbase", PendingRestart: true},
			{Name: "user", Setting: strPtr("plain_val"), Source: "configuration file", PendingRestart: true},
		}}
		r := Params(p)
		if r.Verdict != VerdictWARN || len(r.Findings) != 2 {
			t.Fatalf("verdict=%s findings=%+v", r.Verdict, r.Findings)
		}
		if got := r.Findings[0].Next[1].SQL; got != `ALTER SYSTEM SET ext."select" = E'C:\\data\\it\'s'` {
			t.Errorf("dotted/backslash SQL = %q", got)
		}
		if got := r.Findings[1].Next[1].SQL; got != `ALTER SYSTEM SET "user" = 'plain_val'` {
			t.Errorf("reserved/plain SQL = %q", got)
		}
	})
	t.Run("pending from the default", func(t *testing.T) {
		r := Params(facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{fromDefault}})
		if r.Verdict != VerdictWARN || len(r.Findings) != 1 {
			t.Fatalf("verdict=%s findings=%+v", r.Verdict, r.Findings)
		}
		if s := r.Findings[0].Symptom; !strings.HasPrefix(s, "parameter max_files_per_process was changed but the instance still runs with 100:") {
			t.Errorf("symptom = %q", s)
		}
	})
	t.Run("redacted credentials omit ALTER SYSTEM SET", func(t *testing.T) {
		p := facts.RedactParams(facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
			{Name: "primary_conninfo", Setting: strPtr("host=db password=secret123 port=54321"), Source: "configuration file", Context: "kingbase", PendingRestart: true},
			{Name: "extension.api_token", Setting: strPtr("tok_live_abc"), Source: "configuration file", Context: "kingbase", PendingRestart: true},
		}})
		r := Params(p)
		if r.Verdict != VerdictWARN || len(r.Findings) != 2 {
			t.Fatalf("verdict=%s findings=%+v", r.Verdict, r.Findings)
		}
		for _, f := range r.Findings {
			for _, n := range f.Next {
				if n.Kind == "fix" || strings.Contains(n.SQL, "ALTER SYSTEM SET") || strings.Contains(n.SQL, "<redacted>") {
					t.Fatalf("unsafe fix SQL emitted for redacted parameter: %+v", n)
				}
			}
			if len(f.Next) != 2 || f.Next[1].Kind != "verify" || !strings.Contains(f.Next[1].SQL, "select setting from sys_settings where name =") {
				t.Fatalf("missing safe live-setting verify guidance: %+v", f.Next)
			}
		}
	})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := Params(c.p)
			if r.Verdict != c.verdict || len(r.Findings) != c.n {
				t.Fatalf("verdict=%s findings=%+v", r.Verdict, r.Findings)
			}
			for _, f := range r.Findings {
				if f.ID != "params.pending_restart" || f.Level != LevelWARN || !strings.Contains(f.Symptom, "max_connections") || !strings.Contains(f.Symptom, "kingbase.auto.conf:3") {
					t.Errorf("%+v", f)
				}
			}
		})
	}
}

func strPtr(s string) *string { return &s }
