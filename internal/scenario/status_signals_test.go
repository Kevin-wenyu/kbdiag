package scenario

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func quietSignals(d facts.InstDisk) StatusSignals {
	mounts := facts.SpaceDisk{Status: d.Status, Reason: d.Reason}
	for _, disk := range d.Rows {
		disk.FSID = "data"
		mounts.Rows = []facts.Mount{{Kind: "data_directory", Disk: disk}, {Kind: "wal", Disk: disk}}
	}
	return StatusSignals{Disk: mounts, Sync: facts.ReplSync{Status: facts.StatusNotApplicable}, Archive: facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "off"}}}, Slots: facts.SlotList{Status: facts.StatusOK}, Lock: facts.StatusLockWait{Status: facts.StatusNotApplicable}}
}
func signalReport(role string, change func(*StatusSignals, *facts.WaitSummary)) *report.Report {
	c, i, d, _, u, disk := statusFacts(role)
	s := quietSignals(disk)
	waits := facts.WaitSummary{Status: facts.StatusOK}
	change(&s, &waits)
	return Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, waits)
}
func signalText(t *testing.T, r *report.Report, want rule.Verdict, parts ...string) string {
	t.Helper()
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	if r.Verdict != want || strings.Count(text, "\n") > 22 {
		t.Fatal(text)
	}
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Fatalf("missing %q:\n%s", p, text)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if len(line) > 80 {
			t.Fatal(line)
		}
	}
	return text
}

func TestStatusWALFilesystems(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		status   facts.Status
		verdict  rule.Verdict
		show     bool
	}{
		{"same", "data", facts.StatusOK, rule.VerdictOK, false},
		{"independent", "wal", facts.StatusOK, rule.VerdictFAIL, true},
		{"unreadable", "", facts.StatusError, rule.VerdictUNKNOWN, true},
		{"bind alias", "data", facts.StatusOK, rule.VerdictOK, false},
		{"remote", "", facts.StatusNotApplicable, rule.VerdictOK, false},
		{"unknown device", "", facts.StatusOK, rule.VerdictUNKNOWN, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := signalReport("primary", func(s *StatusSignals, _ *facts.WaitSummary) {
				s.Disk.Status = tc.status
				s.Disk.Rows[1] = facts.Mount{Kind: "wal", MountPoint: "/other", Disk: facts.Disk{FSID: tc.id, UsedBytes: 97, AvailBytes: 3}}
				if tc.status == facts.StatusError {
					s.Disk.Rows = s.Disk.Rows[:1]
				}
				if tc.status == facts.StatusNotApplicable {
					s.Disk.Rows = nil
				}
			})
			text := signalText(t, r, tc.verdict, "data_disk")
			if strings.Contains(text, "wal_disk") != tc.show || tc.status == facts.StatusError && !strings.Contains(text, "185 GB avail") {
				t.Fatal(text)
			}
		})
	}
}

func TestStatusArchiveAndSlots(t *testing.T) {
	now := time.Now()
	old := now.Add(-time.Hour)
	for _, tc := range []struct {
		role, mode, cmd string
		success         *time.Time
		want            string
	}{
		{"primary", "on", "true", nil, "archive.noop"}, {"primary", "on", "cp /secret", nil, "archive.failing"},
		{"primary", "off", "true", nil, ""}, {"primary", "on", "cp /secret", &now, ""},
		{"standby", "on", "true", nil, ""}, {"standby", "always", "true", nil, "archive.noop"},
	} {
		r := signalReport(tc.role, func(s *StatusSignals, _ *facts.WaitSummary) {
			s.Archive.Rows[0] = facts.Archiver{Mode: tc.mode, Command: &tc.cmd, LastFailedTime: &old, LastArchivedTime: tc.success}
		})
		var b bytes.Buffer
		r.WriteJSON(&b)
		if !reflect.DeepEqual(r.Data["archive.status"].Rows[0][1], (*string)(nil)) || strings.Contains(b.String(), "/secret") || !strings.Contains(b.String(), `"archive_command"`) {
			t.Fatal(b.String())
		}
		if tc.want == "" {
			signalText(t, r, rule.VerdictOK)
		} else if r.Verdict != rule.VerdictWARN || r.Findings[0].ID != tc.want {
			t.Fatal(r.Findings)
		}
	}
	xmin := uint64(7)
	r := signalReport("primary", func(s *StatusSignals, _ *facts.WaitSummary) {
		s.Slots.Rows = []facts.Slot{{Name: "a", RetainedWALBytes: i64(47)}, {Name: "b", RetainedWALBytes: i64(50)}, {Name: "c", RetainedWALBytes: i64(0), Xmin: &xmin}, {Name: "d", Active: true}}
	})
	signalText(t, r, rule.VerdictWARN, "inactive slots=3  max_retained=50 B  slot=b  xmin_holders=1", "kbdiag ha slots")
}

