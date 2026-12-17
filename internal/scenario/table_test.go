package scenario

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// tableFacts rebuilds table from the stage 0 captures of the test table
// public.kbdiag_inj_tbl (20000 rows, a quarter deleted, a primary key, an
// index and a TOAST table). The capture has no now(): the collection time
// is set 60s after its last analyze.
func tableFacts(t *testing.T, node string) (facts.Context, facts.TableInfos, facts.TableStats, facts.TableIndexes) {
	t.Helper()
	cl := loadKsql(t, "table_"+node+"_sys_class").rows[0]
	sz := loadKsql(t, "table_"+node+"_sys_sizes").rows[0]
	xid, mxid := *kI64(t, cl["frozen_age"]), int64(0)
	// the sizes capture has two columns named pg_total_relation_size: the
	// loader keeps the last (the TOAST table's)
	info := facts.TableInfo{OID: uint32(*kI64(t, cl["oid"])), Schemaname: "public", Relname: *cl["relname"], Relkind: *cl["relkind"], Relpersistence: *cl["relpersistence"],
		Reltuples: float32(*kF64(t, cl["reltuples"])), Relpages: int32(*kI64(t, cl["relpages"])), XIDAge: &xid, MXIDAge: &mxid}
	// the capture has pg_relation_size (main fork only); the probe's heap is
	// pg_table_size less TOAST, i.e. the total less indexes and TOAST
	toast := *kI64(t, sz["pg_total_relation_size"])
	tableSize = facts.TableSizes{Status: facts.StatusOK, Rows: []facts.TableSize{{TotalBytes: 3555328, TableBytes: 3555328 - *kI64(t, sz["pg_indexes_size"]) - toast,
		IndexBytes: *kI64(t, sz["pg_indexes_size"]), ToastBytes: &toast}}}
	at := time.Date(2026, 9, 27, 22, 42, 52, 0, cst)
	c := v02Context("primary", "system", "local")
	if node == "node2" {
		c.Role = "standby"
	}
	c.CollectedAt, c.Database = at, "test"
	stats := facts.TableStats{Status: facts.StatusNotApplicable, Reason: "standby: table statistics are local to each node and stay 0 here; run on the primary"}
	if c.Role == "primary" {
		m := loadKsql(t, "table_"+node+"_sys_stat").rows[0]
		io := loadKsql(t, "table_"+node+"_sys_iostat").rows[0]
		analyzed := at.Sub(*kTime(t, m["last_analyze"])).Seconds()
		stats = facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{NLiveTup: *kI64(t, m["n_live_tup"]), NDeadTup: *kI64(t, m["n_dead_tup"]),
			NModSinceAnalyze: *kI64(t, m["n_mod_since_analyze"]), LastAnalyzeAgeS: &analyzed, VacuumCount: *kI64(t, m["vacuum_count"]), AutovacuumCount: *kI64(t, m["autovacuum_count"]),
			AnalyzeCount: *kI64(t, m["analyze_count"]), AutoanalyzeN: *kI64(t, m["autoanalyze_count"]), SeqScan: *kI64(t, m["seq_scan"]), SeqTupRead: *kI64(t, m["seq_tup_read"]),
			IdxScan: kI64(t, m["idx_scan"]), IdxTupFetch: kI64(t, m["idx_tup_fetch"]), NTupIns: *kI64(t, m["n_tup_ins"]), NTupUpd: *kI64(t, m["n_tup_upd"]),
			NTupDel: *kI64(t, m["n_tup_del"]), NTupHotUpd: *kI64(t, m["n_tup_hot_upd"]), HeapBlksRead: kI64(t, io["heap_blks_read"]), HeapBlksHit: kI64(t, io["heap_blks_hit"]),
			IdxBlksRead: kI64(t, io["idx_blks_read"]), IdxBlksHit: kI64(t, io["idx_blks_hit"])}}}
	}
	scans := map[string]*int64{}
	for _, m := range loadKsql(t, "table_"+node+"_sys_idxstat").rows {
		if c.Role == "primary" {
			scans[*m["indexrelname"]] = kI64(t, m["idx_scan"])
		}
	}
	ix := facts.TableIndexes{Status: facts.StatusOK}
	for _, m := range loadKsql(t, "table_"+node+"_sys_indexes").rows {
		def := *m["def"]
		name := def[len("CREATE INDEX "):]
		if kBool(m["indisunique"]) {
			name = def[len("CREATE UNIQUE INDEX "):]
		}
		for i := range name {
			if name[i] == ' ' {
				name = name[:i]
				break
			}
		}
		ix.Rows = append(ix.Rows, facts.TableIndex{Name: name, Definition: def, Bytes: kI64(t, m["size"]), IsUnique: kBool(m["indisunique"]),
			IsPrimary: kBool(m["indisprimary"]), IsValid: kBool(m["indisvalid"]), IdxScan: scans[name]})
	}
	// the probe orders by name
	if len(ix.Rows) == 2 && ix.Rows[0].Name > ix.Rows[1].Name {
		ix.Rows[0], ix.Rows[1] = ix.Rows[1], ix.Rows[0]
	}
	return c, facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{info}}, stats, ix
}

