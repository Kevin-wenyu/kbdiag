package scenario

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestMain(m *testing.M) {
	_ = os.Unsetenv("COLUMNS")
	os.Exit(m.Run())
}

func i32(v int32) *int32 { return &v }
func i64(v int64) *int64 { return &v }

var cst = time.FixedZone("CST", 8*3600)

func prdContext(role, user, location string, h, m, s int) facts.Context {
	return facts.Context{Version: "KingbaseES V008R006C009B0014", Role: role, Location: location, User: user,
		CollectedAt: time.Date(2026, 9, 23, h, m, s, 0, cst)}
}

// assertPRD compares a report's JSON with the PRD §5.1 example of the same name.
func assertPRD(t *testing.T, name string, rep *report.Report) {
	t.Helper()
	var buf bytes.Buffer
	if err := rep.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	// Status adds probes while preserving every historical field and value.
	if strings.HasPrefix(name, "status") {
		data := got.(map[string]any)["data"].(map[string]any)
		for _, id := range []string{"license.info", "repl.replay", "wait.summary", "repl.downstreams", "status.wal_disk", "status.lock_wait", "archive.status", "repl.sync", "slot.list"} {
			delete(data, id)
		}
	}
	if name == "txn" {
		data := got.(map[string]any)["data"].(map[string]any)
		for _, id := range []string{facts.TxnFeedbackID, facts.TxnHorizonID, facts.TxnHorizonHoldersID} {
			delete(data, id)
		}
	}
	if want := prdExample(t, name); !reflect.DeepEqual(got, want) {
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("JSON differs from PRD §5.1 %s example\n got: %s\nwant: %s", name, buf.String(), w)
	}
}

// lockFacts reproduces the lock injection behind the session and locks examples.
func lockFacts(wait float64) facts.LockList {
	rel := str("public.kbdiag_inj_lock")
	return facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(236153), Locktype: "relation", Relation: rel, Mode: "AccessExclusiveLock", Granted: true},
		{PID: i32(236153), Locktype: "virtualxid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(236155), Locktype: "relation", Relation: rel, Mode: "AccessShareLock", WaitS: f64(wait), WaitExact: true, BlockedBy: []int32{236153}},
		{PID: i32(236155), Locktype: "virtualxid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(3000), Locktype: "relation", Relation: str("public.other"), Mode: "RowExclusiveLock", Granted: true},
	}}
}

func TestSessionMatchesPRD(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 236153, Usename: str("system"), State: str("idle in transaction"), StateAgeS: f64(50)},
		{PID: 236155, Usename: str("system"), Datname: str("test"), ApplicationName: str("kbdiag_inj_lock_waiter"),
			BackendType: str("client backend"), State: str("active"), BackendXmin: xid(5860),
			XactAgeS: f64(42), QueryAgeS: f64(42), StateAgeS: f64(42),
			WaitEventType: str("Lock"), WaitEvent: str("relation"), Query: str("select count(*) from kbdiag_inj_lock;")},
	}}
	l := lockFacts(42)
	// the waiter's own granted virtualxid lock is not in the PRD example
	l.Rows = append(l.Rows[:3], l.Rows[4])
	rep, found := Session(prdContext("primary", "system", "local", 21, 41, 10), a, l, SessionOptions{PID: 236155, Thresholds: rule.Defaults})
	if !found {
		t.Fatal("found = false")
	}
	assertPRD(t, "session", rep)
}

func TestSessionShowsWhoItBlocks(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 236153, State: str("idle in transaction"), StateAgeS: f64(50)}}}
	rep, _ := Session(prdContext("primary", "system", "local", 0, 0, 0), a, lockFacts(42), SessionOptions{PID: 236153, Thresholds: rule.Defaults})
	var pids []any
	for _, r := range rep.Data[facts.LockListID].Rows {
		pids = append(pids, r[0])
	}
	// its own two locks, and the lock of the session it blocks
	if len(pids) != 3 {
		t.Errorf("lock rows = %v", pids)
	}
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 1 || rep.Findings[0].ID != "lock.waiting" {
		t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}
}

func TestSessionNotFound(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 1}}}
	rep, found := Session(prdContext("primary", "system", "local", 0, 0, 0), a, lockFacts(42), SessionOptions{PID: 99, Thresholds: rule.Defaults})
	if found || rep.Verdict != rule.VerdictUNKNOWN || len(rep.Data[facts.LockListID].Rows) != 0 {
		t.Errorf("found=%v verdict=%s", found, rep.Verdict)
	}
	// activity not collected: we cannot say it is missing
	a.Status = facts.StatusSkipped
	if _, found := Session(prdContext("primary", "system", "local", 0, 0, 0), a, lockFacts(42), SessionOptions{PID: 99, Thresholds: rule.Defaults}); !found {
		t.Error("a skipped probe must not report the pid as missing")
	}
}

func TestLocksMatchesPRD(t *testing.T) {
	rep := Locks(prdContext("primary", "system", "local", 21, 41, 12), lockFacts(44), LocksOptions{Limit: 50, Thresholds: rule.Defaults})
	assertPRD(t, "locks", rep)
}

