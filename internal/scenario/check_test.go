package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func healthyCheck() CheckData {
	ok, na := facts.StatusOK, facts.StatusNotApplicable
	return CheckData{Indexes: facts.ObjIndexes{Status: ok},
		Info:        facts.InstInfo{Status: ok, Rows: []facts.Info{{Connections: 5, MaxConnections: 100, SuperuserReserved: 3}}},
		License:     facts.LicenseInfo{Status: ok, Rows: []facts.License{{ValidDays: i64(-2)}}},
		Disk:        facts.SpaceDisk{Status: ok, Rows: []facts.Mount{{Kind: "data_directory", Path: "/data", Disk: facts.Disk{AvailBytes: 1 << 30}}, {Kind: "wal", Path: "/wal", Disk: facts.Disk{AvailBytes: 1 << 30}}}},
		WAL:         facts.SpaceWAL{Status: ok, Rows: []facts.WAL{{WALSegmentBytes: i64(16 << 20)}}},
		Downstreams: facts.InstDownstreams{Status: ok},
		Upstream:    facts.InstUpstream{Status: na},
		Sync:        facts.ReplSync{Status: ok, Rows: []facts.SyncSetting{{Commit: "on"}}},
		Replay:      facts.ReplReplay{Status: na},
		Slots:       facts.SlotList{Status: ok},
		Archive:     facts.ArchiveStatus{Status: ok, Rows: []facts.Archiver{{Mode: "off"}}},
		Ready:       facts.ArchiveReady{Status: ok, Rows: []facts.ArchiveQueue{{}}},
		Databases:   facts.FreezeDatabases{Status: ok, Rows: []facts.FrozenDatabase{{Datname: "test", XIDAge: 500, MXIDAge: 100}}},
		Limits:      facts.FreezeLimits{Status: ok, Rows: []facts.FreezeLimit{{FreezeMaxAge: 200000000, MultiFreezeMaxAge: 400000000}}},
		Locks:       facts.LockList{Status: ok},
		Activity:    facts.SessionActivity{Status: ok},
		Prepared:    facts.TxnPrepared{Status: ok},
	}
}

