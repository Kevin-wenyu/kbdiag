package scenario

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// contract is PRD §5.2: the columns of each v0.2 probe and the evidence
// fields of each v0.2 finding, plus the probe and finding ids §5.1 shows
// for v0.1, which v0.2 commands reuse.
type contract struct {
	columns  map[string][]string // in order
	commands map[string][]string // command → the probes §5.2 registers for it
	evidence map[string][]string // sorted
	v01      string              // §5.1, searched for reused finding ids
	v01cols  map[string][]string // probe → columns in the §5.1 examples
}

var (
	prdContractOnce sync.Once
	prdContract     contract
	prdContractErr  error
)

var (
	paren    = regexp.MustCompile(`（[^）]*）`)
	backtick = regexp.MustCompile("`([^`]+)`")
	example  = regexp.MustCompile(`"([a-z_]+\.[a-z_]+)": \{[^{}]*?"columns": \[([^\]]*)\]`)
	quoted   = regexp.MustCompile(`"([^"]+)"`)
)

func loadContract(t *testing.T) contract {
	t.Helper()
	prdContractOnce.Do(func() {
		b, err := os.ReadFile("../../docs/PRD.md")
		if err != nil {
			prdContractErr = err
			return
		}
		doc := string(b)
		i, j, k := strings.Index(doc, "### 5.1 "), strings.Index(doc, "### 5.2 "), strings.Index(doc, "## 6. ")
		if i < 0 || j < i || k < j {
			prdContractErr = os.ErrNotExist
			return
		}
		c := contract{columns: map[string][]string{}, commands: map[string][]string{}, evidence: map[string][]string{}, v01: doc[i:j], v01cols: map[string][]string{}}
		for _, m := range example.FindAllStringSubmatch(doc[i:j], -1) {
			var cols []string
			for _, q := range quoted.FindAllStringSubmatch(m[2], -1) {
				cols = append(cols, q[1])
			}
			c.v01cols[m[1]] = cols
		}
		for _, line := range strings.Split(doc[j:k], "\n") {
			cells := strings.Split(line, "|")
			if len(cells) < 5 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
				continue
			}
			// notes in parentheses or after "；" are not fields
			cell, _, _ := strings.Cut(paren.ReplaceAllString(cells[len(cells)-2], ""), "；")
			var fields []string
			for _, m := range backtick.FindAllStringSubmatch(cell, -1) {
				fields = append(fields, m[1])
			}
			for _, m := range backtick.FindAllStringSubmatch(cells[1], -1) {
				if len(cells) == 6 { // finding.id | level | command | evidence
					c.evidence[m[1]] = slices.Sorted(slices.Values(fields))
					continue
				}
				c.columns[m[1]] = fields
				cmd := strings.TrimSpace(cells[2])
				c.commands[cmd] = append(c.commands[cmd], m[1])
			}
		}
		if slices.Equal(c.columns["txn.long"], []string{"session.activity"}) && len(c.v01cols["session.activity"]) > 0 {
			c.columns["txn.long"] = append([]string(nil), c.v01cols["session.activity"]...)
		}
		prdContract = c
	})
	if prdContractErr != nil {
		t.Fatalf("PRD §5.2: %v", prdContractErr)
	}
	return prdContract
}

// v01Commands are the commands whose contract is the §5.1 examples.
var v01Commands = []string{"status", "sessions", "session", "locks", "txn", "waits", "slots"}

// checkContract holds a v0.2 report to PRD §5.2: it carries every probe
// registered for its command, each probe has exactly the registered columns
// in order (a reused v0.1 probe, those of its §5.1 example), and each
// evidence entry of a finding has exactly the registered fields (plan
// stage 18).
func checkContract(t *testing.T, rep *report.Report) {
	t.Helper()
	var buf bytes.Buffer
	if err := rep.WriteJSON(&buf); err != nil {
		t.Fatalf("%s: WriteJSON: %v", rep.Command, err)
	}
	if err := report.ValidateJSONContract(buf.Bytes()); err != nil {
		t.Errorf("%s: JSON contract error: %v", rep.Command, err)
	}
	if slices.Contains(v01Commands, rep.Command) {
		return
	}
	c := loadContract(t)
	for _, id := range c.commands[rep.Command] {
		if _, ok := rep.Data[id]; !ok {
			t.Errorf("%s: no probe %s, which PRD §5.2 registers for it", rep.Command, id)
		}
	}
	for id, p := range rep.Data {
		want, ok := c.columns[id]
		if !ok {
			if want, ok = c.v01cols[id]; !ok {
				t.Errorf("%s: probe %s is in neither PRD §5.2 nor the §5.1 examples", rep.Command, id)
				continue
			}
		}
		if !slices.Equal(p.Columns, want) {
			t.Errorf("%s: probe %s has columns %v, the PRD registers %v", rep.Command, id, p.Columns, want)
		}
	}
	for _, f := range rep.Findings {
		want, ok := c.evidence[f.ID]
		if !ok {
			if !strings.Contains(c.v01, `"`+f.ID+`"`) {
				t.Errorf("%s: finding %s is in neither PRD §5.2 nor §5.1", rep.Command, f.ID)
			}
			continue
		}
		// each evidence entry carries every registered field
		for _, e := range f.Evidence {
			if f.ID == "obj.index_invalid" && e.ProbeID == facts.ObjIndexesID {
				want = []string{"is_ready", "is_valid", "name", "oid", "schema"}
			}
			var got []string
			for k := range e.Fields {
				got = append(got, k)
			}
			sort.Strings(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s: finding %s has evidence %v, PRD §5.2 registers %v", rep.Command, f.ID, got, want)
			}
		}
	}
}

