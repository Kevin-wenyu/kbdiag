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
	t.Setenv("COLUMNS", "")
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
		if len(line) > 120 {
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
	down := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{{ApplicationName: str("node2"), ClientAddr: str("192.168.105.11"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)}}}
	render := func() *report.Report {
		return Status(c, i, d, down, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
	}
	r = render()
	text := signalText(t, r, rule.VerdictOK, "replication  node2  192.168.105.11  streaming  quorum  sync=1/1  replay_gap=0 B")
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
		s.Slots.Reason = "slot query failed"
		w.Rows = []facts.Wait{{Sessions: 3, Masked: 3}}
	})
	text := signalText(t, r, rule.VerdictUNKNOWN, "clients: masked=3", "slots: slot query failed")
	if strings.Contains(text, "oldest_xact") || strings.Contains(text, "clients      0") {
		t.Fatal(text)
	}
}

func TestStatusUpstreamNoteAndMoreLevels(t *testing.T) {
	// 1. inst.upstream + another WARN: note must sit immediately under inst.upstream, not under oldest_xact.
	c, i, d, _, u, disk := statusFacts("standby")
	u.Rows[0].LastMsgAgeS = f64(47)
	s := quietSignals(disk)
	waits := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{State: str("idle in transaction"), Clients: 1, Sessions: 1, OldestXactS: f64(600)},
	}}
	r := Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusOK, Rows: []facts.Replay{{ReplayGapBytes: i64(0)}}}, waits)
	text := signalText(t, r, rule.VerdictWARN, "WARN  WAL receiver stale: last_msg=47s > wal_receiver_timeout=30s\n      Primary-to-standby gap unknown.\nWARN  oldest_xact=10m")
	if strings.Contains(text, "threshold=5m\n      Primary-to-standby gap unknown.") {
		t.Fatalf("upstream note attached to wrong alert:\n%s", text)
	}

	// 2. Overflow with multiple FAILs pushing inst.upstream out: no ghost note, and More must count FAIL separately.
	i.Rows[0].Connections = 99
	s.Disk.Rows[0].Disk.UsedBytes = 97
	s.Disk.Rows[0].Disk.AvailBytes = 3
	s.Disk.Rows[1] = facts.Mount{Kind: "wal", Disk: facts.Disk{FSID: "wal", UsedBytes: 98, AvailBytes: 2}}
	r2 := Status(c, i, d, facts.ReplDownstreams{Status: facts.StatusOK}, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-1)}}}, facts.ReplReplay{Status: facts.StatusOK, Rows: []facts.Replay{{ReplayPaused: true, ReplayGapBytes: i64(0)}}}, waits)
	r2.Findings = append(r2.Findings,
		report.Finding{ID: "extra.fail1", Level: rule.LevelFAIL, Symptom: "synthetic failure one"},
		report.Finding{ID: "extra.fail2", Level: rule.LevelFAIL, Symptom: "synthetic failure two"},
		report.Finding{ID: "extra.fail3", Level: rule.LevelFAIL, Symptom: "synthetic failure three"},
	)
	text2 := signalText(t, r2, rule.VerdictFAIL, "More  1 FAIL, 3 WARN  (see --json)")
	if strings.Contains(text2, "Primary-to-standby gap unknown.") {
		t.Fatalf("ghost upstream note printed when inst.upstream was truncated:\n%s", text2)
	}
}

