package scenario

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestStatusVitalSignals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		paused  bool
		days    int64
		disk    facts.InstDisk
		masked  bool
		want    rule.Verdict
		finding string
	}{
		{"healthy", false, -2, facts.InstDisk{Status: facts.StatusOK, Rows: []facts.Disk{{UsedBytes: 50, AvailBytes: 50}}}, false, rule.VerdictOK, ""},
		{"paused", true, -2, facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}, false, rule.VerdictWARN, "repl.replay_paused"},
		{"expiring", false, 30, facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}, false, rule.VerdictWARN, "license.expiring"},
		{"expired overrides pause", true, -1, facts.InstDisk{Status: facts.StatusError}, true, rule.VerdictFAIL, "license.expired"},
		{"warn overrides unknown", true, -2, facts.InstDisk{Status: facts.StatusError}, true, rule.VerdictWARN, "repl.replay_paused"},
		{"masked", false, -2, facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}, true, rule.VerdictUNKNOWN, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("COLUMNS", "80")
			c, i, d, _, u, _ := statusFacts("standby")
			c.Caps.DatabaseMode = "oracle"
			wait := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
				{State: str("active"), WaitEventType: str("Lock"), Sessions: 2, Clients: 2},
				{State: str("active"), WaitEventType: str("Activity"), WaitEvent: str("WalSenderMain"), Sessions: 1, OtherBackends: 1},
				{State: str("idle in transaction"), Sessions: 1, Clients: 1},
			}}
			if tc.masked {
				wait.Rows = append(wait.Rows, facts.Wait{Sessions: 3, Masked: 3})
			}
			down := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{{ApplicationName: str("cascade"), State: str("streaming"), SyncState: str("async"), ReplayLagBytes: i64(2048)}}}
			rep := Status(c, i, d, down, u, tc.disk, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(tc.days)}}}, facts.ReplReplay{Status: facts.StatusOK, Rows: []facts.Replay{{ReplayPaused: tc.paused, ReplayGapBytes: i64(1024)}}}, wait)
			if rep.Verdict != tc.want {
				t.Fatalf("verdict %s, want %s", rep.Verdict, tc.want)
			}
			if tc.finding != "" {
				found := false
				for _, f := range rep.Findings {
					found = found || f.ID == tc.finding
				}
				if !found {
					t.Fatalf("missing %s", tc.finding)
				}
			}
			if !reflect.DeepEqual(rep.Data[facts.InstDownstreamsID].Columns, facts.DownstreamsColumns) || !reflect.DeepEqual(rep.Data[facts.InstDownstreamsID].Rows[0], []any{str("cascade"), (*string)(nil), str("streaming"), str("async")}) {
				t.Fatal("downstream projection changed")
			}
			var before, after, text bytes.Buffer
			if err := rep.WriteJSON(&before); err != nil {
				t.Fatal(err)
			}
			if err := rep.WriteTextAt(&text, "10.10.10.22:54321"); err != nil {
				t.Fatal(err)
			}
			if err := rep.WriteJSON(&after); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Bytes(), after.Bytes()) || rep.Command != "status" {
				t.Fatal("text rendering changed JSON")
			}
			for _, line := range strings.Split(text.String(), "\n") {
				if len(line) > 80 {
					t.Fatalf("wide line: %s", line)
				}
			}
			for _, want := range []string{"oracle", "INSTANCE\n--------", "REPLICATION\n-----------", "STORAGE\n-------", "3 clients, 1 background/workers", "2 lock waits, 0 non-lock waits", "idle-in-txn", "replay_lag", "2048 bytes"} {
				if !strings.Contains(text.String(), want) {
					t.Errorf("missing %s:\n%s", want, text.String())
				}
			}
			if tc.disk.Status == facts.StatusNotApplicable {
				for _, want := range []string{"data_disk", "unavailable (remote connection)", "local disk was not inspected"} {
					if !strings.Contains(text.String(), want) {
						t.Error(text.String())
					}
				}
			}
			if tc.masked && (len(rep.Redacted) != 3 || !strings.Contains(text.String(), "COVERAGE\n--------") || !strings.Contains(text.String(), "inst.disk:") || !strings.Contains(text.String(), "REDACTED\n--------") || !strings.Contains(text.String(), "wait.summary: 3 rows, 3 fields masked") || !strings.Contains(text.String(), "masked/redacted")) {
				t.Error(text.String())
			}
		})
	}
}