func TestLocksLimitDoesNotHideFindings(t *testing.T) {
	l := lockFacts(44)
	rep := Locks(prdContext("primary", "system", "local", 0, 0, 0), l, LocksOptions{Limit: 1, Thresholds: rule.Defaults})
	p := rep.Data[facts.LockListID]
	if len(p.Rows) != 1 || p.Truncated != 1 || len(rep.Findings) != 1 {
		t.Errorf("rows=%d truncated=%d findings=%d", len(p.Rows), p.Truncated, len(rep.Findings))
	}
}

func TestLocksRedacted(t *testing.T) {
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{PID: i32(1), Locktype: "relation", Masked: true}}}
	rep := Locks(prdContext("primary", "kbdiag_ro", "remote", 0, 0, 0), l, LocksOptions{Limit: 50, Thresholds: rule.Defaults})
	if rep.Verdict != rule.VerdictUNKNOWN || len(rep.Redacted) != 1 || rep.Redacted[0].Field != "wait_s" || rep.Redacted[0].RowsAffected != 1 {
		t.Errorf("verdict=%s redacted=%+v", rep.Verdict, rep.Redacted)
	}
}

func TestTxnMatchesPRD(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 5000, BackendType: str("walreceiver")},
		{PID: 5001, BackendType: str("startup")},
	}}
	p := facts.TxnPrepared{Status: facts.StatusNotApplicable, Reason: "a standby cannot see the primary's two-phase transactions: run kbdiag txn on the primary"}
	slots := facts.SlotList{Status: facts.StatusOK}
	rep := Txn(prdContext("standby", "system", "local", 21, 45, 0), a, p, TxnOptions{Limit: 50, Thresholds: rule.Defaults, Slots: &slots})
	assertPRD(t, "txn", rep)
}

func TestTxnShowsOnlyTransactions(t *testing.T) {
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 1, XactAgeS: f64(3)},
		{PID: 2, BackendXID: xid(10)},
		{PID: 3, BackendXmin: xid(9)},
		{PID: 4, State: str("idle")},
		{PID: 5, Query: str("<insufficient privilege>")},
		{PID: 6, State: str("disabled")},
	}}
	rep := Txn(prdContext("primary", "system", "local", 0, 0, 0), a, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{Limit: 50, Thresholds: rule.Defaults})
	var pids []any
	for _, r := range rep.Data[facts.SessionActivityID].Rows {
		pids = append(pids, r[0])
	}
	if !reflect.DeepEqual(pids, []any{int32(1), int32(2), int32(3), int32(5), int32(6)}) {
		t.Errorf("rows = %v", pids)
	}
	if rep.Verdict != rule.VerdictUNKNOWN || len(rep.Redacted) == 0 {
		t.Errorf("verdict=%s redacted=%d", rep.Verdict, len(rep.Redacted))
	}
}

func TestWaitsMatchesPRD(t *testing.T) {
	w := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{Sessions: 7, PIDs: []int32{3120, 3121, 3125, 236153, 236155, 236188, 236201}, Masked: 7},
		{State: str("active"), Sessions: 1, PIDs: []int32{237010}},
	}}
	assertPRD(t, "waits", Waits(prdContext("primary", "kbdiag_ro", "remote", 21, 47, 30), w))
}

// statusFacts is what node1 (primary) and node2 (standby) reported on
// 2026-09-26 18:28 (chronicle/2026-09-26.md, "status 打磨").
func statusFacts(role string) (facts.Context, facts.InstInfo, facts.InstDatabases, facts.InstDownstreams, facts.InstUpstream, facts.InstDisk) {
	c := facts.Context{Version: "KingbaseES V008R006C009B0014", Role: role, Location: "local", User: "system",
		CollectedAt: time.Date(2026, 9, 26, 18, 28, 9, 0, cst)}
	info := facts.Info{Version: "V008R006C009B0014", StartTime: time.Date(2026, 9, 20, 22, 19, 13, 0, cst), UptimeS: 504535,
		Connections: 6, MaxConnections: 100, SuperuserReserved: 3, DataDirectory: str("/home/kingbase/cluster/install/kingbase/data"), Port: 54321}
	d := facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{
		{Datname: "esrep", SizeBytes: i64(15614003)}, {Datname: "kingbase", SizeBytes: i64(15024179)}, {Datname: "mydb", SizeBytes: i64(14877187)},
		{Datname: "security", SizeBytes: i64(14844419)}, {Datname: "test", SizeBytes: i64(340459571)},
	}}
	n := facts.InstDownstreams{Status: facts.StatusOK, Rows: []facts.Downstream{
		{ApplicationName: str("node2"), ClientAddr: str("192.168.105.11"), State: str("streaming"), SyncState: str("quorum")},
	}}
	u := facts.InstUpstream{Status: facts.StatusNotApplicable, Reason: "primary"}
	disk := facts.Disk{TotalBytes: 213452304384, UsedBytes: 15089946624, AvailBytes: 198362357760}
	if role == "standby" {
		c.CollectedAt = c.CollectedAt.Add(time.Second)
		info.StartTime, info.UptimeS, info.Connections = time.Date(2026, 9, 23, 15, 44, 58, 0, cst), 268991, 3
		n.Rows = nil
		u = facts.InstUpstream{Status: facts.StatusOK, Rows: []facts.Upstream{{Status: str("streaming"), SenderHost: str("192.168.105.10"),
			SenderPort: i32(54321), SlotName: str("repmgr_slot_2"), LastMsgAgeS: f64(8.0), WALReceiverTimeoutS: f64(30)}}}
		disk = facts.Disk{TotalBytes: 213452304384, UsedBytes: 12501807104, AvailBytes: 200950497280}
	}
	return c, facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{info}}, d, n, u, facts.InstDisk{Status: facts.StatusOK, Rows: []facts.Disk{disk}}
}