func TestCheckVerdictCoverage(t *testing.T) {
	for _, tt := range []struct {
		name, role string
		change     func(*CheckData)
		want       rule.Verdict
		missing    string
	}{
		{"all healthy", "primary", func(*CheckData) {}, rule.VerdictOK, ""},
		{"connection FAIL with skipped license", "primary", func(d *CheckData) {
			d.Info.Rows[0].Connections = 97
			d.License = facts.LicenseInfo{Status: facts.StatusSkipped}
		}, rule.VerdictFAIL, "license"},
		{"no findings with skipped", "primary", func(d *CheckData) { d.Locks = facts.LockList{Status: facts.StatusSkipped} }, rule.VerdictUNKNOWN, "locks"},
		{"no findings with error", "primary", func(d *CheckData) { d.Ready = facts.ArchiveReady{Status: facts.StatusError} }, rule.VerdictUNKNOWN, "archive"},
		{"no findings with redacted", "primary", func(d *CheckData) {
			d.Activity.Rows = []facts.Session{{PID: 7, Query: str("<insufficient privilege>")}}
		}, rule.VerdictUNKNOWN, "txn"},
		{"remote disk", "primary", func(d *CheckData) {
			d.Disk = facts.SpaceDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}
		}, rule.VerdictUNKNOWN, "disk"},
		{"standby role exclusions", "standby", func(d *CheckData) {
			d.Sync = facts.ReplSync{Status: facts.StatusNotApplicable}
			d.Prepared = facts.TxnPrepared{Status: facts.StatusNotApplicable}
			d.Replay = facts.ReplReplay{Status: facts.StatusOK}
			d.Upstream = facts.InstUpstream{Status: facts.StatusOK, Rows: []facts.Upstream{{Status: str("streaming")}}}
		}, rule.VerdictOK, ""},
		{"WARN with skipped", "primary", func(d *CheckData) { d.License.Rows[0].ValidDays = i64(30); d.Ready.Status = facts.StatusSkipped }, rule.VerdictWARN, "archive"},
		{"expired license", "primary", func(d *CheckData) { d.License.Rows[0].ValidDays = i64(-1) }, rule.VerdictFAIL, ""},
		{"disk less than a WAL segment", "primary", func(d *CheckData) { d.Disk.Rows[0].AvailBytes = 1 }, rule.VerdictFAIL, ""},
		{"freeze stop line", "primary", func(d *CheckData) { d.Databases.Rows[0].XIDAge = facts.XIDStopAge }, rule.VerdictFAIL, ""},
		{"freeze autovacuum line", "primary", func(d *CheckData) { d.Databases.Rows[0].XIDAge = d.Limits.Rows[0].FreezeMaxAge }, rule.VerdictWARN, ""},
		{"connections missing singleton", "primary", func(d *CheckData) { d.Info.Rows = nil }, rule.VerdictUNKNOWN, "connections"},
		{"disk unknown segment size", "primary", func(d *CheckData) { d.WAL.Rows[0].WALSegmentBytes = nil }, rule.VerdictUNKNOWN, "disk"},
		{"disk at exact segment boundary", "primary", func(d *CheckData) { d.Disk.Rows[0].AvailBytes = 16 << 20 }, rule.VerdictOK, ""},
		{"standby missing receiver", "standby", func(d *CheckData) {
			d.Sync.Status = facts.StatusNotApplicable
			d.Prepared.Status = facts.StatusNotApplicable
			d.Replay.Status = facts.StatusOK
			d.Upstream = facts.InstUpstream{Status: facts.StatusOK}
		}, rule.VerdictWARN, ""},
		{"archive failing", "primary", func(d *CheckData) {
			now := time.Unix(1700000000, 0)
			d.Archive.Rows = []facts.Archiver{{Mode: "on", Command: str("archive-command"), FailedCount: 1, LastFailedTime: &now}}
		}, rule.VerdictWARN, ""},
		{"waiting lock", "primary", func(d *CheckData) {
			d.Locks.Rows = []facts.Lock{{PID: i32(7), Locktype: "relation", Mode: "AccessExclusiveLock", WaitS: f64(20), BlockedBy: []int32{8}}}
		}, rule.VerdictWARN, ""},
		{"prepared transaction", "primary", func(d *CheckData) {
			d.Prepared.Rows = []facts.Prepared{{GID: "old-transaction", AgeS: 1000}}
		}, rule.VerdictWARN, ""},
		{"inactive slot", "primary", func(d *CheckData) { d.Slots.Rows = []facts.Slot{{Name: "old", Active: false}} }, rule.VerdictWARN, ""},
		{"long txn and idle in txn", "primary", func(d *CheckData) {
			d.Activity.Rows = []facts.Session{{PID: 7, State: str("idle in transaction"), StateAgeS: f64(400), XactAgeS: f64(400)}}
		}, rule.VerdictWARN, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := healthyCheck()
			tt.change(&d)
			rep := Check(facts.Context{Role: tt.role}, d, rule.Defaults)
			if rep.Verdict != tt.want {
				t.Fatalf("verdict %s want %s: %+v", rep.Verdict, tt.want, rep.Findings)
			}
			matrix := rep.Data[report.CheckDomainsID]
			if len(matrix.Rows) != 10 {
				t.Fatalf("matrix rows=%d", len(matrix.Rows))
			}
			for _, row := range matrix.Rows {
				if tt.missing == row[0] && row[1] == "ok" {
					t.Errorf("missing domain reported ok: %v", row)
				}
			}
			var out bytes.Buffer
			if err := rep.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			last := -1
			for _, title := range []string{"check " + string(tt.want), "SUMMARY", "DOMAIN MATRIX"} {
				i := strings.Index(out.String(), title)
				if i <= last {
					t.Fatalf("section %s missing or misplaced", title)
				}
				last = i
			}
			if tt.missing != "" && !strings.Contains(out.String(), tt.missing) {
				t.Fatalf("missing coverage not explicit: %s", out.String())
			}
			for _, r := range out.String() {
				if r == 27 {
					t.Fatalf("ANSI in pipe: %q", r)
				}
			}
			checkContract(t, rep)
			out.Reset()
			if err := rep.WriteJSON(&out); err != nil {
				t.Fatal(err)
			}
			var round report.Report
			if err := json.Unmarshal(out.Bytes(), &round); err != nil {
				t.Fatal(err)
			}
			if round.Command != "check" || round.Verdict != tt.want || len(round.Data) != 18 {
				t.Fatalf("bad JSON round trip: %+v", round)
			}
		})
	}
}

