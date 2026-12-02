package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// The one running operation stage 0 caught: CREATE INDEX on public.orders
// (progress_node1_sys_index_running). The capture has no start time: 4s is
// made up. regclass prints "orders" (public is on the search_path).
func TestProgressText(t *testing.T) {
	m := loadKsql(t, "progress_node1_sys_index_running").rows[0]
	rel := "orders"
	op := facts.Operation{PID: int32(*kI64(t, m["pid"])), Command: *m["command"], Datname: m["datname"], Relation: &rel, Phase: m["phase"],
		Done: kI64(t, m["blocks_done"]), Total: kI64(t, m["blocks_total"]), Unit: "blocks", RunningS: f64(4.2), WaitingLockers: i64(0)}
	none := facts.ProgressList{Status: facts.StatusOK}
	rep := Progress(v02Context("primary", "system", "local"), facts.ProgressList{Status: facts.StatusOK, Rows: []facts.Operation{op}}, none)
	assertGolden(t, "progress_index", rep)
	if rep.Verdict != rule.VerdictOK {
		t.Errorf("verdict = %s", rep.Verdict)
	}
	// every view empty on node2 (progress_node2_sys_*)
	assertGolden(t, "progress_none", Progress(v02Context("standby", "system", "local"), none, none))
}

// An autovacuum, a CREATE INDEX CONCURRENTLY waiting for transactions, a
// VACUUM FULL in another database, a checkpoint, and one hidden from this
// account.
func TestProgressTextEdges(t *testing.T) {
	ops := []facts.Operation{
		{PID: 10, Command: "autovacuum", Datname: str("test"), Relation: str("public.big"), Phase: str("scanning heap"), Done: i64(250), Total: i64(1000), Unit: "blocks", RunningS: f64(3700)},
		{PID: 11, Command: "CREATE INDEX CONCURRENTLY", Datname: str("test"), Relation: str("t"), Phase: str("waiting for old snapshots"), Done: i64(0), Total: i64(0), Unit: "tuples", RunningS: f64(90), WaitingLockers: i64(2)},
		{PID: 15, Command: "VACUUM", Datname: str("test"), Relation: str("big2"), Phase: str("vacuuming indexes"), Unit: "blocks", RunningS: f64(600)},
		{PID: 16, Command: "CLUSTER", Datname: str("test"), Relation: str("c"), Phase: str("index scanning heap"), Done: i64(12345), Unit: "tuples", RunningS: f64(30)},
		{PID: 12, Command: "VACUUM FULL", Datname: str("other"), Relation: str("16384"), Phase: str("seq scanning heap"), Done: i64(1), Total: i64(3), Unit: "blocks", RunningS: f64(5)},
		{PID: 14, Command: "VACUUM or autovacuum", Datname: str("test")},
	}
	cp := facts.ProgressList{Status: facts.StatusOK, Rows: []facts.Operation{{PID: 13, Command: "CHECKPOINT", Phase: str("flushing\x1b[2J"), Done: i64(10), Total: i64(16384), Unit: "buffers", RunningS: f64(1)}}}
	rep := Progress(v02Context("primary", "kbdiag_ro", "remote"), facts.ProgressList{Status: facts.StatusOK, Rows: ops}, cp)
	assertGolden(t, "progress_edges", rep)
	if rep.Verdict != rule.VerdictUNKNOWN || len(rep.Redacted) != 1 {
		t.Errorf("verdict=%s redacted=%v", rep.Verdict, rep.Redacted)
	}
}

// KES's checkpoint view failing leaves the other three answering.
func TestProgressCheckpointApart(t *testing.T) {
	op := facts.Operation{PID: 1, Command: "VACUUM", Datname: str("test"), Relation: str("t"), Phase: str("scanning heap"), Done: i64(1), Total: i64(2), Unit: "blocks"}
	rep := Progress(v02Context("primary", "system", "local"), facts.ProgressList{Status: facts.StatusOK, Rows: []facts.Operation{op}},
		facts.ProgressList{Status: facts.StatusError, Reason: "42846: cannot cast type bigint to timestamp with time zone"})
	assertGolden(t, "progress_checkpoint_error", rep)
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict = %s", rep.Verdict)
	}
}

func TestProgressNoFalseEmptyWhenProbesFail(t *testing.T) {
	bothBad := Progress(v02Context("primary", "system", "local"),
		facts.ProgressList{Status: facts.StatusError, Reason: "connection failed"},
		facts.ProgressList{Status: facts.StatusSkipped, Reason: "timeout"})
	var buf bytes.Buffer
	if err := bothBad.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "No running operations observed") {
		t.Fatalf("must not claim no running operations when both probes failed:\n%s", buf.String())
	}

	partial := Progress(v02Context("primary", "system", "local"),
		facts.ProgressList{Status: facts.StatusOK},
		facts.ProgressList{Status: facts.StatusError, Reason: "checkpoint view failed"})
	buf.Reset()
	if err := partial.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "incomplete coverage") {
		t.Fatalf("expected incomplete coverage note:\n%s", buf.String())
	}
}

func TestProgressNarrow80Cols(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	op := facts.Operation{
		PID: 94308, Command: "CREATE INDEX CONCURRENTLY", Datname: str("test"),
		Relation: str("kb_prog_day3.big"), Phase: str("waiting for old snapshots"),
		Done: i64(42), Total: i64(43), Unit: "blocks", RunningS: f64(1.3), WaitingLockers: i64(1),
	}
	rep := Progress(v02Context("primary", "system", "local"),
		facts.ProgressList{Status: facts.StatusOK, Rows: []facts.Operation{op}},
		facts.ProgressList{Status: facts.StatusOK})
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"pid 94308  CREATE INDEX CONCURRENTLY", "1 waiting txns", "[NEXT]", "kbdiag lock"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in narrow progress output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "row 1") {
		t.Fatalf("expected compact 2-line cards instead of row 1 dump:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Fatalf("line exceeds 80 columns (%d): %q", len(line), line)
		}
	}
}