// statusReport extends the historical captures with healthy vital signals.
func statusReport(c facts.Context, i facts.InstInfo, d facts.InstDatabases, n facts.InstDownstreams, u facts.InstUpstream, disk facts.InstDisk) *report.Report {
	down := facts.ReplDownstreams{Status: n.Status, Reason: n.Reason}
	for _, row := range n.Rows {
		down.Rows = append(down.Rows, facts.Replica{ApplicationName: row.ApplicationName, ClientAddr: row.ClientAddr, State: row.State, SyncState: row.SyncState, ReplayLagBytes: i64(0)})
	}
	replay := facts.ReplReplay{Status: facts.StatusNotApplicable, Reason: "primary"}
	if c.Role == "standby" {
		replay = facts.ReplReplay{Status: facts.StatusOK, Rows: []facts.Replay{{ReplayGapBytes: i64(0)}}}
	}
	return Status(c, i, d, down, u, quietSignals(disk), facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}, replay, facts.WaitSummary{Status: facts.StatusOK})
}

func TestStatusMatchesPRD(t *testing.T) {
	assertPRD(t, "status", statusReport(statusFacts("primary")))
}

func TestStatusStandbyMatchesPRD(t *testing.T) {
	assertPRD(t, "status（备库）", statusReport(statusFacts("standby")))
}

func assertGolden(t *testing.T, name string, rep *report.Report) {
	t.Helper()
	t.Setenv("COLUMNS", "")
	checkContract(t, rep)
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", name+".txt.golden")
	if *update {
		if err := os.WriteFile(golden, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != string(want) {
		t.Errorf("text output differs from %s (run go test -update after review)\n got:\n%s\nwant:\n%s", golden, buf.String(), want)
	}
}

// The first three goldens are the drafts the user confirmed on 2026-09-26.
func TestStatusText(t *testing.T) {
	t.Run("primary", func(t *testing.T) { assertGolden(t, "status_primary", statusReport(statusFacts("primary"))) })
	t.Run("standby", func(t *testing.T) { assertGolden(t, "status_standby", statusReport(statusFacts("standby"))) })
	t.Run("standby without walreceiver, remote", func(t *testing.T) {
		c, i, d, n, _, _ := statusFacts("standby")
		c.Location = "remote"
		rep := statusReport(c, i, d, n, facts.InstUpstream{Status: facts.StatusOK}, facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"})
		if rep.Verdict != rule.VerdictWARN {
			t.Errorf("verdict = %s", rep.Verdict)
		}
		assertGolden(t, "status_standby_no_walreceiver", rep)
	})
	// the slot.sh injection: SIGSTOP leaves the status at streaming while
	// last_msg grows past wal_receiver_timeout
	t.Run("standby with a stuck walreceiver", func(t *testing.T) {
		c, i, d, n, u, disk := statusFacts("standby")
		u.Rows[0].LastMsgAgeS = f64(47.3)
		rep := statusReport(c, i, d, n, u, disk)
		if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 1 || rep.Findings[0].ID != "inst.upstream" {
			t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
		}
		assertGolden(t, "status_standby_stuck", rep)
	})
	// kbdiag_ro without sys_monitor, every usable slot taken: masked cells,
	// a hidden size, nothing collected for the disk.
	t.Run("masked and full", func(t *testing.T) {
		c, i, d, _, _, _ := statusFacts("primary")
		c.User = "kbdiag_ro"
		i.Rows[0].Connections, i.Rows[0].DataDirectory = 99, nil
		d.Rows[0].SizeBytes = nil
		n := facts.InstDownstreams{Status: facts.StatusOK, Rows: []facts.Downstream{{ApplicationName: str("node2")}}}
		rep := statusReport(c, i, d, n, facts.InstUpstream{Status: facts.StatusNotApplicable, Reason: "primary"},
			facts.InstDisk{Status: facts.StatusSkipped, Reason: "insufficient_privilege: data_directory is not visible"})
		if rep.Verdict != rule.VerdictFAIL {
			t.Errorf("verdict = %s", rep.Verdict)
		}
		assertGolden(t, "status_masked_full", rep)
	})
	t.Run("standby, status hidden, info error", func(t *testing.T) {
		c, _, d, n, _, _ := statusFacts("standby")
		u := facts.InstUpstream{Status: facts.StatusOK, Rows: []facts.Upstream{{}}}
		rep := statusReport(c, facts.InstInfo{Status: facts.StatusError, Reason: "42P01: relation does not exist"}, d, n, u,
			facts.InstDisk{Status: facts.StatusSkipped, Reason: "inst.info was not collected, so data_directory is unknown"})
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Errorf("verdict = %s", rep.Verdict)
		}
		assertGolden(t, "status_unknown", rep)
	})
}

func TestStatusRedacted(t *testing.T) {
	c, i, _, _, u, disk := statusFacts("primary")
	d := facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{{Datname: "secret"}}}
	n := facts.InstDownstreams{Status: facts.StatusOK, Rows: []facts.Downstream{{ApplicationName: str("node2")}}}
	rep := statusReport(c, i, d, n, u, disk)
	var fields []string
	for _, x := range rep.Redacted {
		fields = append(fields, x.ProbeID+"."+x.Field)
	}
	want := []string{"inst.databases.size_bytes", "inst.downstreams.state", "inst.downstreams.sync_state", "repl.downstreams.sync_state"}
	if rep.Verdict != rule.VerdictUNKNOWN || !reflect.DeepEqual(fields, want) {
		t.Errorf("verdict=%s redacted=%v, want UNKNOWN %v", rep.Verdict, fields, want)
	}
	c.Role = "standby"
	rep = statusReport(c, i, facts.InstDatabases{Status: facts.StatusOK}, facts.InstDownstreams{Status: facts.StatusOK},
		facts.InstUpstream{Status: facts.StatusOK, Rows: []facts.Upstream{{}}}, disk)
	if rep.Verdict != rule.VerdictUNKNOWN || len(rep.Redacted) != 1 || rep.Redacted[0].ProbeID+"."+rep.Redacted[0].Field != "inst.upstream.status" {
		t.Errorf("standby: verdict=%s redacted=%+v", rep.Verdict, rep.Redacted)
	}
}

// Missing disk collection is UNKNOWN; remote disk is explicitly not applicable.
func TestStatusDiskCoverage(t *testing.T) {
	c, i, d, n, u, _ := statusFacts("primary")
	for _, st := range []facts.Status{facts.StatusError, facts.StatusSkipped, facts.StatusNotApplicable} {
		want := rule.VerdictUNKNOWN
		if st == facts.StatusNotApplicable {
			want = rule.VerdictOK
		}
		if rep := statusReport(c, i, d, n, u, facts.InstDisk{Status: st, Reason: "x"}); rep.Verdict != want {
			t.Errorf("disk %s: verdict = %s", st, rep.Verdict)
		}
	}
}

func TestSlotsMatchesPRD(t *testing.T) {
	l := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{
		Name: "repmgr_slot_2", Type: "physical", Xmin: xid(5859), XminAge: i64(14),
		RestartLSN: str("0/A4013160"), RetainedWALBytes: i64(50331648),
	}}}
	assertPRD(t, "slots", Slots(prdContext("primary", "system", "local", 21, 52, 40), l))
}

