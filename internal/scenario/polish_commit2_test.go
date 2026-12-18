package scenario

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestPolishFreezeMXIDUrgencyAndTableAge(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Database = "test"
	limits := facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{
		FreezeMaxAge:      200_000_000,
		MultiFreezeMaxAge: 400_000_000,
		FreezeTableAge:    150_000_000,
	}}}
	dbs := facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{
		// Low XID age (0%) but MXID age past multixact freeze max age (112.5% -> 112%).
		{Datname: "mx_hot", XIDAge: 10, MXIDAge: 450_000_000},
		// Exact 29% boundary where float64(58000000)/float64(200000000)*100 suffers precision loss to 28.999999999999996.
		{Datname: "exact_29", XIDAge: 58_000_000, MXIDAge: 0},
	}}
	tables := facts.FreezeTables{Status: facts.StatusOK}
	rep := Freeze(c, dbs, tables, limits, FreezeOptions{Limit: 10})
	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"vacuum_freeze_table_age : 150000000",
		"112%",
		"1697483547", // MXIDStopAge (2147483547) - 450000000
		"29%",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in freeze output:\n%s", want, out)
		}
	}
	if strings.Contains(out, " 28% ") {
		t.Fatalf("58000000/200000000 must render exact 29%%, not 28%%:\n%s", out)
	}
	if strings.Contains(out, " 0% ") {
		t.Fatalf("MXID-hot database must not show 0%% MAX%%:\n%s", out)
	}
}

func TestPolishVacuumAutoDistinctionAndCounts(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Database = "test"
	tb := facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
		{Schemaname: "public", Relname: "t_global", NLiveTup: 100, NDeadTup: 80, VacuumCount: 3, AutovacuumCount: 19},
		{Schemaname: "public", Relname: "t_table", NLiveTup: 100, NDeadTup: 80, Reloptions: []string{"autovacuum_enabled=false"}, VacuumCount: 1, AutovacuumCount: 0},
	}}
	p := facts.VacuumProgress{Status: facts.StatusOK}

	// Global autovacuum=off distinguishes global-off vs table-off.
	sGlobalOff := facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "off", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2, NaptimeS: 60, MaxWorkers: 3}}}
	var b bytes.Buffer
	if err := Vacuum(c, tb, p, sGlobalOff, VacuumOptions{Limit: 10}).WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"global-off", "table-off", "vacuum_count=3  autovacuum_count=19", "vacuum_count=1  autovacuum_count=0"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in vacuum global-off output:\n%s", want, b.String())
		}
	}

	// track_counts=off distinguishes no-counts and hides counts as ?.
	sNoCounts := facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "on", TrackCounts: "off", Threshold: 50, ScaleFactor: 0.2, NaptimeS: 60, MaxWorkers: 3}}}
	b.Reset()
	if err := Vacuum(c, tb, p, sNoCounts, VacuumOptions{Limit: 10}).WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"no-counts", "table-off", "vacuum_count=?  autovacuum_count=?"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in vacuum no-counts output:\n%s", want, b.String())
		}
	}
}