type contractBaseline struct {
	Commands []string            `json:"commands"`
	Probes   map[string][]string `json:"probes"`
	Findings map[string][]string `json:"findings"`
}

func baselineReports(t *testing.T) []*report.Report {
	t.Helper()
	c := v02Context("primary", "system", "local")
	c.Caps = facts.Capabilities{FullVersion: "KingbaseES V009R002C016", DatabaseMode: "pg", ServerVersionNum: 120001, XIDBytes: 8, HasActivityQueryID: true, HasLockWaitStart: true}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	r0 := now.Add(-time.Hour)
	lsn0, lsn1 := "0/1000000", "0/2000000"

	checkD := healthyCheck()
	checkD.Info.Rows[0].Connections = 99
	checkD.License.Rows[0].ValidDays = i64(-1)
	checkD.Locks.Rows = []facts.Lock{{PID: i32(7), Locktype: "relation", Relation: str("public.t"), Mode: "AccessExclusiveLock", WaitS: f64(25), BlockedBy: []int32{8}}}
	checkD.Archive.Rows = []facts.Archiver{{Mode: "on", Command: str("cp %p /arch/%f"), FailedCount: 2, LastFailedTime: &now}}
	checkD.Databases.Rows = []facts.FrozenDatabase{{Datname: "test", XIDAge: facts.XIDStopAge, MXIDAge: 100}}
	checkD.Slots.Rows = []facts.Slot{{Name: "s1", Active: false}}
	checkD.Activity.Rows = []facts.Session{{PID: 9, State: str("idle in transaction"), StateAgeS: f64(400), XactAgeS: f64(400)}}
	checkD.Prepared.Rows = []facts.Prepared{{GID: "g1", AgeS: 1000}}
	checkD.Disk.Rows[0].AvailBytes = 1

	profCap := facts.ProfileCapture{
		RequestedDurationS: 10, Completion: "complete",
		Settings:         facts.ProfileSettings{Status: facts.StatusOK, TrackActivities: "on", TrackIOTiming: "on", TrackCounts: "on"},
		PeakBackends:     map[int64]int64{1: 4},
		SamplesRequested: 11, SamplesCompleted: 11,
		Baseline:        &facts.ProfileDBSample{TakenAt: now, WAL: facts.ProfileLSNPoint{Status: facts.StatusOK, LSN: &lsn0}, DBs: []facts.ProfileDBRow{{DatID: 1, Datname: "shop", NumBackends: 2, XactCommit: 10, StatsReset: &r0}}},
		Latest:          &facts.ProfileDBSample{TakenAt: now.Add(10 * time.Second), WAL: facts.ProfileLSNPoint{Status: facts.StatusOK, LSN: &lsn1}, DBs: []facts.ProfileDBRow{{DatID: 1, Datname: "shop", NumBackends: 4, XactCommit: 20, Deadlocks: 2, TempBytes: 128 << 20, StatsReset: &r0}}},
		ActivitySamples: []facts.ProfileActivitySample{{TakenAt: now, Status: facts.StatusOK, Groups: []facts.ProfileWaitGroup{{WaitEventType: str("Lock"), WaitEvent: str("relation"), State: str("active"), Sessions: 2, MaxWaitAgeS: f64(15)}}}},
	}

	sessRep, _ := Session(c, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 10, State: str("active")}}}, facts.LockList{Status: facts.StatusOK}, SessionOptions{PID: 10, Thresholds: rule.Defaults})
	tableRep, _ := Table(c, facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{OID: 1, Schemaname: "public", Relname: "t"}}}, facts.TableSizes{Status: facts.StatusOK}, facts.TableStats{Status: facts.StatusOK}, facts.TableIndexes{Status: facts.StatusOK}, facts.FreezeLimits{Status: facts.StatusOK}, facts.VacuumSettings{Status: facts.StatusOK})
	xid12 := uint64(12)

	return []*report.Report{
		statusReport(statusFacts("primary")), statusBusy(),
		signalReport("primary", func(s *StatusSignals, _ *facts.WaitSummary) {
			s.Disk.Rows[1].FSID = "separate"
			s.Disk.Rows[1].AvailBytes = 1
			s.Archive.Rows[0] = facts.Archiver{Mode: "on", Command: str("true")}
		}),
		Sessions(c, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 10, State: str("idle in transaction"), StateAgeS: f64(400), BackendXID: &xid12}}}, SessionsOptions{Thresholds: rule.Defaults}),
		sessRep,
		Locks(c, lockFacts(25), LocksOptions{Thresholds: rule.Defaults}),
		Txn(c, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 10, State: str("active"), XactAgeS: f64(400)}}}, facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "g1", AgeS: 1000}}}, TxnOptions{Thresholds: rule.Defaults}),
		TxnTarget(c, TxnTargetOptions{Kind: "xid", XID: 12, Thresholds: rule.Defaults}, facts.SessionActivity{Status: facts.StatusOK}, facts.TxnPrepared{Status: facts.StatusOK}, facts.LockList{Status: facts.StatusOK}, &facts.SlotList{Status: facts.StatusOK}),
		Waits(c, facts.WaitSummary{Status: facts.StatusOK}),
		Slots(c, facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "s1", Active: false}}}),
		SlotDetail(c, "missing", facts.SlotList{Status: facts.StatusOK}, facts.SlotDetail{Status: facts.StatusOK}),
		Space(c, facts.InstDatabases{Status: facts.StatusOK}, facts.SpaceTablespaces{Status: facts.StatusOK}, facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{WALSegmentBytes: i64(16 << 20)}}}, facts.SpaceDisk{Status: facts.StatusOK, Rows: []facts.Mount{{Kind: "data_directory", Path: "/data", Disk: facts.Disk{AvailBytes: 1}}}}),
		WAL(c, facts.WALPosition{Status: facts.StatusOK}, facts.SpaceWAL{Status: facts.StatusOK}, facts.SlotList{Status: facts.StatusOK}, facts.ArchiveReady{Status: facts.StatusOK}),
		Archive(c, facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "on", Command: str("cp %p /arch/%f"), FailedCount: 1, LastFailedTime: &now}}}, facts.ArchiveReady{Status: facts.StatusOK}),
		Checkpoint(c, facts.CheckpointStats{Status: facts.StatusOK}, facts.CheckpointLast{Status: facts.StatusOK}, facts.CheckpointSettings{Status: facts.StatusOK}),
		Repl(c, facts.ReplDownstreams{Status: facts.StatusOK}, facts.ReplSync{Status: facts.StatusOK, Rows: []facts.SyncSetting{{StandbyNames: str("s1"), Commit: "on"}}}, facts.InstUpstream{Status: facts.StatusNotApplicable}, facts.ReplReplay{Status: facts.StatusNotApplicable}),
		Cluster(c, facts.ClusterNodes{Status: facts.StatusOK, Rows: []facts.ClusterNode{{NodeID: 1, NodeName: "n1", Type: "primary", Active: false}, {NodeID: 2, NodeName: "n2", Type: "primary", Active: true}}}, facts.ClusterEvents{Status: facts.StatusOK}, facts.InstDownstreams{Status: facts.StatusOK}, facts.ClusterSyncs{Status: facts.StatusOK}),
		Params(c, facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{{Name: "shared_buffers", PendingRestart: true}}}),
		License(c, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-1)}}}),
		License(c, facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(5)}}}),
		Progress(c, facts.ProgressList{Status: facts.StatusOK}, facts.ProgressList{Status: facts.StatusOK}),
		Freeze(c, facts.FreezeDatabases{Status: facts.StatusOK, Rows: []facts.FrozenDatabase{{Datname: "test", XIDAge: facts.XIDStopAge}}}, facts.FreezeTables{Status: facts.StatusOK, Rows: []facts.FrozenTable{{Relation: "public.t", XIDAge: facts.XIDStopAge}}}, facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{FreezeMaxAge: 200000000, MultiFreezeMaxAge: 400000000}}}, FreezeOptions{}),
		Vacuum(c, facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{{Schemaname: "public", Relname: "t", NDeadTup: 100000, Reltuples: 100}}}, facts.VacuumProgress{Status: facts.StatusOK}, facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "off", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2}}}, VacuumOptions{}),
		tableRep,
		Seq(c, facts.SeqList{Status: facts.StatusOK, Rows: []facts.Sequence{{Schemaname: "public", Sequencename: "s", DataType: "integer", MinValue: 1, MaxValue: 100, IncrementBy: 1, LastValue: i64(100), Readable: true}}}, SeqOptions{}),
		Top(c, facts.SQLTop{Status: facts.StatusOK}, TopOptions{}),
		SQLShow(c, facts.SQLShow{Status: facts.StatusOK, ActiveStatus: facts.StatusOK, Rows: []facts.SQLProfile{sqlProfile(-42, 1, 8, "app", "system")}}, SQLShowOptions{QueryID: -42}),
		ObjSummary(c, facts.ObjSummary{Status: facts.StatusOK}, ObjSummaryOptions{}),
		ObjTables(c, facts.ObjTables{Status: facts.StatusOK}, ObjTablesOptions{}),
		ObjIndexes(c, facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{{OID: 1, Schema: "public", Name: "bad", IsValid: false, IsReady: true}}}, ObjIndexesOptions{}),
		ObjIndexDetail(c, "public.idx", facts.ObjIndexes{Status: facts.StatusOK, Rows: []facts.ObjIndex{{OID: 1, Schema: "public", Name: "idx"}}}, facts.ObjIndexDetail{Status: facts.StatusOK, Rows: []facts.ObjIndexDetailRow{{OID: 1, Schema: "public", Name: "idx", IsValid: false, IsReady: true, IsLive: true}}}),
		HASummary(c, HASummaryData{Downstreams: facts.ReplDownstreams{Status: facts.StatusOK}, Sync: facts.ReplSync{Status: facts.StatusOK}, Replay: facts.ReplReplay{Status: facts.StatusNotApplicable}, Upstream: facts.InstUpstream{Status: facts.StatusNotApplicable}, Slots: facts.SlotList{Status: facts.StatusOK}, Nodes: facts.ClusterNodes{Status: facts.StatusOK}, Events: facts.ClusterEvents{Status: facts.StatusOK}, ClusterSync: facts.ClusterSyncs{Status: facts.StatusOK}, Position: facts.WALPosition{Status: facts.StatusOK}, WAL: facts.SpaceWAL{Status: facts.StatusOK}, Archive: facts.ArchiveStatus{Status: facts.StatusOK}, Ready: facts.ArchiveReady{Status: facts.StatusOK}}),
		MaintSummary(c, MaintSummaryData{VacuumTables: facts.VacuumTables{Status: facts.StatusOK}, Progress: facts.VacuumProgress{Status: facts.StatusOK}, Settings: facts.VacuumSettings{Status: facts.StatusOK}, Databases: facts.FreezeDatabases{Status: facts.StatusOK}, Tables: facts.FreezeTables{Status: facts.StatusOK}, Limits: facts.FreezeLimits{Status: facts.StatusOK}, CheckpointStats: facts.CheckpointStats{Status: facts.StatusOK}, CheckpointLast: facts.CheckpointLast{Status: facts.StatusOK}, CheckpointSettings: facts.CheckpointSettings{Status: facts.StatusOK}}, MaintSummaryOptions{}),
		InstSummary(c, InstSummaryData{Info: facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{Version: "V9", MaxConnections: 100, Connections: 5}}}, Params: facts.ParamsChanged{Status: facts.StatusOK}, License: facts.LicenseInfo{Status: facts.StatusOK, Rows: []facts.License{{ValidDays: i64(-2)}}}}),
		Profile(c, profCap),
		Check(c, checkD, rule.Defaults),
	}
}