func locksCapture(t *testing.T, name string) (facts.Context, facts.LockList) {
	t.Helper()
	c := loadCapture(t, name)
	return c.context(t), c.lockList(t)
}

// The first five goldens were drawn by hand from the stage-0 captures
// before the code existed. The captures hold lock.list as shown, not every
// sys_locks row, so they lack the 2PC's own lock (pid NULL); the VM run of
// 2026-09-26 showed it holds RowExclusiveLock on the table, added back here.
func TestLocksText(t *testing.T) {
	lowthr := LocksOptions{Limit: 50, Thresholds: rule.Thresholds{LockWaitWarnS: 1}}
	for _, x := range []struct{ golden, capture string }{
		{"locks_primary", "locks_node1_lock_lowthr"},
		{"locks_primary_clean", "locks_node1_clean"},
		{"locks_standby", "locks_node2_lock_lowthr"},
		{"locks_ro", "locks_node1_lock_ro"},
		{"locks_prepared", "locks_node1_prepared_waiter"},
	} {
		t.Run(x.golden, func(t *testing.T) {
			c, l := locksCapture(t, x.capture)
			// The seven captured columns omit activity visibility. Simulate a masked holder too.
			if x.golden == "locks_ro" {
				for i := range l.Rows {
					l.Rows[i].Masked = true
				}
			}
			if x.golden == "locks_prepared" {
				l.Rows = append(l.Rows, facts.Lock{Locktype: "relation", Relation: str("public.kbdiag_inj_2pc"), Mode: "RowExclusiveLock", Granted: true})
			}
			assertGolden(t, x.golden, Locks(c, l, lowthr))
		})
	}
	// JSON keeps the blocker's contested lock for a 2PC too, not only for a session.
	t.Run("prepared blocker's lock in JSON", func(t *testing.T) {
		c, l := locksCapture(t, "locks_node1_prepared_waiter")
		l.Rows = append(l.Rows,
			facts.Lock{Locktype: "relation", Relation: str("public.kbdiag_inj_2pc"), Mode: "RowExclusiveLock", Granted: true},
			facts.Lock{Locktype: "relation", Relation: str("public.uncontested"), Mode: "RowExclusiveLock", Granted: true})
		got, _ := json.Marshal(Locks(c, l, lowthr).Data[facts.LockListID].Rows)
		want := `[[807225,"relation","public.kbdiag_inj_2pc","AccessExclusiveLock",false,4,[0]],[null,"relation","public.kbdiag_inj_2pc","RowExclusiveLock",true,null,[]]]`
		if string(got) != want {
			t.Errorf("lock.list rows = %s\nwant the waiter and the 2PC's lock on its table: %s", got, want)
		}
	})
	t.Run("default threshold", func(t *testing.T) {
		c, l := locksCapture(t, "locks_node1_lock")
		rep := Locks(c, l, LocksOptions{Limit: 50, Thresholds: rule.Defaults})
		if rep.Verdict != rule.VerdictOK || len(rep.Findings) != 0 {
			t.Errorf("a 3.5s wait at the 10s default: verdict=%s findings=%d", rep.Verdict, len(rep.Findings))
		}
		assertGolden(t, "locks_below_threshold", rep)
	})
	t.Run("probe error", func(t *testing.T) {
		c, _ := locksCapture(t, "locks_node1_clean")
		assertGolden(t, "locks_skipped", Locks(c, facts.LockList{Status: facts.StatusError, Reason: "57014: canceling statement due to statement timeout"}, lowthr))
	})
}