func TestTableDiagnosticClues(t *testing.T) {
	age := int64(190000000)
	zero := int64(0)
	i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "public", Relname: "orders", Relkind: "r", Reltuples: 20000, XIDAge: &age}}}
	s := facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{NLiveTup: 10000, NDeadTup: 10000, NTupUpd: 100, NTupHotUpd: 10, SeqScan: 1000, IdxScan: &zero}}}
	x := facts.TableIndexes{Status: facts.StatusOK, Rows: []facts.TableIndex{{Name: "bad", IsValid: false}, {Name: "pk", IsValid: true, IsPrimary: true, IdxScan: &zero}, {Name: "uniq", IsValid: true, IsUnique: true, IdxScan: &zero}, {Name: "ordinary", IsValid: true, IdxScan: &zero}}}
	t.Setenv("COLUMNS", "100")
	r, _ := Table(facts.Context{Role: "primary"}, i, facts.TableSizes{Status: facts.StatusOK}, s, x, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	normText := strings.Join(strings.Fields(text), " ")
	for _, want := range []string{"TABLE", "HEALTH", "INDEXES", "NEXT", "INDEX SIZE SCANS VALID FLAGS", "dead ratio=50.0%", "INVALID (!indisvalid)", "PK/UNIQUE", "candidate for workload review only", "10.0%", "low HOT ratio", "high sequential-scan clue", "autovacuum_freeze_max_age=200000000", "reset", "standby"} {
		if !strings.Contains(normText, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "estimates and lag alone") {
		t.Fatal(text)
	}
	if strings.Contains(text, "DROP INDEX") {
		t.Fatal("unsafe automatic index remediation")
	}
	if r.Command != "table" || len(r.Data) != 6 {
		t.Fatalf("table JSON contract changed: %+v", r)
	}
}

func TestTableDiagnosticCoverage(t *testing.T) {
	for _, kind := range []string{"r", "p", "m", "t"} {
		t.Run(kind, func(t *testing.T) {
			i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "public", Relname: "t", Relkind: kind}}}
			s := facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{}}}
			r, _ := Table(facts.Context{Role: "standby"}, i, facts.TableSizes{Status: facts.StatusSkipped, Reason: "locked"}, s, facts.TableIndexes{Status: facts.StatusSkipped}, freezeLimitsLab(), vacuumSettingsLab())
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"unavailable", "undefined", "no updates recorded"} {
				if !strings.Contains(b.String(), want) {
					t.Fatal(b.String())
				}
			}
			if kind == "p" && !strings.Contains(b.String(), "partition parent") {
				t.Fatal(b.String())
			}
			if r.Verdict != rule.VerdictUNKNOWN {
				t.Fatalf("expected UNKNOWN when table.size/indexes skipped, got %s", r.Verdict)
			}
		})
	}

	// Schema containing double quotes must not receive extra backslash escapes inside shell [NEXT].
	qInfo := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: `a"b`, Relname: "orders", Relkind: "r", Relpersistence: "p"}}}
	qRep, _ := Table(facts.Context{Role: "primary", Database: "test"}, qInfo,
		facts.TableSizes{Status: facts.StatusOK, Rows: []facts.TableSize{{TotalBytes: 8192, TableBytes: 8192}}},
		facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{}}},
		facts.TableIndexes{Status: facts.StatusOK}, freezeLimitsLab(), vacuumSettingsLab())
	var qb bytes.Buffer
	if err := qRep.WriteText(&qb); err != nil {
		t.Fatal(err)
	}
	joined := strings.NewReplacer("\n    ", "", "\n  ", "").Replace(qb.String())
	if !strings.Contains(joined, `--schema 'a"b'`) || strings.Contains(joined, `\"`) {
		t.Fatalf("unexpected quote escaping in NEXT:\n%s", qb.String())
	}
}

