package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestValidateJSONContractValidReports(t *testing.T) {
	ctx := facts.Context{
		Version:     "KingbaseES V008R006C009B0014",
		Role:        "primary",
		Location:    "local",
		User:        "system",
		Database:    "test",
		Endpoint:    "/tmp/.s.KINGBASE.54321",
		CollectedAt: time.Unix(1700000000, 0).UTC(),
	}
	cause := "idle transaction holding snapshot"
	r := New("sessions", ctx, rule.Result{
		Verdict: rule.VerdictWARN,
		Findings: []rule.Finding{{
			ID:      "session.idle_in_txn",
			Level:   rule.LevelWARN,
			Symptom: "session 101 idle in transaction",
			Cause:   &cause,
			Evidence: []rule.Evidence{{
				ProbeID: facts.SessionActivityID,
				Fields:  map[string]any{"pid": 101},
			}},
			Next: []rule.Next{{
				Kind:    "verify",
				Command: "kbdiag session 101",
				Note:    "inspect session",
			}},
		}},
	})
	r.AddProbe(facts.SessionActivityID, facts.StatusOK, "", []string{"pid", "state"}, [][]any{{101, "idle in transaction"}}, 50)
	r.SetProbeMeta(facts.SessionActivityID, map[string]any{"total": 1})
	r.AddProbe("repl.sync", facts.StatusNotApplicable, "primary", []string{"mode"}, nil, 0)
	r.AddRedacted([]facts.Redaction{{ProbeID: facts.SessionActivityID, Field: "query", Reason: "insufficient privilege", RowsAffected: 1}})

	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	if err := ValidateJSONContract(buf.Bytes()); err != nil {
		t.Fatalf("ValidateJSONContract failed on valid report: %v\n%s", err, buf.String())
	}
}

func TestValidateJSONContractRejectsMalformedReports(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "missing top-level key",
			raw:  `{"command":"status","verdict":"OK","context":{"version":"","role":"primary","location":"local","user":"system","collected_at":"2026-01-01T00:00:00Z"},"data":{},"findings":[]}`,
			want: `missing top-level key "redacted"`,
		},
		{
			name: "null findings",
			raw:  `{"command":"status","verdict":"OK","context":{"version":"","role":"primary","location":"local","user":"system","collected_at":"2026-01-01T00:00:00Z"},"data":{},"findings":null,"redacted":[]}`,
			want: "findings must be a non-null array",
		},
		{
			name: "row width mismatch",
			raw:  `{"command":"status","verdict":"OK","context":{"version":"","role":"primary","location":"local","user":"system","collected_at":"2026-01-01T00:00:00Z"},"data":{"p":{"status":"ok","reason":null,"columns":["a","b"],"rows":[[1]],"truncated":0}},"findings":[],"redacted":[]}`,
			want: "width 1 != columns 2",
		},
		{
			name: "skipped probe with rows",
			raw:  `{"command":"status","verdict":"UNKNOWN","context":{"version":"","role":"primary","location":"local","user":"system","collected_at":"2026-01-01T00:00:00Z"},"data":{"p":{"status":"skipped","reason":"denied","columns":["a"],"rows":[[1]],"truncated":0}},"findings":[],"redacted":[]}`,
			want: `must not carry 1 rows`,
		},
		{
			name: "invalid verdict",
			raw:  `{"command":"status","verdict":"BOGUS","context":{"version":"","role":"primary","location":"local","user":"system","collected_at":"2026-01-01T00:00:00Z"},"data":{},"findings":[],"redacted":[]}`,
			want: "invalid verdict",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateJSONContract([]byte(tc.raw))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}