func TestContractBaselineImmutable(t *testing.T) {
	c := loadContract(t)
	probes := map[string][]string{}
	findings := map[string][]string{}
	cmdSet := map[string]bool{}

	for pid, cols := range c.v01cols {
		probes[pid] = append([]string(nil), cols...)
	}
	for pid, cols := range c.columns {
		probes[pid] = append([]string(nil), cols...)
	}
	for cmd := range c.commands {
		cmdSet[cmd] = true
	}
	for _, cmd := range v01Commands {
		cmdSet[cmd] = true
	}
	for fid, ev := range c.evidence {
		findings[fid] = append([]string(nil), ev...)
	}

	for _, rep := range baselineReports(t) {
		cmdSet[rep.Command] = true
		var buf bytes.Buffer
		if err := rep.WriteJSON(&buf); err != nil {
			t.Fatalf("%s WriteJSON: %v", rep.Command, err)
		}
		if err := report.ValidateJSONContract(buf.Bytes()); err != nil {
			t.Fatalf("%s ValidateJSONContract: %v", rep.Command, err)
		}
		for pid, p := range rep.Data {
			if existing, ok := probes[pid]; ok {
				if !slices.Equal(existing, p.Columns) {
					t.Fatalf("probe %s columns inconsistent across reports/PRD: %v vs %v", pid, existing, p.Columns)
				}
			} else {
				probes[pid] = append([]string(nil), p.Columns...)
			}
		}
		for _, f := range rep.Findings {
			fieldSet := map[string]bool{}
			for _, k := range findings[f.ID] {
				fieldSet[k] = true
			}
			for _, ev := range f.Evidence {
				for k := range ev.Fields {
					fieldSet[k] = true
				}
			}
			var sorted []string
			for k := range fieldSet {
				sorted = append(sorted, k)
			}
			sort.Strings(sorted)
			findings[f.ID] = sorted
		}
	}

	if len(probes) < 45 || len(findings) < 30 || len(cmdSet) < 25 {
		t.Fatalf("incomplete baseline collection: probes=%d findings=%d commands=%d", len(probes), len(findings), len(cmdSet))
	}

	var commands []string
	for cmd := range cmdSet {
		commands = append(commands, cmd)
	}
	sort.Strings(commands)
	current := contractBaseline{Commands: commands, Probes: probes, Findings: findings}
	encoded, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')

	baselinePath := filepath.Join("testdata", "contract-baseline.json")
	if os.Getenv("KBDIAG_UPDATE_BASELINE") == "1" {
		if err := os.WriteFile(baselinePath, encoded, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("read %s: %v (generate with KBDIAG_UPDATE_BASELINE=1 go test ./internal/scenario -run TestContractBaselineImmutable)", baselinePath, err)
	}
	var frozen contractBaseline
	if err := json.Unmarshal(raw, &frozen); err != nil {
		t.Fatalf("unmarshal %s: %v", baselinePath, err)
	}
	for _, cmd := range frozen.Commands {
		if !cmdSet[cmd] {
			t.Errorf("breaking contract change: frozen command %q was removed", cmd)
		}
	}
	for pid, wantCols := range frozen.Probes {
		gotCols, ok := probes[pid]
		if !ok {
			t.Errorf("breaking contract change: frozen probe_id %q was removed", pid)
			continue
		}
		if len(gotCols) < len(wantCols) || !slices.Equal(gotCols[:len(wantCols)], wantCols) {
			t.Errorf("breaking contract change: probe %q columns %v broke frozen prefix %v", pid, gotCols, wantCols)
		}
	}
	for fid, wantEv := range frozen.Findings {
		gotEv, ok := findings[fid]
		if !ok {
			t.Errorf("breaking contract change: frozen finding.id %q was removed", fid)
			continue
		}
		for _, k := range wantEv {
			if !slices.Contains(gotEv, k) {
				t.Errorf("breaking contract change: finding %q dropped evidence field %q", fid, k)
			}
		}
	}
	if !bytes.Equal(raw, encoded) {
		t.Errorf("contract baseline drifted (new IDs or fields detected); review carefully and update with KBDIAG_UPDATE_BASELINE=1 go test ./internal/scenario -run TestContractBaselineImmutable")
	}
}

// The parser finds the whole table: a format change would otherwise make
// checkContract pass vacuously.
func TestContractParses(t *testing.T) {
	c := loadContract(t)
	if len(c.columns) < 30 || len(c.evidence) < 13 || len(c.commands) < 14 {
		t.Fatalf("parsed %d probes, %d findings and %d commands from PRD §5.2", len(c.columns), len(c.evidence), len(c.commands))
	}
	for _, id := range []string{"session.activity", "lock.list", "slot.list", "inst.databases", "inst.upstream", "inst.downstreams", "inst.disk"} {
		if len(c.v01cols[id]) == 0 {
			t.Errorf("no columns for %s in the PRD §5.1 examples", id)
		}
	}
	if got := c.columns["progress.checkpoint"]; !slices.Contains(got, "waiting_lockers") {
		t.Errorf("progress.checkpoint = %v", got)
	}
	if got := c.evidence["seq.exhausted"]; len(got) != 7 {
		t.Errorf("seq.exhausted = %v", got)
	}
}