func TestStatusReplicationIPAndMasking(t *testing.T) {
	c, i, d, _, u, disk := statusFacts("primary")
	s := quietSignals(disk)
	s.Sync = facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("ANY 1 (node2, node3)"), Commit: "remote_apply"}}}
	makeRep := func(down facts.ReplDownstreams) *report.Report {
		return Status(c, i, d, down, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
	}

	// 2 standbys: per-line with IP and non-zero replay_lag_s.
	r2 := makeRep(facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
		{ApplicationName: str("node2"), ClientAddr: str("192.168.105.11"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)},
		{ApplicationName: str("node3"), ClientAddr: str("192.168.105.12"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(12 << 20), ReplayLagS: f64(4)},
	}})
	signalText(t, r2, rule.VerdictOK,
		"replication  node2  192.168.105.11  streaming  quorum  sync=2/1  replay_gap=0 B",
		"             node3  192.168.105.12  streaming  quorum  replay_gap=12 MB (lag 4s)",
	)

	// 4 standbys (>3): summary line with independent byte-gap and time-lag maxima from different replicas.
	four := []facts.Replica{
		{ApplicationName: str("node2"), ClientAddr: str("192.168.105.11"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(12 << 20), ReplayLagS: f64(1)},
		{ApplicationName: str("node3"), ClientAddr: str("192.168.105.12"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(2 << 20), ReplayLagS: f64(15)},
		{ApplicationName: str("node4"), ClientAddr: str("192.168.105.13"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(1 << 20), ReplayLagS: f64(2)},
		{ApplicationName: str("node5"), ClientAddr: str("192.168.105.14"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0), ReplayLagS: f64(0)},
	}
	signalText(t, makeRep(facts.ReplDownstreams{Status: facts.StatusOK, Rows: four}), rule.VerdictOK,
		"replication  streaming=4/4  sync=4/1  max_replay_gap=12 MB  max_replay_lag=15s",
	)

	// 4 standbys all masked: must report unknown (masked), never streaming=0/4.
	allMasked := []facts.Replica{{}, {}, {}, {}}
	textMasked := signalText(t, makeRep(facts.ReplDownstreams{Status: facts.StatusOK, Rows: allMasked}), rule.VerdictUNKNOWN,
		"replication  unknown (masked)",
	)
	if strings.Contains(textMasked, "streaming=0/4") {
		t.Fatalf("false streaming=0/4 on masked standbys:\n%s", textMasked)
	}

	// 4 standbys partially masked (2 visible streaming + 2 masked): must report masked=2, never streaming=2/4.
	partial := []facts.Replica{
		{ApplicationName: str("node2"), ClientAddr: str("192.168.105.11"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)},
		{ApplicationName: str("node3"), ClientAddr: str("192.168.105.12"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(1024)},
		{}, {},
	}
	textPartial := signalText(t, makeRep(facts.ReplDownstreams{Status: facts.StatusOK, Rows: partial}), rule.VerdictUNKNOWN,
		"replication  streaming=2/2  masked=2  visible_max_replay_gap=1024 B",
	)
	if strings.Contains(textPartial, "streaming=2/4") {
		t.Fatalf("false streaming=2/4 on partially masked standbys:\n%s", textPartial)
	}
}

func TestStatusRedactionAccumulationAndUnknownMerge(t *testing.T) {
	r := signalReport("primary", func(s *StatusSignals, w *facts.WaitSummary) {
		// Same probe with two distinct redaction reasons: 3 insufficient_privilege + 2 track_activities_off = 5.
		w.Rows = []facts.Wait{
			{Sessions: 3, Masked: 3},
			{State: str("disabled"), Sessions: 2},
		}
		// data_disk and wal_disk share insufficient_privilege and must merge into one UNKNOWN line.
		s.Disk = facts.SpaceDisk{Status: facts.StatusSkipped, Reason: "insufficient_privilege: data_directory is not visible"}
	})
	text := signalText(t, r, rule.VerdictUNKNOWN,
		"UNKNOWN  clients: masked=5",
		"UNKNOWN  data_disk, wal_disk: insufficient_privilege",
	)
	for _, internalID := range []string{"wait.summary", "inst.disk", "status.wal_disk"} {
		if strings.Contains(text, internalID) {
			t.Fatalf("internal probe ID %q leaked into text:\n%s", internalID, text)
		}
	}
}

func TestStatusWideNoSilentTruncation(t *testing.T) {
	c, i, d, _, u, disk := statusFacts("primary")
	longDir := "/mnt/enterprise-storage/kingbase/production/cluster-east-01/v8r6/primary/data_directory"
	longNode := "prod-kes-standby-east-az2-node01"
	ip := "10.240.128.199"
	i.Rows[0].DataDirectory = &longDir
	s := quietSignals(disk)
	down := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
		{ApplicationName: &longNode, ClientAddr: &ip, State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)},
	}}
	r := Status(c, i, d, down, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
	text := signalText(t, r, rule.VerdictOK, longDir, longNode, ip)
	if strings.Contains(text, "...") {
		t.Fatalf("unexpected silent truncation:\n%s", text)
	}
}

func TestStatusStandbyNarrowPreservesSlot(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	r := statusReport(statusFacts("standby"))
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	for _, want := range []string{"receiver     streaming", "from=192.168.105.10:54321", "slot=repmgr_slot_2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q under COLUMNS=60:\n%s", want, text)
		}
	}
}

func TestStatusSyncLabelOnFirstVisibleStandby(t *testing.T) {
	c, i, d, _, u, disk := statusFacts("primary")
	s := quietSignals(disk)
	s.Sync = facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("ANY 1 (node2, node3)"), Commit: "remote_apply"}}}
	down := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
		{},
		{ApplicationName: str("node3"), ClientAddr: str("192.168.105.12"), State: str("streaming"), SyncState: str("quorum"), ReplayLagBytes: i64(0)},
	}}
	r := Status(c, i, d, down, u, s, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, facts.ReplReplay{Status: facts.StatusNotApplicable}, facts.WaitSummary{Status: facts.StatusOK})
	r.SetProbeMeta(facts.ReplSyncID, map[string]any{"required": 1, "available": 1})
	signalText(t, r, rule.VerdictUNKNOWN,
		"replication  unknown (masked)",
		"             node3  192.168.105.12  streaming  quorum  sync=1/1  replay_gap=0 B",
	)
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