func TestPolishLocksHeaderWarnsAndTreeWaiterState(t *testing.T) {
	t.Setenv("COLUMNS", "")
	// Two distinct root blockers (PID 10 and PID 20) + one cyclic pair (30 <-> 31), all warned.
	h1 := batch2Lock(10, "public.a", "ExclusiveLock")
	h1.Granted, h1.State, h1.XactAgeS = true, str("idle in transaction"), f64(120)
	h2 := batch2Lock(20, "public.b", "ExclusiveLock")
	h2.Granted, h2.State, h2.XactAgeS = true, str("active"), f64(90)
	r1 := batch2Lock(101, "public.a", "ExclusiveLock", 10)
	r1.WaitS, r1.State, r1.XactAgeS, r1.User = f64(25), str("active"), f64(45), str("app")
	r2 := batch2Lock(201, "public.b", "ExclusiveLock", 20)
	r2.WaitS = f64(20)
	c1 := batch2Lock(30, "public.c", "ExclusiveLock", 31)
	c1.WaitS, c1.State, c1.XactAgeS = f64(18), str("active"), f64(18)
	c2 := batch2Lock(31, "public.c", "ExclusiveLock", 30)
	c2.WaitS, c2.State, c2.XactAgeS = f64(17), str("active"), f64(17)
	rep := Locks(facts.Context{Role: "primary", User: "system", Location: "local"},
		facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{h1, h2, r1, r2, c1, c2}},
		LocksOptions{Tree: true, Thresholds: rule.Defaults})
	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"WARN  PID 10",
		"WARN  PID 20",
		"WARN  PID 30",
		"WARN  PID 31",
		"(blocking cycle)",
		"state=active  xact=45s",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in lock output:\n%s", want, out)
		}
	}

	// Incomplete blocking chain (30 -> 31 where 31 is waiting with unprobed BlockedBy == nil)
	// and diamond DAG (40 -> {30, 31} -> 32 where 32 is unprobed) must NOT be mislabeled as a cycle.
	incChild := batch2Lock(30, "public.c", "ExclusiveLock", 31)
	incChild.WaitS = f64(25)
	incParent := batch2Lock(31, "public.c", "ExclusiveLock")
	incParent.BlockedBy = nil
	incParent.WaitS = f64(30)
	diamondTop := batch2Lock(40, "public.d", "ExclusiveLock", 30, 31)
	diamondTop.WaitS = f64(22)
	repInc := Locks(facts.Context{Role: "primary", User: "system", Location: "local"},
		facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{incChild, incParent, diamondTop}},
		LocksOptions{Thresholds: rule.Defaults})
	b.Reset()
	if err := repInc.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	incOut := b.String()
	if strings.Contains(incOut, "blocking cycle") {
		t.Fatalf("incomplete chain/DAG must not be labeled blocking cycle:\n%s", incOut)
	}
	for _, want := range []string{"(incomplete blocking chain)", "(blocker unprobed)"} {
		if !strings.Contains(incOut, want) {
			t.Fatalf("missing %q in incomplete chain output:\n%s", want, incOut)
		}
	}
}

func TestPolishTxnTargetDetailsSpacePreservationAndNext(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c := v02Context("primary", "system", "local")
	xid := uint64(555)
	gid := "tx  two  spaces"
	act := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{
			PID: 101, Usename: str("app"), Datname: str("shop"), State: str("idle in transaction"),
			XactAgeS: f64(40), BackendXID: &xid, BackendXmin: &xid,
			Query: str("SELECT 'keep  two  spaces'"),
		},
	}}
	prep := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{
		{GID: gid, Owner: "app", Database: "shop", AgeS: 300, Transaction: xid},
	}}
	locks := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(202), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", Granted: false, WaitS: f64(15), WaitExact: true, BlockedBy: []int32{101}},
		{PID: i32(203), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", Granted: false, WaitS: f64(20), WaitExact: false, BlockedBy: []int32{101}},
		{PID: i32(204), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", Granted: false, WaitS: nil, Masked: true, BlockedBy: []int32{101}},
		{PID: i32(205), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", Granted: false, WaitS: f64(-5), WaitExact: true, BlockedBy: []int32{101}},
	}}
	slots := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{
		{Name: "standby_slot", Active: false, Xmin: &xid},
	}}
	rep := TxnTarget(c, TxnTargetOptions{Kind: "xid", XID: xid, Slots: &slots, Thresholds: rule.Defaults}, act, prep, locks)
	// Verify JSON keeps the exact 7-column lock.list contract.
	var jb bytes.Buffer
	if err := rep.WriteJSON(&jb); err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Data map[string]struct {
			Columns []string `json:"columns"`
		} `json:"data"`
	}
	if err := json.Unmarshal(jb.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if gotCols := strings.Join(parsed.Data[facts.LockListID].Columns, ","); gotCols != "pid,locktype,relation,mode,granted,wait_s,blocked_by" {
		t.Fatalf("lock.list JSON columns drifted: %s", gotCols)
	}

	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	targetSec, rest, hasPrep := strings.Cut(out, "\nPREPARED (")
	if !hasPrep {
		t.Fatalf("missing PREPARED section:\n%s", out)
	}
	prepSec, _, _ := strings.Cut(rest, "\nLOCKS (")
	if !strings.Contains(targetSec, gid) {
		t.Fatalf("TARGET section did not preserve consecutive spaces in GID:\n%s", targetSec)
	}
	if !strings.Contains(prepSec, gid) {
		t.Fatalf("PREPARED section did not preserve consecutive spaces in GID:\n%s", prepSec)
	}
	for _, want := range []string{
		"prepared_database=shop",
		"prepared_age=5m 0s",
		"owner_pids=101",
		"blocking_pids=202, 203, 204, 205",
		"SESSIONS (1)",
		"SELECT 'keep  two  spaces'",
		"PREPARED (1)",
		"LOCKS (4)",
		"waited=15s",
		"waited=<=20s (est.)",
		"waited=? (masked)",
		"waited=clock skew",
		"blocked_by=101",
		"kbdiag lock 101 --tree",
		"kbdiag ha slots 'standby_slot'",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in txn target output:\n%s", want, out)
		}
	}
	for _, ln := range strings.Split(out, "\n") {
		if textWidth(ln) > 60 {
			t.Fatalf("txn target line exceeds 60 cols (%d): %q", textWidth(ln), ln)
		}
	}
	if strings.Contains(out, "[101]") || strings.Contains(out, "[202") {
		t.Fatalf("raw Go slice formatting must not appear:\n%s", out)
	}

	// Probe-level WaitEstimated=true must mark even WaitExact=true rows as estimated.
	estLocks := facts.LockList{Status: facts.StatusOK, WaitEstimated: true, Rows: []facts.Lock{
		{PID: i32(202), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", Granted: false, WaitS: f64(15), WaitExact: true, BlockedBy: []int32{101}},
	}}
	estRep := TxnTarget(c, TxnTargetOptions{Kind: "xid", XID: xid, Slots: &slots, Thresholds: rule.Defaults}, act, prep, estLocks)
	b.Reset()
	if err := estRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "waited=<=15s (est.)") {
		t.Fatalf("WaitEstimated=true must format wait as estimated:\n%s", b.String())
	}
}

