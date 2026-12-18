package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// vacuumFacts rebuilds vacuum from the stage 0 captures of node1 with the
// dead-tuple table. The capture has no reltuples per table: n_live_tup stands
// in for it, except kbdiag_inj_dead, whose reltuples (10000) and reloptions
// come from vacuum_node1_sys_reloptions_dead.
func vacuumFacts(t *testing.T) (facts.VacuumTables, facts.VacuumProgress, facts.VacuumSettings) {
	t.Helper()
	opts := map[string][]string{}
	tuples := map[string]float32{}
	for _, m := range loadKsql(t, "vacuum_node1_sys_reloptions_dead").rows {
		// ksql prints the text[] as {a=b,c=d}
		opts[*m["rel"]] = strings.Split(strings.Trim(*m["reloptions"], "{}"), ",")
		tuples[*m["rel"]] = float32(*kF64(t, m["reltuples"]))
	}
	tb := facts.VacuumTables{Status: facts.StatusOK}
	for _, m := range loadKsql(t, "vacuum_node1_sys_tables_dead").rows {
		rel := *m["relname"]
		n, ok := tuples[rel]
		if !ok {
			n = float32(*kI64(t, m["n_live_tup"]))
		}
		tb.Rows = append(tb.Rows, facts.VacuumTable{Schemaname: *m["schemaname"], Relname: rel, NLiveTup: *kI64(t, m["n_live_tup"]),
			NDeadTup: *kI64(t, m["n_dead_tup"]), Reltuples: n, Reloptions: opts[rel],
			VacuumCount: *kI64(t, m["vacuum_count"]), AutovacuumCount: *kI64(t, m["autovacuum_count"])})
	}
	set := map[string]string{}
	for _, m := range loadKsql(t, "vacuum_node1_sys_settings").rows {
		set[*m["name"]] = *m["setting"]
	}
	s := facts.VacuumSetting{Autovacuum: set["autovacuum"], TrackCounts: set["track_counts"], Threshold: *kI64OrNil(str(set["autovacuum_vacuum_threshold"])),
		ScaleFactor: *kF64(t, str(set["autovacuum_vacuum_scale_factor"])), NaptimeS: *kI64OrNil(str(set["autovacuum_naptime"])), MaxWorkers: 3}
	return tb, facts.VacuumProgress{Status: facts.StatusOK}, facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{s}}
}

func TestVacuumText(t *testing.T) {
	tb, p, s := vacuumFacts(t)
	t.Run("primary", func(t *testing.T) {
		c := v02Context("primary", "system", "local")
		c.Database = "test"
		rep := Vacuum(c, tb, p, s, VacuumOptions{Limit: 20})
		assertGolden(t, "vacuum_primary", rep)
		if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 1 {
			t.Errorf("verdict=%s findings=%d", rep.Verdict, len(rep.Findings))
		}
	})
	// node2: the same table reads all zeros there (vacuum_node2_sys_tables_dead)
	t.Run("standby", func(t *testing.T) {
		c := v02Context("standby", "system", "local")
		c.Database = "test"
		na := facts.VacuumTables{Status: facts.StatusNotApplicable, Reason: "standby: table statistics are local to each node and stay 0 here; run on the primary"}
		np := facts.VacuumProgress{Status: facts.StatusNotApplicable, Reason: "standby: autovacuum does not run here; run on the primary"}
		rep := Vacuum(c, na, np, s, VacuumOptions{Limit: 20})
		assertGolden(t, "vacuum_standby", rep)
		if rep.Verdict != rule.VerdictOK {
			t.Errorf("verdict=%s", rep.Verdict)
		}
	})
}