// A pile-up: one blocker, a waiter queued behind it that also blocks, a
// prepared transaction, a masked waiter, and --limit trimming the list.
func TestLocksPileUp(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	rel, other := str("public.orders"), str("public.长表名")
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(100), Locktype: "relation", Relation: rel, Mode: "AccessExclusiveLock", Granted: true, State: str("idle in transaction"), XactAgeS: f64(183), User: str("alice"), ClientAddr: str("10.0.0.8"), App: str("订单服务"), Query: str("LOCK TABLE public.orders IN ACCESS EXCLUSIVE MODE")},
		{PID: i32(100), Locktype: "virtualxid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(101), Locktype: "relation", Relation: rel, Mode: "AccessExclusiveLock", WaitExact: true, WaitS: f64(120.4), BlockedBy: []int32{100}},
		{PID: i32(102), Locktype: "relation", Relation: rel, Mode: "AccessShareLock", WaitS: f64(30), BlockedBy: []int32{100, 101, 100}}, // parallel worker
		{PID: i32(103), Locktype: "relation", Relation: rel, Mode: "AccessShareLock", Masked: true, BlockedBy: []int32{100, 101}},
		{Locktype: "relation", Relation: other, Mode: "ShareLock", Granted: true},
		{PID: i32(104), Locktype: "relation", Relation: other, Mode: "ExclusiveLock", WaitS: f64(-1), BlockedBy: []int32{0, 0}}, // two 2PCs
		{PID: i32(105), Locktype: "transactionid", Mode: "ShareLock", WaitS: f64(5), BlockedBy: nil},
	}}
	rep := Locks(c, l, LocksOptions{Limit: 3, Thresholds: rule.Defaults})
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 2 {
		t.Errorf("verdict=%s findings=%d, want WARN with 101 and 102", rep.Verdict, len(rep.Findings))
	}
	assertGolden(t, "locks_pileup", rep)
	assertGolden(t, "locks_pileup_all", Locks(c, l, LocksOptions{Limit: 0, Thresholds: rule.Defaults}))
}

// The first seven goldens were drawn by hand from the stage-0 captures
// before the code existed.
func TestSessionText(t *testing.T) {
	low := rule.Thresholds{LockWaitWarnS: 1, IdleInTxnWarnS: 1}
	for _, x := range []struct {
		golden, capture string
		pid             int32
		th              rule.Thresholds
	}{
		{"session_waiter", "session_node1_lock_waiter_lowthr", 803890, low},
		{"session_holder", "session_node1_lock_holder", 803881, rule.Defaults},
		{"session_idletxn", "session_node1_idletxn_lowthr", 801150, low},
		{"session_ro", "session_node1_lock_waiter_ro", 803890, rule.Defaults},
		{"session_standby", "session_node2_lock_waiter", 422855, rule.Defaults},
		{"session_notfound", "session_node1_nosuchpid", 999999, rule.Defaults},
		{"session_prepared_waiter", "session_node1_prepared_waiter", 807225, rule.Defaults},
		{"session_untracked", "session_node1_untracked", 809073, rule.Defaults},
	} {
		t.Run(x.golden, func(t *testing.T) {
			c := loadCapture(t, x.capture)
			// Rejoin the matching peer capture since the seven public lock columns omit activity.
			locks := c.lockList(t)
			activity := c.sessionActivity(t)
			if x.golden == "session_holder" || x.golden == "session_waiter" {
				peer := "session_node1_lock_waiter_lowthr"
				if x.golden == "session_waiter" {
					peer = "session_node1_lock_holder"
				}
				activity.Rows = append(activity.Rows, loadCapture(t, peer).sessionActivity(t).Rows...)
			}
			rep, _ := Session(c.context(t), activity, locks, SessionOptions{PID: x.pid, Thresholds: x.th})
			assertGolden(t, x.golden, rep)
		})
	}
}

// A finding about this very session must not send the reader to
// "kbdiag session <this pid>": they are already looking at it.
func TestSessionNextIsNotItself(t *testing.T) {
	for _, x := range []struct {
		capture string
		pid     int32
	}{{"session_node1_lock_holder", 803881}, {"session_node1_idletxn_lowthr", 801150}} {
		c := loadCapture(t, x.capture)
		rep, _ := Session(c.context(t), c.sessionActivity(t), c.lockList(t),
			SessionOptions{PID: x.pid, Thresholds: rule.Thresholds{LockWaitWarnS: 1, IdleInTxnWarnS: 1}})
		if len(rep.Findings) == 0 {
			t.Fatalf("%s: no findings", x.capture)
		}
		for _, f := range rep.Findings {
			for _, n := range f.Next {
				if n.Command == fmt.Sprintf("kbdiag session %d", x.pid) {
					t.Errorf("%s: finding %s points at itself", x.capture, f.ID)
				}
			}
		}
	}
}