func TestPolishHASummaryLagAndArchiveQueueOnFailure(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	rep := HASummary(c, HASummaryData{
		Downstreams: facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
			// Cross-standby maxima: node2 has max lag bytes, node3 has max lag time.
			{ApplicationName: str("node2"), State: str("streaming"), SyncState: str("sync"), ReplayLagBytes: i64(1024 << 20), ReplayLagS: f64(2)},
			{ApplicationName: str("node3"), State: str("streaming"), SyncState: str("async"), ReplayLagBytes: i64(4096), ReplayLagS: f64(120)},
		}},
		Sync:    facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("node2"), Commit: "on"}}},
		Slots:   facts.SlotList{Status: facts.StatusOK},
		Archive: facts.ArchiveStatus{Status: facts.StatusError, Reason: "permission denied"},
		Ready:   facts.ArchiveReady{Status: facts.StatusOK, Rows: []facts.ArchiveQueue{{Ready: 7, Done: 12, OldestReadyAgeS: f64(90)}}},
	})
	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"max_replay_lag_bytes=1024 MB",
		"max_replay_lag_time=2m 0s",
		"archive_queue  .ready=7  oldest=1m 30s",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in ha summary output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "max_replay_lag=1024 MB (2m 0s)") {
		t.Fatalf("cross-standby bytes and time maxima must not be combined into one value:\n%s", out)
	}
}

func TestPolishHAReplDetailsNarrowAndWide(t *testing.T) {
	c := v02Context("primary", "system", "local")
	ds := facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
		{
			PID: 4242, ApplicationName: str("node2"), ClientAddr: str("10.0.0.2"), State: str("streaming"),
			SyncState: str("sync"), SyncPriority: i32(2), SentLagBytes: i64(0), FlushLagBytes: i64(512), ReplayLagBytes: i64(1024),
			WriteLagS: f64(0.5), FlushLagS: f64(1.2), ReplayLagS: f64(2.0), ReplyAgeS: f64(1),
		},
	}}
	rep := Repl(c, ds,
		facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("node2"), Commit: "on"}}},
		facts.InstUpstream{Status: facts.StatusNotApplicable},
		facts.ReplReplay{Status: facts.StatusNotApplicable})
	for _, cols := range []string{"120", "60"} {
		t.Run("cols_"+cols, func(t *testing.T) {
			t.Setenv("COLUMNS", cols)
			var b bytes.Buffer
			if err := rep.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			out := b.String()
			for _, want := range []string{"pid=4242", "sync_priority=2", "write_lag=1s", "flush_lag=1s"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q at %s cols:\n%s", want, cols, out)
				}
			}
		})
	}
}