func TestTableAndTopNarrowHierarchy(t *testing.T) {
	t.Setenv("COLUMNS", "40")
	c, i, s, x := tableFacts(t, "node1")
	r, _ := Table(c, i, tableSize, s, x, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(b.String(), "\n") {
		if n > 0 && len(line) > 40 {
			t.Errorf("over width: %q", line)
		}
		for _, ch := range line {
			if ch > 127 || ch == 27 {
				t.Fatalf("non-ASCII output: %q", line)
			}
		}
	}
	b.Reset()
	p := sqlProfile(1, 2, 3, "app", "reader")
	top := Top(c, facts.SQLTop{Status: facts.StatusOK, Rows: []facts.Statement{p.Statement}}, TopOptions{By: "time"})
	if err := top.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(b.String(), "\n") {
		if n > 0 && len(line) > 40 {
			t.Errorf("over width: %q", line)
		}
	}
	if !strings.Contains(b.String(), "QUERYID\n  1\n") || !strings.Contains(b.String(), "NEXT\n") {
		t.Fatal(b.String())
	}
}

// tableSize is set by tableFacts for the same capture.
var tableSize facts.TableSizes

func freezeLimitsLab() facts.FreezeLimits {
	return facts.FreezeLimits{Status: facts.StatusOK, Rows: []facts.FreezeLimit{{FreezeMaxAge: 200_000_000, MultiFreezeMaxAge: 400_000_000, FreezeTableAge: 150_000_000}}}
}

func vacuumSettingsLab() facts.VacuumSettings {
	return facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "on", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2, NaptimeS: 60, MaxWorkers: 3}}}
}

func TestTableText(t *testing.T) {
	for _, node := range []string{"node1", "node2"} {
		golden := map[string]string{"node1": "table_primary", "node2": "table_standby"}[node]
		t.Run(golden, func(t *testing.T) {
			c, i, s, x := tableFacts(t, node)
			rep, found := Table(c, i, tableSize, s, x, freezeLimitsLab(), vacuumSettingsLab())
			assertGolden(t, golden, rep)
			if !found || rep.Verdict != rule.VerdictOK {
				t.Errorf("found=%v verdict=%s", found, rep.Verdict)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		c, _, _, _ := tableFacts(t, "node1")
		rep, found := Table(c, facts.TableInfos{Status: facts.StatusOK}, facts.TableSizes{Status: facts.StatusNotApplicable}, facts.TableStats{Status: facts.StatusOK}, facts.TableIndexes{Status: facts.StatusOK}, freezeLimitsLab(), vacuumSettingsLab())
		assertGolden(t, "table_missing", rep)
		if found || rep.Verdict != rule.VerdictUNKNOWN {
			t.Errorf("found=%v verdict=%s", found, rep.Verdict)
		}
	})
}

// An index given as the name; an unlogged table past both lines with an
// invalid index and a hostile name; statistics not collected.
func TestTableTextEdges(t *testing.T) {
	c, _, _, _ := tableFacts(t, "node1")
	idx := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "public", Relname: "orders_pkey", Relkind: "i"}}}
	rep, found := Table(c, idx, facts.TableSizes{Status: facts.StatusNotApplicable}, facts.TableStats{Status: facts.StatusNotApplicable}, facts.TableIndexes{Status: facts.StatusNotApplicable}, freezeLimitsLab(), vacuumSettingsLab())
	assertGolden(t, "table_index", rep)
	if found || rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("found=%v verdict=%s", found, rep.Verdict)
	}

	old, mx := int64(250_000_000), int64(3)
	info := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "app", Relname: "Q\x1b[2J", Relkind: "r", Relpersistence: "u", Reltuples: 1e6,
		Reloptions: []string{"autovacuum_enabled=false", "fillfactor=70"}, XIDAge: &old, MXIDAge: &mx}}}
	sizes := facts.TableSizes{Status: facts.StatusOK, Rows: []facts.TableSize{{TotalBytes: 5 << 30, TableBytes: 4 << 30, IndexBytes: 1 << 30}}}
	st := facts.TableStats{Status: facts.StatusOK, Rows: []facts.TableStat{{NLiveTup: 1e6, NDeadTup: 600_000, LastAutovacuumAgeS: f64(8 * 86400), AutovacuumCount: 3}}}
	ix := facts.TableIndexes{Status: facts.StatusOK, Rows: []facts.TableIndex{{Name: "q_idx", Definition: "CREATE INDEX q_idx ON app.\"Q\" USING btree (a)", Bytes: i64(1 << 30), IsValid: false}}}
	rep, _ = Table(c, info, sizes, st, ix, freezeLimitsLab(), vacuumSettingsLab())
	assertGolden(t, "table_edges", rep)
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 2 {
		t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}
	rep, _ = Table(c, info, facts.TableSizes{Status: facts.StatusSkipped, Reason: "timeout 55P03: canceling statement due to lock timeout"},
		facts.TableStats{Status: facts.StatusOK}, ix, freezeLimitsLab(), facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "off", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2}}})
	assertGolden(t, "table_locked", rep)
	var out bytes.Buffer
	if err := rep.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(out.String(), "HEALTH\n")
	health, next, _ := strings.Cut(body, "INDEXES  (")
	if !strings.Contains(health, "kbdiag lock") || !strings.Contains(next, "kbdiag lock") {
		t.Fatal(out.String())
	}
	if rep.Verdict != rule.VerdictWARN {
		t.Errorf("locked, autovacuum off, old table: %s", rep.Verdict)
	}
}