// Edge cases: multi-line SQL with tabs and control characters, a long wide
// application name, NULL everything, a skipped activity probe.
func TestSessionTextEdges(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	s := facts.Session{PID: 7, Usename: str("用户"), ApplicationName: str(strings.Repeat("报表", 30)), BackendType: str("client backend"),
		State: str("active"), XactAgeS: f64(90061), QueryAgeS: f64(0), StateAgeS: f64(0), WaitEventType: str("IO"), WaitEvent: str("DataFileRead"),
		Query: str("select *\r\n\tfrom t\n where x = '\x1b[2J'\n")}
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{s}}
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(7), Locktype: "relation", Relation: str("public.t"), Mode: "AccessShareLock", Granted: true},
		{PID: i32(7), Locktype: "transactionid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(8), Locktype: "transactionid", Mode: "ShareLock", WaitS: f64(3), BlockedBy: []int32{7}},
		{PID: i32(9), Locktype: "relation", Relation: str("public.t"), Mode: "AccessExclusiveLock", Masked: true, BlockedBy: []int32{7}},
	}}
	rep, _ := Session(c, a, l, SessionOptions{PID: 7, Thresholds: rule.Defaults})
	assertGolden(t, "session_edges", rep)

	rep, found := Session(c, facts.SessionActivity{Status: facts.StatusSkipped, Reason: "track_activities=off"}, l, SessionOptions{PID: 7, Thresholds: rule.Defaults})
	if !found {
		t.Error("a skipped probe must not report the pid as missing")
	}
	assertGolden(t, "session_skipped", rep)

	// Row locks, subtransactions, a waiter repeated by parallel workers, and a
	// contested virtualxid (CREATE INDEX CONCURRENTLY waits on those).
	rows := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(7), Locktype: "tuple", Relation: str("public.t"), Mode: "ExclusiveLock", Granted: true},
		{PID: i32(7), Locktype: "tuple", Relation: str("public.t"), Mode: "ExclusiveLock", Granted: true},
		{PID: i32(7), Locktype: "transactionid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(7), Locktype: "transactionid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(7), Locktype: "virtualxid", Mode: "ExclusiveLock", Granted: true},
		{PID: i32(8), Locktype: "tuple", Relation: str("public.t"), Mode: "ExclusiveLock", WaitS: f64(4), BlockedBy: []int32{7, 7}},
		{PID: i32(10), Locktype: "transactionid", Mode: "ShareLock", WaitS: f64(2), BlockedBy: []int32{7}},
		{PID: i32(11), Locktype: "virtualxid", Mode: "ShareLock", WaitS: f64(1), BlockedBy: []int32{7}},
	}}
	rep, _ = Session(c, a, rows, SessionOptions{PID: 7, Thresholds: rule.Defaults})
	assertGolden(t, "session_rowlocks", rep)

	bare := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 7}}}
	rep, _ = Session(c, bare, facts.LockList{Status: facts.StatusOK}, SessionOptions{PID: 7, Thresholds: rule.Defaults})
	assertGolden(t, "session_bare", rep)
}

// The first six goldens were drawn by hand from the stage-0 captures before
// the code existed.
func TestTxnText(t *testing.T) {
	low := TxnOptions{Limit: 50, Thresholds: rule.Thresholds{XactWarnS: 1, PreparedWarnS: 1}}
	def := TxnOptions{Limit: 50, Thresholds: rule.Defaults}
	for _, x := range []struct {
		golden, capture string
		o               TxnOptions
	}{
		{"txn_primary", "txn_node1_idletxn_longq_lowthr", low},
		{"txn_primary_clean", "txn_node1_clean", def},
		{"txn_prepared", "txn_node1_prepared_lowthr", low},
		{"txn_standby", "txn_node2_idletxn_longq", def},
		{"txn_ro", "txn_node1_idletxn_longq_ro", def},
		{"txn_prepared_waiter", "txn_node1_prepared_waiter", def},
		{"txn_untracked", "txn_node1_untracked", def},
		{"txn_trackoff", "txn_node1_trackoff", def},
	} {
		t.Run(x.golden, func(t *testing.T) {
			c := loadCapture(t, x.capture)
			assertGolden(t, x.golden, Txn(c.context(t), c.sessionActivity(t), c.txnPrepared(t), x.o))
		})
	}
}