func TestPolishWALCheckpointAndArchiveGuards(t *testing.T) {
	t.Setenv("COLUMNS", "")
	// Standby checkpoint with requested > timed only (no backend fsync) must NOT emit kbdiag wal.
	cStandby := v02Context("standby", "system", "local")
	now := time.Date(2026, 9, 27, 22, 0, 0, 0, time.UTC)
	cp := Checkpoint(cStandby,
		facts.CheckpointStats{Status: facts.StatusOK, Rows: []facts.BGWriter{{CheckpointsTimed: 1, CheckpointsReq: 50, BuffersBackendFsync: 0}}},
		facts.CheckpointLast{Status: facts.StatusOK, Rows: []facts.LastCheckpoint{{LSN: str("0/500"), RedoLSN: str("0/400"), Time: &now, AgeS: f64(10)}}},
		facts.CheckpointSettings{Status: facts.StatusOK, Rows: []facts.CheckpointSetting{{TimeoutS: 300, MaxWALSizeBytes: 1 << 30, CompletionTarget: 0.9, WarningS: 0, LogCheckpoints: "on"}}},
	)
	var b bytes.Buffer
	if err := cp.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"checkpoint_lsn : 0/500", "checkpoint_warning", "0 (off)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in checkpoint output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "kbdiag wal") {
		t.Fatalf("standby restartpoint count alone must not trigger kbdiag wal NEXT:\n%s", out)
	}

	// WAL uses neutral wal_keep and surfaces .done count.
	cPrim := v02Context("primary", "system", "local")
	walRep := WAL(cPrim,
		facts.WALPosition{Status: facts.StatusOK, Rows: []facts.Position{{LSN: str("0/600")}}},
		facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{Files: 4, Bytes: 64 << 20, WALKeepBytes: i64(32 << 20), WALSegmentBytes: i64(16 << 20)}}},
		facts.SlotList{Status: facts.StatusOK},
		facts.ArchiveReady{Status: facts.StatusOK, Rows: []facts.ArchiveQueue{{Ready: 2, Done: 9, OldestReadyAgeS: f64(-3)}}},
	)
	b.Reset()
	if err := walRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out = b.String()
	for _, want := range []string{"wal_keep", "2 .ready files waiting, 9 .done", "clock skew"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in wal output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "wal_keep_segments") {
		t.Fatalf("wal output must not hardcode wal_keep_segments:\n%s", out)
	}

	// Archive surfaces LastFailedTime and guards negative age as clock skew.
	failAt := time.Date(2026, 9, 27, 21, 55, 0, 0, time.UTC)
	archRep := Archive(cPrim,
		facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{
			Mode: "on", Command: str("cp %p /arch/%f"), TimeoutS: 0,
			ArchivedCount: 1, LastArchivedWAL: str("000000010000000000000001"), LastArchivedAgeS: f64(-5),
			FailedCount: 2, LastFailedWAL: str("000000010000000000000002"), LastFailedTime: &failAt, LastFailedAgeS: f64(-2),
		}}},
		facts.ArchiveReady{Status: facts.StatusOK, Rows: []facts.ArchiveQueue{{Ready: 1, Done: 3, OldestReadyAgeS: f64(-4)}}},
	)
	b.Reset()
	if err := archRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	out = b.String()
	for _, want := range []string{"last reported failure: 2026-09-27T21:55:00Z", "clock skew"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in archive output:\n%s", want, out)
		}
	}
}