// Every interruption point exercises the actual collector, not a prebuilt
// skipped fixture: already collected facts survive and later callbacks never run.
func TestCollectCheckCancellation(t *testing.T) {
	healthy := reflect.ValueOf(healthyCheck())
	for cancelAfter := 0; cancelAfter <= healthy.NumField(); cancelAfter++ {
		t.Run(fmt.Sprintf("after_%d_probes", cancelAfter), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var sources CheckSources
			v := reflect.ValueOf(&sources).Elem()
			var calls []string
			for i := 0; i < v.NumField(); i++ {
				idx := i
				v.Field(i).Set(reflect.MakeFunc(v.Field(i).Type(), func([]reflect.Value) []reflect.Value {
					calls = append(calls, v.Type().Field(idx).Name)
					if len(calls) == cancelAfter {
						cancel()
					}
					return []reflect.Value{healthy.Field(idx)}
				}))
			}
			if cancelAfter == 0 {
				cancel()
			}
			d := CollectCheck(ctx, sources)
			if len(calls) != cancelAfter {
				t.Fatalf("calls=%v want %d", calls, cancelAfter)
			}
			got := reflect.ValueOf(d)
			for i := 0; i < got.NumField(); i++ {
				if i < cancelAfter {
					if !reflect.DeepEqual(got.Field(i).Interface(), healthy.Field(i).Interface()) {
						t.Fatalf("collected data changed at %d", i)
					}
				} else if got.Field(i).FieldByName("Status").Interface() != facts.StatusSkipped {
					t.Fatalf("remaining probe %d not skipped", i)
				}
				if i < len(calls) && calls[i] != v.Type().Field(i).Name {
					t.Fatalf("out of priority order: %v", calls)
				}
			}
		})
	}
}

func TestCheckDomainMatrixWidth(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 120, 160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Setenv("COLUMNS", fmt.Sprint(width))
			d := healthyCheck()
			d.Disk = facts.SpaceDisk{Status: facts.StatusNotApplicable}
			rep := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
			var out bytes.Buffer
			if err := rep.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			_, matrix, found := strings.Cut(out.String(), "DOMAIN MATRIX\n")
			if !found {
				t.Fatal(out.String())
			}
			matrix, _, _ = strings.Cut(matrix, "\nNEXT\n")
			if strings.Contains(matrix, "...") || strings.Contains(strings.Split(matrix, "\n")[0], "DRILLDOWN") != (width >= 100) {
				t.Fatal(matrix)
			}
			for _, name := range []string{"connections", "license", "disk", "replication", "slots", "archive", "freeze", "locks", "txn", "indexes"} {
				if strings.Count(matrix, "\n  "+name+" ") != 1 {
					t.Fatalf("missing %s: %s", name, matrix)
				}
			}
			for _, line := range strings.Split(matrix, "\n") {
				if textWidth(line) > width {
					t.Errorf("matrix exceeds width %d: %s", width, line)
				}
			}
		})
	}
}

func TestCheckFailSurvivesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d := CollectCheck(ctx, CheckSources{Info: func(context.Context) facts.InstInfo {
		cancel()
		return facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{Connections: 97, MaxConnections: 100, SuperuserReserved: 3}}}
	}})
	rep := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
	if rep.Verdict != rule.VerdictFAIL || len(rep.Findings) != 1 {
		t.Fatalf("lost FAIL: %+v", rep)
	}
	for _, row := range rep.Data[report.CheckDomainsID].Rows[1:] {
		if row[1] != "skipped" {
			t.Fatalf("remaining domain: %v", row)
		}
	}
}

func TestCheckFindingsSortedAndReused(t *testing.T) {
	d := healthyCheck()
	d.License.Rows[0].ValidDays = i64(30)
	d.Disk.Rows[0].AvailBytes = 1
	d.Sync.Rows[0].StandbyNames = str("ANY 1 (node2)")
	rep := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
	if len(rep.Findings) != 3 || rep.Findings[0].Level != rule.LevelFAIL {
		t.Fatalf("findings order: %+v", rep.Findings)
	}
	if _, ok := rep.Data[facts.ReplDownstreamsID]; ok {
		t.Fatal("duplicate downstream probe")
	}
	for _, f := range rep.Findings {
		for _, e := range f.Evidence {
			if _, ok := rep.Data[e.ProbeID]; !ok {
				t.Errorf("evidence references uncollected probe %s", e.ProbeID)
			}
		}
	}
}

// A protocol-only peer rejects the real whitelist SQL with a privilege error.
// This exercises actual probe debug wiring without pretending to validate KES
// SQL semantics; error detail deliberately contains a secret and must not leak.
func TestCheckDebugMetadata(t *testing.T) {
	for _, caps := range []facts.Capabilities{{}, {HasActivityQueryID: true, HasLockWaitStart: true}} {
		t.Run(map[bool]string{false: "V8", true: "V9"}[caps.HasActivityQueryID], func(t *testing.T) { checkDebugMetadata(t, caps) })
	}
}