// Edge cases: xid wraparound in "oldest xid", background processes holding
// an xmin, masked rows without xid/xmin, --limit, long values.
func TestTxnTextEdges(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	busy := func(pid int32, xact float64, x, xmin *uint64) facts.Session {
		return facts.Session{PID: pid, Usename: str("app"), Datname: str("库"), ApplicationName: str(strings.Repeat("报表", 20)),
			BackendType: str("client backend"), State: str("active"), BackendXID: x, BackendXmin: xmin,
			XactAgeS: f64(xact), QueryAgeS: f64(xact), StateAgeS: f64(xact), Query: str("update t set x = x + 1")}
	}
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		busy(1, 7200, xid(4294967290), nil), // before the wraparound: the oldest
		busy(2, 3600, xid(5), xid(4294967290)),
		busy(3, 60, nil, xid(10)),
		{PID: 4, BackendType: str("autovacuum worker"), BackendXmin: xid(4294967295)},
		{PID: 5, Usename: str("other"), Query: str("<insufficient privilege>")},
		{PID: 6, Usename: str("app"), BackendType: str("client backend"), State: str("idle")},
	}}
	p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: "g'\x1b1", Owner: "app", Database: "test", PreparedAt: c.CollectedAt.Add(-time.Hour), AgeS: 3600, Transaction: 4294967291},
	}}
	assertGolden(t, "txn_edges", Txn(c, a, p, TxnOptions{Limit: 2, Thresholds: rule.Defaults}))
	assertGolden(t, "txn_edges_all", Txn(c, a, p, TxnOptions{Limit: 0, Thresholds: rule.Defaults}))
}

// The first five goldens were drawn by hand from the stage-0 captures
// before the code existed.
func TestWaitsText(t *testing.T) {
	for _, x := range []struct{ golden, capture string }{
		{"waits_primary", "waits_node1_lock"},
		{"waits_primary_clean", "waits_node1_clean"},
		{"waits_standby", "waits_node2_lock"},
		{"waits_ro", "waits_node1_lock_ro"},
		{"waits_idletxn_longq", "waits_node1_idletxn_longq"},
		{"waits_untracked", "waits_node1_untracked"},
		{"waits_trackoff", "waits_node1_trackoff"},
	} {
		t.Run(x.golden, func(t *testing.T) {
			c := loadCapture(t, x.capture)
			assertGolden(t, x.golden, Waits(c.context(t), c.waitSummary(t)))
		})
	}
}

// Stage 9 (node1): the ksh writer (3279, a background process) was caught
// running its metric query with no wait event and was listed as a busy
// client. The JSON of that run was taken a second later, when 3279 was back
// in Activity:KshMain, so the text run's state is rebuilt here. The probe
// now names background pids; the golden is drawn by hand.
func TestWaitsKshRunning(t *testing.T) {
	c := loadCapture(t, "stage9/waits_node1_lock")
	w := c.waitSummary(t)
	moved := false
	for i, g := range w.Rows {
		if g.WaitEvent != nil && *g.WaitEvent == "KshMain" && slices.Contains(g.PIDs, 3279) {
			w.Rows[i].PIDs = slices.DeleteFunc(slices.Clone(g.PIDs), func(p int32) bool { return p == 3279 })
			w.Rows[i].Sessions--
			moved = true
		}
	}
	if !moved {
		t.Fatal("capture has no ksh writer 3279 under Activity:KshMain")
	}
	w.Rows = append(w.Rows, facts.Wait{State: str("active"), Sessions: 1, PIDs: []int32{3279}, Background: []int32{3279}})
	assertGolden(t, "waits_ksh_running", Waits(c.context(t), w))
}

// A pile-up on one event, sessions running on CPU, many pids, a masked
// group mixed with visible background rows, and odd states.
func TestWaitsTextEdges(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	pids := make([]int32, 40)
	for i := range pids {
		pids[i] = int32(1000 + i)
	}
	w := facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{WaitEventType: str("Lock"), WaitEvent: str("transactionid"), State: str("active"), Sessions: 40, PIDs: pids},
		{State: str("active"), Sessions: 3, PIDs: []int32{7, 8, 9}}, // running, no wait event
		// a background process running with no wait event is not busy; one
		// on a real wait still is
		{State: str("active"), Sessions: 2, PIDs: []int32{10, 11}, Background: []int32{11}},
		{WaitEventType: str("IO"), WaitEvent: str("DataFileRead"), State: str("active"), Sessions: 1, PIDs: []int32{12}, Background: []int32{12}},
		{WaitEventType: str("LWLock"), WaitEvent: str("buffer_content"), State: str("active"), Sessions: 3, PIDs: []int32{4, 5, 6}},
		{WaitEventType: str("Client"), WaitEvent: str("ClientRead"), State: str("idle in transaction (aborted)"), Sessions: 1, PIDs: []int32{3}},
		{State: str("fastpath function call"), Sessions: 1, PIDs: []int32{2}},
		{Sessions: 5, PIDs: []int32{20, 21, 22, 23, 24}, Masked: 3}, // 3 masked, 2 background without an event
		// background processes (no state) stuck on a real wait are shown
		{WaitEventType: str("IO"), WaitEvent: str("DataFileSync"), Sessions: 1, PIDs: []int32{40}},
		{WaitEventType: str("BufferPin"), WaitEvent: str("BufferPin"), Sessions: 1, PIDs: []int32{41}},
		// Activity is background whatever the state: KSH workers say idle,
		// a walsender with nothing to send says active
		{WaitEventType: str("Activity"), WaitEvent: str("KshMain"), State: str("idle"), Sessions: 2, PIDs: []int32{50, 51}},
		{WaitEventType: str("Activity"), WaitEvent: str("WalSenderMain"), State: str("active"), Sessions: 1, PIDs: []int32{52}},
		{State: str("disabled"), Sessions: 2, PIDs: []int32{60, 61}},
		{WaitEventType: str("Client"), WaitEvent: str("ClientRead"), State: str("idle"), Sessions: 9, PIDs: []int32{30}},
	}}
	rep := Waits(c, w)
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict = %s", rep.Verdict)
	}
	assertGolden(t, "waits_edges", rep)
	assertGolden(t, "waits_empty", Waits(c, facts.WaitSummary{Status: facts.StatusOK}))
}