// Running vacuums (autovacuum, manual in another database, masked),
// settings not collected, autovacuum off globally, a hostile table name,
// reltuples in the billions.
func TestVacuumTextEdges(t *testing.T) {
	c := v02Context("primary", "kbdiag_ro", "local")
	c.Database = "test"
	tb := facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
		{Schemaname: "public", Relname: "big", NLiveTup: 3_000_000_000, NDeadTup: 700_000_000, Reltuples: 3_000_000_000, LastAutovacuumAgeS: f64(90061), AutovacuumCount: 12},
		{Schemaname: "public", Relname: "x\x1b[2J", NDeadTup: 60, Reltuples: 0, Reloptions: []string{"autovacuum_enabled=false"}, LastVacuumAgeS: f64(5)},
	}}
	p := facts.VacuumProgress{Status: facts.StatusOK, Rows: []facts.VacuumRun{
		{PID: 101, Datname: str("test"), Relation: str("public.big"), Phase: str("scanning heap"), HeapBlksTotal: i64(1000), HeapBlksScanned: i64(250), IsAutovacuum: boolp(true), XactAgeS: f64(3700)},
		{PID: 102, Datname: str("other"), Relation: str("16384"), Phase: str("vacuuming indexes"), HeapBlksTotal: i64(0), HeapBlksScanned: i64(0), IsAutovacuum: boolp(false), XactAgeS: f64(2)},
		{PID: 103, Datname: str("test"), Relation: str("public.t")},
	}}
	off := facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "off", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2, NaptimeS: 60, MaxWorkers: 3}}}
	rep := Vacuum(c, tb, p, off, VacuumOptions{Limit: 20})
	assertGolden(t, "vacuum_edges", rep)
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 2 || len(rep.Redacted) != 1 {
		t.Errorf("verdict=%s findings=%d redacted=%v", rep.Verdict, len(rep.Findings), rep.Redacted)
	}
	rep = Vacuum(c, tb, facts.VacuumProgress{Status: facts.StatusOK}, facts.VacuumSettings{Status: facts.StatusSkipped, Reason: "timeout 57014: canceling statement due to statement timeout"}, VacuumOptions{Limit: 1})
	assertGolden(t, "vacuum_nosettings", rep)
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict=%s", rep.Verdict)
	}
}

func TestVacuumNarrow60ColsAndScope(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c := v02Context("primary", "system", "local")
	c.Database = "test"
	tb := facts.VacuumTables{Status: facts.StatusOK, Rows: []facts.VacuumTable{
		{Schemaname: "kb_vac_day3", Relname: "orders", NLiveTup: 400, NDeadTup: 250, Reltuples: -1, Reloptions: []string{"autovacuum_enabled=false"}},
	}}
	p := facts.VacuumProgress{Status: facts.StatusOK, Rows: []facts.VacuumRun{
		{PID: 101, Datname: str("test"), Relation: str("kb_vac_day3.orders"), Phase: str("scanning heap"), HeapBlksTotal: i64(1000), HeapBlksScanned: i64(250), IsAutovacuum: boolp(false), XactAgeS: f64(12)},
	}}
	s := facts.VacuumSettings{Status: facts.StatusOK, Rows: []facts.VacuumSetting{{Autovacuum: "on", TrackCounts: "on", Threshold: 50, ScaleFactor: 0.2, NaptimeS: 60, MaxWorkers: 3}}}
	rep := Vacuum(c, tb, p, s, VacuumOptions{Limit: 20, Schemas: []string{"kb_vac_day3"}})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"schemas=kb_vac_day3", "DEAD%=38.5%", "kb_vac_day3.orders", "DUE=yes", "AUTO=table-off", "PID=101", "KIND=manual"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in narrow output:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 60 {
			t.Fatalf("line exceeds 60 columns (%d): %q", len(line), line)
		}
	}

	// Skipped vacuum.progress must prevent false OK even when tables are clean.
	cleanTables := facts.VacuumTables{Status: facts.StatusOK}
	incomplete := Vacuum(c, cleanTables, facts.VacuumProgress{Status: facts.StatusSkipped, Reason: "timeout"}, s, VacuumOptions{Limit: 20})
	if incomplete.Verdict != rule.VerdictUNKNOWN {
		t.Fatalf("expected UNKNOWN when vacuum.progress skipped, got %s", incomplete.Verdict)
	}
}

func boolp(b bool) *bool { return &b }

func TestVacuumCountsOff(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	tb, p, s := vacuumFacts(t)
	s.Rows[0].TrackCounts = "off"
	tb.Rows[0].Relname = "orders  2026"
	rep := Vacuum(v02Context("primary", "system", "local"), tb, p, s, VacuumOptions{Limit: 1})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"track_counts=off", "orders  2026", "DEAD=?", "DEAD%=?", "DUE=?"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("missing %q:\n%s", want, buf.String())
		}
	}
}