func TestPolishTableSeqSpaceProfileWaitsFacts(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	c.Database = "shop"

	// Table: MXIDAge, sys_statio 4 fields, 4 vacuum/analyze counts, non-scientific rows=1000000.
	xidAge, mxidAge := int64(500), int64(77)
	tblRep, _ := Table(c,
		facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{
			OID: 16384, Schemaname: "public", Relname: "orders", Relkind: "r", Relpersistence: "p",
			Reltuples: 1_000_000, Relpages: 5000, XIDAge: &xidAge, MXIDAge: &mxidAge,
		}}},
		facts.TableSizes{Status: facts.StatusOK, Rows: []facts.TableSize{{TotalBytes: 8 << 20, TableBytes: 6 << 20, IndexBytes: 2 << 20}}},
		facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{
			NLiveTup: 1_000_000, VacuumCount: 4, AutovacuumCount: 12, AnalyzeCount: 2, AutoanalyzeN: 8,
			HeapBlksHit: i64(900), HeapBlksRead: i64(100), IdxBlksHit: i64(195), IdxBlksRead: i64(5),
		}}},
		facts.TableIndexes{Status: facts.StatusOK},
		freezeLimitsLab(), vacuumSettingsLab(),
	)
	var b bytes.Buffer
	if err := tblRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"rows=1000000 pages=5000",
		"vacuum=4 auto=12 analyze=2 auto=8",
		"heap hit=900 read=100 (90.0%); index hit=195 read=5 (97.5%)",
		"MXID age=77",
		"autovacuum_multixact_freeze_max_age=400000000",
	} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in table output:\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "1e+06") {
		t.Fatalf("scientific notation must not appear in Estimate:\n%s", b.String())
	}

	// Seq: increment, cache, cycle, and actual schema scope.
	lastVal := int64(50)
	seqRep := Seq(c, facts.SeqList{Status: facts.StatusOK, Rows: []facts.Sequence{{
		Schemaname: "sales", Sequencename: "inv_seq", DataType: "bigint",
		StartValue: 1, MinValue: 1, MaxValue: 1000, IncrementBy: 5, CacheSize: 20, Cycle: true,
		LastValue: &lastVal, Readable: true,
	}}}, SeqOptions{Limit: 10, Schemas: []string{"sales"}})
	b.Reset()
	if err := seqRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(schemas: sales)", "increment=5  cache=20  cycle=true"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in seq output:\n%s", want, b.String())
		}
	}

	// Space: redacted size_bytes renders ? (distinct from non-redacted NULL -).
	spRep := Space(c,
		facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{{Datname: "secret", SizeBytes: nil}}},
		facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{{Name: "ts_hidden", SizeBytes: nil}}},
		facts.SpaceWAL{Status: facts.StatusOK},
		facts.SpaceDisk{Status: facts.StatusOK})
	b.Reset()
	if err := spRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "secret") || !strings.Contains(b.String(), "ts_hidden") || strings.Count(b.String(), " ?\n") < 2 {
		t.Fatalf("expected ? for redacted db/tablespace sizes:\n%s", b.String())
	}

	// Profile: blks/tuples/temp_files/conflicts surfaced with unified units.
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)
	r0 := t0.Add(-time.Hour)
	lsn0, lsn1 := "0/1000", "0/2000"
	profRep := Profile(c, facts.ProfileCapture{
		RequestedDurationS: 10, Completion: "complete",
		Settings:         facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
		PeakBackends:     map[int64]int64{1: 3},
		SamplesRequested: 2, SamplesCompleted: 2,
		Baseline: &facts.ProfileDBSample{TakenAt: t0, WAL: facts.ProfileLSNPoint{Status: facts.StatusOK, LSN: &lsn0}, DBs: []facts.ProfileDBRow{{DatID: 1, Datname: "shop", StatsReset: &r0}}},
		Latest: &facts.ProfileDBSample{TakenAt: t1, WAL: facts.ProfileLSNPoint{Status: facts.StatusOK, LSN: &lsn1}, DBs: []facts.ProfileDBRow{{
			DatID: 1, Datname: "shop", NumBackends: 2, XactCommit: 20, BlksHit: 800, BlksRead: 200,
			TupReturned: 500, TupFetched: 100, TupInserted: 10, TupUpdated: 5, TupDeleted: 2,
			TempFiles: 3, TempBytes: 0, Conflicts: 1, BlkReadTimeMS: 75, StatsReset: &r0,
		}}},
		ActivitySamples: []facts.ProfileActivitySample{{TakenAt: t0, Status: facts.StatusOK}},
	})
	b.Reset()
	if err := profRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"0 bytes",
		"75 ms",
		"blks hit=800 read=200",
		"tup ret=500 fetch=100 ins=10 upd=5 del=2",
		"temp_files=3",
		"conflicts=1",
	} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in profile output:\n%s", want, b.String())
		}
	}

	// Waits: OldestXactS surfaced cleanly.
	waitsRep := Waits(c, facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{WaitEventType: str("Lock"), WaitEvent: str("relation"), State: str("active"), Sessions: 2, PIDs: []int32{11, 12}, OldestXactS: f64(95)},
	}})
	b.Reset()
	if err := waitsRep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"OLDEST_XACT", "1m 35s"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in waits output:\n%s", want, b.String())
		}
	}
}