// Stage 4 review: the oldest xid is not claimed on partial data, and an
// untracked row with an xid is listed with its xact age unknown.
func TestTxnPartial(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: "g", Owner: "app", Database: "test", PreparedAt: c.CollectedAt, AgeS: 5, Transaction: 100},
	}}
	skipped := facts.SessionActivity{Status: facts.StatusSkipped, Reason: "track_activities=off"}
	assertGolden(t, "txn_partial_sessions", Txn(c, skipped, p, TxnOptions{Limit: 50, Thresholds: rule.Defaults}))
	assertGolden(t, "txn_partial_nothing", Txn(c, skipped, facts.TxnPrepared{Status: facts.StatusError, Reason: "XX000: boom"}, TxnOptions{Limit: 50, Thresholds: rule.Defaults}))
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 3, Usename: str("app"), BackendType: str("client backend"), State: str("disabled"), BackendXID: xid(99), XactAgeS: f64(9), Query: str("")},
		{PID: 4, Usename: str("app"), BackendType: str("client backend"), State: str("active"), BackendXmin: xid(100), XactAgeS: f64(1), Query: str("select 1")},
	}}
	assertGolden(t, "txn_partial_prepared", Txn(c, a, facts.TxnPrepared{Status: facts.StatusSkipped, Reason: "timeout 57014"}, TxnOptions{Limit: 50, Thresholds: rule.Defaults}))
	// a tie between a 2PC's xid and a session's xmin lists both
	assertGolden(t, "txn_tie", Txn(c, facts.SessionActivity{Status: facts.StatusOK, Rows: a.Rows[1:]}, p, TxnOptions{Limit: 50, Thresholds: rule.Defaults}))
}

// The first five goldens were drawn by hand from the stage-0 captures
// before the code existed.
func TestSlotsText(t *testing.T) {
	for _, x := range []struct{ golden, capture string }{
		{"slots_primary", "slots_node1_slot"},
		{"slots_primary_clean", "slots_node1_clean"},
		{"slots_standby", "slots_node2_standby_slot"},
		{"slots_standby_clean", "slots_node2_clean"},
		{"slots_ro", "slots_node1_slot_ro"},
	} {
		t.Run(x.golden, func(t *testing.T) {
			c := loadCapture(t, x.capture)
			assertGolden(t, x.golden, Slots(c.context(t), c.slotList(t)))
		})
	}
}

// Logical slots with a catalog_xmin, several slots (inactive and largest
// first), a slot never used, a long wide name, a probe error.
func TestSlotsTextEdges(t *testing.T) {
	c, _ := locksCapture(t, "locks_node1_clean")
	l := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{
		{Name: "a_active", Type: "physical", Active: true, ActivePID: i32(10), Xmin: xid(100), XminAge: i64(5), RestartLSN: str("0/10"), RetainedWALBytes: i64(1 << 20)},
		{Name: "b_logical", Type: "logical", CatalogXmin: xid(90), RestartLSN: str("0/9"), RetainedWALBytes: i64(3 << 30)},
		// a standby's replay can pass a slot's restart_lsn for a moment
		{Name: "d_ahead", Type: "physical", RestartLSN: str("0/7"), RetainedWALBytes: i64(-5)},
		// active without a pid, and a tie on retained WAL broken by name
		{Name: "f_tie", Type: "physical", Active: true, RetainedWALBytes: i64(1 << 20)},
		{Name: "c_never_used", Type: "physical"},
		{Name: strings.Repeat("备库槽", 15), Type: "physical", RestartLSN: str("0/8"), RetainedWALBytes: i64(20 << 20)},
	}}
	assertGolden(t, "slots_edges", Slots(c, l))
	assertGolden(t, "slots_error", Slots(c, facts.SlotList{Status: facts.StatusError, Reason: "42P01: relation does not exist"}))
}

func TestSlotsNarrow80ColsHorizonSortAndCompactCards(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	c := v02Context("primary", "system", "local")
	l := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{
		{Name: "wal_only", Type: "physical", RetainedWALBytes: i64(50 << 20), RestartLSN: str("0/20")},
		{Name: "horizon_zero_wal", Type: "logical", CatalogXmin: xid(90), RetainedWALBytes: i64(0), RestartLSN: str("0/30")},
		{Name: "active_long_slot", Type: "physical", Active: true, ActivePID: i32(12345), Xmin: xid(500), XminAge: i64(10), RetainedWALBytes: i64(1024), RestartLSN: str("0/40")},
	}}
	rep := Slots(c, l)
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"name         : horizon_zero_wal", "catalog xmin : 90", "active       : yes (pid 12345)", "subscriber/consumer"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in narrow slots output:\n%s", want, out)
		}
	}
	slotSec := out[strings.Index(out, "SLOTS\n-----"):]
	if strings.Index(slotSec, "horizon_zero_wal") > strings.Index(slotSec, "wal_only") {
		t.Fatalf("expected inactive horizon blocker before wal_only in SLOTS:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Fatalf("line exceeds 80 columns (%d): %q", len(line), line)
		}
	}
}