func TestTableProbeCoverage(t *testing.T) {
	c, i, s, x := tableFacts(t, "node2")
	for _, st := range []facts.Status{facts.StatusSkipped, facts.StatusError} {
		r, _ := Table(c, i, tableSize, s, x, freezeLimitsLab(), facts.VacuumSettings{Status: st})
		if r.Verdict != rule.VerdictUNKNOWN || report.ExitCode(r.Verdict) != 3 {
			t.Errorf("standby vacuum settings %s: %s", st, r.Verdict)
		}
	}
}

func TestTableMissingLimitsAndConfirmedFailure(t *testing.T) {
	c, i, s, x := tableFacts(t, "node1")
	i.Rows[0].Relkind, i.Rows[0].XIDAge = "p", nil
	r, _ := Table(c, i, tableSize, s, x, facts.FreezeLimits{Status: facts.StatusSkipped}, vacuumSettingsLab())
	if report.ExitCode(r.Verdict) != 3 {
		t.Fatalf("parent without freeze limits: %s", r.Verdict)
	}
	i.Rows[0].Relkind, i.Rows[0].XIDAge = "r", i64(facts.XIDStopAge)
	r, _ = Table(c, i, tableSize, s, facts.TableIndexes{Status: facts.StatusError}, freezeLimitsLab(), vacuumSettingsLab())
	if report.ExitCode(r.Verdict) != 2 {
		t.Fatalf("confirmed stop age with index error: %s", r.Verdict)
	}
}

func TestTableDetailNarrowUTF8(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c, i, s, x := tableFacts(t, "node1")
	i.Rows[0].Relname = "订单\x1b"
	x.Rows[0].Name = "索引\u202e"
	x.Rows[0].Definition = "CREATE INDEX 索引 ON public.订单 USING btree (客户编号, 创建时间)"
	r, _ := Table(c, i, tableSize, s, x, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(b.String(), "\n") {
		if textWidth(line) > 60 {
			t.Errorf("too wide %q", line)
		}
	}
	norm := strings.Join(strings.Fields(b.String()), " ")
	for _, want := range []string{`订单\x1b`, `索引\u202e`, x.Rows[0].Definition, x.Rows[1].Definition} {
		if !strings.Contains(norm, want) {
			t.Errorf("missing %q in %s", want, b.String())
		}
	}
	if strings.Contains(norm, "row 1") {
		t.Fatal(norm)
	}
}

func TestTableParentWithoutShellTarget(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: "销售", Relname: "订单", Relkind: "p"}}}
	r, _ := Table(facts.Context{}, i, facts.TableSizes{}, facts.TableStats{}, facts.TableIndexes{}, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "销售.订单") || strings.Contains(b.String(), "--schema") {
		t.Fatal(b.String())
	}
}

func TestLockedParentNext(t *testing.T) {
	t.Setenv("COLUMNS", "")
	schema, child := "public", "child"
	i := facts.TableInfos{Status: facts.StatusOK, Rows: []facts.TableInfo{{Schemaname: schema, Relname: "parent", Relkind: "p", ChildSchema: &schema, ChildName: &child}}}
	r, _ := Table(facts.Context{Database: "shop"}, i, facts.TableSizes{Status: facts.StatusSkipped, Reason: "55P03"}, facts.TableStats{}, facts.TableIndexes{}, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	_, next, _ := strings.Cut(b.String(), "NEXT\n")
	for _, want := range []string{"kbdiag lock -d shop", "--tree --bounds", `"public"."child"`} {
		if !strings.Contains(next, want) {
			t.Error(next)
		}
	}
}

func TestTableMaintenanceAndDefinitions(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c, i, s, x := tableFacts(t, "node1")
	r, _ := Table(c, i, tableSize, s, x, freezeLimitsLab(), vacuumSettingsLab())
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"vacuum=never auto=never analyze=59s ago auto=never", "INDEXES  (2, cumulative node-local counters)", "  definitions:\n    kbdiag_inj_tbl_n    : CREATE INDEX", "    kbdiag_inj_tbl_pkey : CREATE UNIQUE INDEX"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}