func TestPolishCommit2FiveWidthsAcrossRenderers(t *testing.T) {
	host63 := strings.Repeat("n", 47) + ".db.example.com" // 63-char hostname
	slot63 := "slot_" + strings.Repeat("r", 58)            // 63-char slot name
	c := v02Context("primary", "system", "local")
	c.Host = host63
	c.Port = 54321
	c.Endpoint = host63 + ":54321"
	c.Database = "shop"

	xid := uint64(888)
	txnRep := TxnTarget(c, TxnTargetOptions{
		Kind:       "xid",
		XID:        xid,
		Slots:      &facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: slot63, Active: false, Xmin: &xid}}},
		Thresholds: rule.Defaults,
	},
		facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 55, Usename: str("app"), Datname: str("shop"), State: str("active"), XactAgeS: f64(12), BackendXID: &xid, Query: str("SELECT 'a  b'")}}},
		facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "tx  two  spaces", Owner: "app", Database: "shop", AgeS: 60, Transaction: xid}}},
		facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{PID: i32(56), Locktype: "relation", Relation: str("public.orders"), Mode: "ShareLock", WaitS: f64(10), WaitExact: false, BlockedBy: []int32{55}}}},
	)
	haRep := HASummary(c, HASummaryData{
		Downstreams: facts.ReplDownstreams{Status: facts.StatusOK, Rows: []facts.Replica{
			{ApplicationName: str("node2"), State: str("streaming"), SyncState: str("sync"), ReplayLagBytes: i64(1024), ReplayLagS: f64(3)},
		}},
		Sync:    facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("node2"), Commit: "on"}}},
		Slots:   facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: slot63, Active: false, RetainedWALBytes: i64(4096)}}},
		Archive: facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "on"}}},
		Ready:   facts.ArchiveReady{Status: facts.StatusOK, Rows: []facts.ArchiveQueue{{Ready: 1, Done: 2}}},
	})

	for _, w := range []int{40, 60, 80, 100, 120} {
		t.Run(fmt.Sprintf("width_%d", w), func(t *testing.T) {
			t.Setenv("COLUMNS", fmt.Sprint(w))
			for _, item := range []struct {
				name       string
				write      func(*bytes.Buffer) error
				mustInNext []string
			}{
				{"txn_target", func(b *bytes.Buffer) error { return txnRep.WriteTextAt(b, c.Endpoint) }, []string{host63, slot63}},
				{"ha_summary", func(b *bytes.Buffer) error { return haRep.WriteTextAt(b, c.Endpoint) }, []string{host63}},
			} {
				var b bytes.Buffer
				if err := item.write(&b); err != nil {
					t.Fatal(err)
				}
				out := b.String()
				bodySec, nextSec, hasNext := strings.Cut(out, "\nNEXT\n")
				if !hasNext {
					t.Fatalf("%s@%d missing NEXT:\n%s", item.name, w, out)
				}
				for _, ln := range strings.Split(bodySec, "\n") {
					if textWidth(ln) > w {
						t.Errorf("%s@%d body line exceeds width (%d > %d): %q", item.name, w, textWidth(ln), w, ln)
					}
				}
				for _, tok := range item.mustInNext {
					if !strings.Contains(nextSec, "'"+tok+"'") {
						t.Errorf("%s@%d truncated token %q in NEXT:\n%s", item.name, w, tok, nextSec)
					}
				}
				for _, ln := range strings.Split(strings.TrimSuffix(nextSec, "\n"), "\n") {
					if !strings.Contains(ln, host63) && !strings.Contains(ln, slot63) && textWidth(ln) > w {
						t.Errorf("%s@%d wrappable NEXT line exceeds width (%d > %d): %q", item.name, w, textWidth(ln), w, ln)
					}
				}
			}
		})
	}
}