func checkDebugMetadata(t *testing.T, caps facts.Capabilities) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		b := pgproto3.NewBackend(conn, conn)
		if _, err = b.ReceiveStartupMessage(); err != nil {
			return
		}
		b.Send(&pgproto3.AuthenticationOk{})
		b.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "12.1"})
		b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
		b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if b.Flush() != nil {
			return
		}
		for {
			m, err := b.Receive()
			if err != nil {
				return
			}
			switch q := m.(type) {
			case *pgproto3.Query:
				if strings.Contains(q.String, "current_setting('track_activities')") {
					b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte("current_setting"), DataTypeOID: 25, DataTypeSize: -1}}})
					b.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("on")}})
					b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
				} else {
					b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "42501", Message: "permission denied", Detail: "secret-result-value"})
				}
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if b.Flush() != nil {
					return
				}
			case *pgproto3.Terminate:
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cfg, err := pgx.ParseConfig("postgres://user@" + listener.Addr().String() + "/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	x, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = x.Close(ctx); <-done }()
	var debug bytes.Buffer
	ctx = probe.WithDebug(ctx, &debug)
	primary, standby := facts.Context{Role: "primary", Caps: caps}, facts.Context{Role: "standby", Caps: caps}
	d := CollectCheck(ctx, CheckSources{
		Info:        func(c context.Context) facts.InstInfo { return probe.InstInfo(c, x) },
		License:     func(c context.Context) facts.LicenseInfo { return probe.LicenseInfo(c, x) },
		Disk:        func(c context.Context) facts.SpaceDisk { return facts.SpaceDisk{Status: facts.StatusNotApplicable} },
		WAL:         func(c context.Context) facts.SpaceWAL { return probe.SpaceWAL(c, x) },
		Downstreams: func(c context.Context) facts.InstDownstreams { return probe.InstDownstreams(c, x) },
		Upstream:    func(c context.Context) facts.InstUpstream { return probe.InstUpstream(c, x, standby) },
		Sync:        func(c context.Context) facts.ReplSync { return probe.ReplSync(c, x, primary) },
		Replay:      func(c context.Context) facts.ReplReplay { return probe.ReplReplay(c, x, standby) },
		Slots:       func(c context.Context) facts.SlotList { return probe.SlotList(c, x) },
		Archive:     func(c context.Context) facts.ArchiveStatus { return probe.ArchiveStatus(c, x) },
		Ready:       func(c context.Context) facts.ArchiveReady { return probe.ArchiveReady(c, x) },
		Databases:   func(c context.Context) facts.FreezeDatabases { return probe.FreezeDatabases(c, x) },
		Limits:      func(c context.Context) facts.FreezeLimits { return probe.FreezeLimits(c, x) },
		Locks:       func(c context.Context) facts.LockList { return probe.LockList(c, x, primary) },
		Activity:    func(c context.Context) facts.SessionActivity { return probe.SessionActivity(c, x, primary) },
		Indexes:     func(c context.Context) facts.ObjIndexes { return probe.CheckInvalidIndex(c, x) },
		Prepared:    func(c context.Context) facts.TxnPrepared { return probe.TxnPrepared(c, x, primary) },
	})
	rep := Check(primary, d, rule.Defaults)
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	for id := range rep.Data {
		if id == report.CheckDomainsID || id == facts.SpaceDiskID {
			continue
		}
		rx := regexp.MustCompile(`probe=` + regexp.QuoteMeta(id) + ` variant=\S+ hash=[a-f0-9]{12} status=skipped`)
		if !rx.MatchString(debug.String()) {
			t.Errorf("no metadata for %s:\n%s", id, debug.String())
		}
	}
	if strings.Contains(debug.String(), "secret-result-value") || strings.Contains(debug.String(), "postgres://") || strings.Contains(debug.String(), "probe=query ") {
		t.Fatalf("unsafe or anonymous debug: %s", debug.String())
	}
	activityVariant, lockVariant := "v8-base", "state-change"
	if caps.HasActivityQueryID {
		activityVariant = "v9-queryid"
	}
	if caps.HasLockWaitStart {
		lockVariant = "waitstart"
	}
	for _, want := range []string{"probe=session.activity variant=" + activityVariant, "probe=lock.list variant=" + lockVariant} {
		if !strings.Contains(debug.String(), want) {
			t.Errorf("missing debug variant %s", want)
		}
	}
	var out bytes.Buffer
	if err = rep.WriteJSON(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "debug:") {
		t.Fatal("debug contaminated JSON")
	}
}