func TestStatusLockCoverage(t *testing.T) {
	for _, tc := range []struct {
		n       int
		max     *float64
		verdict rule.Verdict
		want    string
	}{
		{0, nil, rule.VerdictUNKNOWN, "unknown"}, {1, f64(47), rule.VerdictUNKNOWN, "max_observed=47s  coverage=1/2"}, {2, f64(47), rule.VerdictOK, "max=47s"},
	} {
		r := signalReport("primary", func(s *StatusSignals, _ *facts.WaitSummary) {
			s.Lock = facts.StatusLockWait{Status: facts.StatusOK, Total: 2, Covered: tc.n, MaxS: tc.max}
		})
		if strings.Contains(signalText(t, r, tc.verdict, tc.want), "max=0s") {
			t.Fatal("synthetic age")
		}
	}
}

func statusBusy() *report.Report {
	c, i, d, _, u, disk := statusFacts("primary")
	c.Database = "kingbase"
	c.Caps.DatabaseMode = "oracle"
	i.Rows[0].Connections = 86
	s := quietSignals(disk)
	s.Sync = facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("ANY 1 (node2)"), Commit: "remote_apply"}}}
	s.Disk.Rows[1].FSID = "wal"
	s.Disk.Rows[1].UsedBytes = 58 << 30
	s.Disk.Rows[1].AvailBytes = 42 << 30
	s.Lock = facts.StatusLockWait{Status: facts.StatusOK, Total: 12, Covered: 12, MaxS: f64(47)}
	waits := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{State: str("active"), Clients: 9, Sessions: 9},
		{State: str("active"), Clients: 10, Sessions: 10, WaitEventType: str("Lock"), WaitEvent: str("transactionid")},
		{State: str("active"), Clients: 2, Sessions: 2, WaitEventType: str("Lock"), WaitEvent: str("relation")},
		{State: str("idle in transaction"), Clients: 3, Sessions: 3, OldestXactS: f64(5520)},
		{State: str("idle"), Clients: 56, Sessions: 56},
	}}
	return Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, waits)
}

func TestStatusSignalsText(t *testing.T) {
	r := statusBusy()
	signalText(t, r, rule.VerdictWARN, "WARN  sync candidates=0/1  synchronous_commit=remote_apply", "WARN  oldest_xact=1h32m  state=idle in transaction  threshold=5m", "NEXT\n  kbdiag ha repl\n  kbdiag lock")
	if r.Data["wait.summary"].Meta["oldest_xact_s"] != 5520.0 || len(r.Data["wait.summary"].Rows[0]) != 5 {
		t.Fatal(r.Data["wait.summary"])
	}
	assertGolden(t, "status_busy", r)
	c, i, d, _, u, disk := statusFacts("primary")
	c.Database = "kingbase"
	c.Caps.DatabaseMode = "oracle"
	s := quietSignals(disk)
	s.Sync = facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("ANY 1 (node2)"), Commit: "remote_apply"}}}
	down := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{{ApplicationName: str("node2"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)}}}
	render := func() *report.Report {
		return Status(c, i, d, down, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
	}
	r = render()
	text := signalText(t, r, rule.VerdictOK, "sync=1/1  replay_gap=0 B")
	if strings.Count(text, "\n") > 15 || strings.Contains(text, "NEXT") {
		t.Fatal(text)
	}
	assertGolden(t, "status_sync", r)
	s.Sync.Rows[0].StandbyNames = nil
	if strings.Contains(signalText(t, render(), rule.VerdictOK), "sync=") {
		t.Fatal("pure async")
	}
}

func TestStatusMissingSignals(t *testing.T) {
	r := signalReport("primary", func(s *StatusSignals, w *facts.WaitSummary) {
		s.Slots.Status = facts.StatusError
		w.Rows = []facts.Wait{{Sessions: 3, Masked: 3}}
	})
	text := signalText(t, r, rule.VerdictUNKNOWN, "masked=3", "slot.list unknown")
	if strings.Contains(text, "oldest_xact") || strings.Contains(text, "clients      0") {
		t.Fatal(text)
	}
}

func TestStatusSlotRetentionUnknownAndHorizon(t *testing.T) {
	xid := uint64(100)
	for _, tc := range []struct {
		slot facts.Slot
		want string
	}{
		{facts.Slot{Name: "never"}, "max_retained=0 B"},
		{facts.Slot{Name: "unknown", RestartLSN: str("0/1")}, "max_retained=unknown"},
		{facts.Slot{Name: "logical", CatalogXmin: &xid, RetainedWALBytes: i64(0)}, "max_retained=0 B  slot=logical  xmin_holders=1"},
	} {
		r := signalReport("primary", func(s *StatusSignals, _ *facts.WaitSummary) { s.Slots.Rows = []facts.Slot{tc.slot} })
		signalText(t, r, rule.VerdictWARN, tc.want)
	}
}