func TestCheckPrioritizesFailNextNoTruncatedSummaryAndPartialDisk(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	d := healthyCheck()
	d.Info = facts.InstInfo{Status: facts.StatusSkipped, Reason: "timeout"}
	d.License = facts.LicenseInfo{Status: facts.StatusSkipped, Reason: "timeout"}
	d.Slots = facts.SlotList{Status: facts.StatusSkipped, Reason: "timeout"}
	d.Databases = facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{{Datname: "app", XIDAge: facts.XIDStopAge}}}
	d.Disk = facts.SpaceDisk{
		Status: facts.StatusSkipped,
		Reason: "insufficient_privilege: statfs /data/sys_wal: permission denied",
		Rows:   []facts.Mount{{Kind: "data_directory", Path: "/data", Disk: facts.Disk{AvailBytes: 1 << 20, TotalBytes: 10 << 30, UsedBytes: 10<<30 - 1<<20}}},
	}
	rep := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
	if rep.Verdict != rule.VerdictFAIL || len(rep.Findings) != 2 {
		t.Fatalf("expected 2 FAIL findings (disk + freeze), got verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}
	var out bytes.Buffer
	if err := rep.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Count(text, "COVERAGE\n--------") > 1 {
		t.Errorf("duplicate COVERAGE section:\n%s", text)
	}
	_, nextSec, hasNext := strings.Cut(text, "NEXT\n")
	if !hasNext {
		t.Fatalf("missing NEXT section:\n%s", text)
	}
	freezeIdx := strings.Index(nextSec, "kbdiag maint freeze")
	spaceIdx := strings.Index(nextSec, "kbdiag space")
	sessIdx := strings.Index(nextSec, "kbdiag session")
	if freezeIdx < 0 || spaceIdx < 0 {
		t.Errorf("confirmed FAIL domains missing from NEXT:\n%s", nextSec)
	}
	if sessIdx >= 0 && (freezeIdx > sessIdx || spaceIdx > sessIdx) {
		t.Errorf("coverage-only drilldown ranked ahead of FAIL in NEXT:\n%s", nextSec)
	}
	if strings.Contains(strings.Split(text, "NEXT\n")[0], "...") {
		t.Errorf("destructive summary truncation in matrix:\n%s", text)
	}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line exceeds 80 cols (%d): %q", len(line), line)
		}
	}

	// Partial disk skip with plenty of free space reports disk=skipped, verdict=UNKNOWN, and retains missing info in text.
	d2 := healthyCheck()
	d2.Disk = facts.SpaceDisk{
		Status: facts.StatusSkipped,
		Reason: "insufficient_privilege: statfs /data/sys_wal: permission denied",
		Rows:   []facts.Mount{{Kind: "data_directory", Path: "/data", Disk: facts.Disk{AvailBytes: 100 << 30, TotalBytes: 200 << 30}}},
	}
	rep2 := Check(facts.Context{Role: "primary"}, d2, rule.Defaults)
	if rep2.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("expected UNKNOWN, got %s", rep2.Verdict)
	}
	out.Reset()
	if err := rep2.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	joined := strings.NewReplacer("\n    ", " ", "\n  ", " ").Replace(out.String())
	if !strings.Contains(joined, "space.disk=skipped") {
		t.Errorf("missing space.disk=skipped in wrapped matrix:\n%s", out.String())
	}
}

func TestCheckGoldens(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	t.Run("ok", func(t *testing.T) {
		assertGolden(t, "check_ok", Check(c, healthyCheck(), rule.Defaults))
	})
	t.Run("warn_fail", func(t *testing.T) {
		d := healthyCheck()
		d.License.Rows[0].ValidDays = i64(-1)
		d.Locks.Rows = []facts.Lock{{PID: i32(7), Locktype: "relation", Relation: str("public.orders"), Mode: "AccessExclusiveLock", WaitS: f64(25), WaitExact: true, BlockedBy: []int32{8}}}
		assertGolden(t, "check_warn_fail", Check(c, d, rule.Defaults))
	})
	t.Run("partial_unknown", func(t *testing.T) {
		d := healthyCheck()
		d.Disk = facts.SpaceDisk{Status: facts.StatusSkipped, Reason: "insufficient_privilege"}
		d.Locks = facts.LockList{Status: facts.StatusError, Reason: "57014: statement timeout"}
		assertGolden(t, "check_partial_unknown", Check(c, d, rule.Defaults))
	})
}

func TestCheckRecoveryAndIndex(t *testing.T) {
	for _, cmd := range []string{"exit 0", " true ", " :", "/bin/true", "exit  0;"} {
		d := healthyCheck()
		d.Archive.Rows = []facts.Archiver{{Mode: "always", Command: &cmd}}
		d.Indexes.Rows = []facts.ObjIndex{{Schema: "public", Name: "idx_bad_unique"}}
		r := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
		if r.Verdict != rule.VerdictWARN || len(r.Findings) != 2 {
			t.Fatalf("%s: %+v", cmd, r.Findings)
		}
	}
}

func TestCheckAccessHint(t *testing.T) {
	d := healthyCheck()
	d.WAL = facts.SpaceWAL{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501: sys_ls_waldir"}
	r := Check(facts.Context{Role: "primary"}, d, rule.Defaults)
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "sys_monitor") || strings.Contains(b.String(), "NEXT\n") {
		t.Fatal(b.String())
	}
}

func TestCheckMixedCoveragePreservesArtifacts(t *testing.T) {
	t.Setenv("COLUMNS", "")
	d := healthyCheck()
	d.License.Rows[0].ValidDays = i64(-1)
	d.Disk.Status = facts.StatusNotApplicable
	d.WAL.Rows[0].WALSegmentBytes = nil
	d.Locks = facts.LockList{Status: facts.StatusError, Reason: "timeout"}
	d.Activity.Rows = []facts.Session{{PID: 7, Query: str("<insufficient privilege>")}}
	r := Check(facts.Context{Database: "app", User: "客户"}, d, rule.Defaults)
	snapshot := func() string {
		var b bytes.Buffer
		if err := r.WriteJSON(&b); err != nil {
			t.Fatal(err)
		}
		if err := report.WriteCheckHTML(&b, r, report.CheckHTMLOptions{}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	before := snapshot()
	text := adversarialText(t, r)
	header, _, _ := strings.Cut(text, "SUMMARY")
	_, next, _ := strings.Cut(text, "\nNEXT\n")
	for _, want := range []string{"check FAIL", "db=app", "客户", "UNKNOWN", "space.disk=not_applicable", "unknown segment size", "timeout"} {
		if !strings.Contains(header, want) {
			t.Fatal(header)
		}
	}
	if !strings.Contains(next, " lock\n") || !strings.Contains(text, "sys_monitor") || before != snapshot() {
		t.Fatal(text)
	}
}

func TestCheckCrossNodeNext(t *testing.T) {
	t.Setenv("COLUMNS", "160")
	for _, tc := range []struct{ role, id, cmd, note string }{
		{"primary", "repl.sync_short", "status", "run on the missing standby"},
		{"standby", "inst.upstream", "ha slots", "run on the primary"},
	} {
		t.Run(tc.role, func(t *testing.T) {
			d := healthyCheck()
			if tc.role == "primary" {
				d.Sync.Rows[0].StandbyNames = str("ANY 1 (node2)")
			} else {
				d.Sync.Status = facts.StatusNotApplicable
				d.Upstream.Status = facts.StatusOK
			}
			host := tc.role + ".example"
			c := facts.Context{Role: tc.role, Host: host, Port: 54322, Endpoint: host + ":54322", User: "reader", Database: "app", SSLMode: "require"}
			r := Check(c, d, rule.Defaults)
			if len(r.Findings) != 1 || r.Findings[0].ID != tc.id {
				t.Fatal(r.Findings)
			}
			artifacts := func() [2]string {
				var j, h bytes.Buffer
				if err := r.WriteJSON(&j); err != nil {
					t.Fatal(err)
				}
				if err := report.WriteCheckHTML(&h, r, report.CheckHTMLOptions{}); err != nil {
					t.Fatal(err)
				}
				return [2]string{j.String(), h.String()}
			}
			before := artifacts()
			var out bytes.Buffer
			if err := r.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			_, next, _ := strings.Cut(out.String(), "\nNEXT\n")
			bound := "kbdiag -h '" + host + "' -p 54322 -U 'reader' -d 'app' --sslmode 'require' "
			if !strings.Contains(next, "  kbdiag "+tc.cmd+"  # "+tc.note) || strings.Contains(next, bound+tc.cmd) || !strings.Contains(next, bound+"ha repl") {
				t.Fatal(next)
			}
			if strings.Contains(before[0], bound+tc.cmd) || !strings.Contains(before[0], `"kbdiag `+tc.cmd+`"`) || before != artifacts() {
				t.Fatal("changed check artifacts")
			}
		})
	}
}
