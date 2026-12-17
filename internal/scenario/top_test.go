package scenario

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// topFacts rebuilds sql.top from the stage 0 capture taken with
// sys_stat_statements.track=top set in one session (the lab's server
// setting is none, so kbdiag itself would see it skipped). userid 10 is
// system and dbid 13778 is test (space_node1_sys_dbsize).
func topFacts(t *testing.T, user string) facts.SQLTop {
	t.Helper()
	// kbdiag's own connection sees the server's track=none, as it would have
	top := facts.SQLTop{Status: facts.StatusOK, Track: "none"}
	for _, m := range loadKsql(t, "top_node1_"+user+"_stmts_tracked").rows {
		ms := func(k string) float64 { return *kF64(t, m[k]) / 1000 }
		top.Rows = append(top.Rows, facts.Statement{QueryID: kI64(t, m["queryid"]), Username: str("system"), Datname: str("test"), Calls: *kI64(t, m["calls"]),
			TotalExecS: ms("total_exec_time"), MeanExecS: ms("mean_exec_time"), MaxExecS: ms("max_exec_time"), Rows: *kI64(t, m["rows"]),
			SharedBlksHit: *kI64(t, m["shared_blks_hit"]), SharedBlksRead: *kI64(t, m["shared_blks_read"]), TempBlksWritten: *kI64(t, m["temp_blks_written"]), Query: m["query"]})
	}
	return top
}

func TestTopText(t *testing.T) {
	for _, x := range []struct {
		golden, user string
		c            facts.Context
		verdict      rule.Verdict
	}{
		{"top_tracked", "sys", v02Context("primary", "system", "local"), rule.VerdictOK},
		{"top_tracked_ro", "ro", v02Context("primary", "kbdiag_ro", "remote"), rule.VerdictUNKNOWN},
	} {
		t.Run(x.golden, func(t *testing.T) {
			rep := Top(x.c, topFacts(t, x.user), TopOptions{Limit: 20, By: "time"})
			assertGolden(t, x.golden, rep)
			if rep.Verdict != x.verdict {
				t.Errorf("verdict = %s", rep.Verdict)
			}
		})
	}
	t.Run("top_none", func(t *testing.T) {
		rep := Top(v02Context("primary", "system", "local"), facts.SQLTop{Status: facts.StatusSkipped,
			Reason: "sys_stat_statements.track=none: statements are not being collected; set it to top or all"}, TopOptions{Limit: 20, By: "time"})
		assertGolden(t, "top_none", rep)
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Errorf("verdict = %s", rep.Verdict)
		}
	})
}

// Each --by order, --limit, a long and hostile statement, times past a
// minute, and nothing recorded yet.
func TestTopTextEdges(t *testing.T) {
	c := v02Context("primary", "system", "local")
	top := topFacts(t, "sys")
	top.Rows = append(top.Rows, facts.Statement{Calls: 1_000_000, TotalExecS: 3725.5, MeanExecS: 0.0037, MaxExecS: 12, Rows: 1_000_000, SharedBlksRead: 9_000_000,
		Username: str("app"), Datname: str("prod\x1b[2J"), Query: str("select *\n  from   big‮ where id = $1")})
	for _, by := range []string{"mean", "calls", "io", "temp"} {
		t.Run(by, func(t *testing.T) {
			assertGolden(t, "top_by_"+by, Top(c, top, TopOptions{Limit: 3, By: by}))
		})
	}
	top.Track = "all"
	assertGolden(t, "top_track_all", Top(c, top, TopOptions{Limit: 2, By: "time"}))
	rep := Top(c, facts.SQLTop{Status: facts.StatusOK, Track: "top"}, TopOptions{Limit: 20, By: "time"})
	if rep.Verdict != rule.VerdictOK {
		t.Errorf("empty: %s", rep.Verdict)
	}

	// Scoped top renders filter inside [STATEMENTS], wraps <= 80 cols, and propagates flags to [NEXT].
	t.Setenv("COLUMNS", "80")
	scoped := Top(c, top, TopOptions{Limit: 2, By: "io", SQLDB: "test", SQLUser: "system"})
	var sb strings.Builder
	if err := scoped.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	norm := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{"scope filter: sql_db=test sql_user=system", "--sql-db='test' --sql-user='system'"} {
		if !strings.Contains(norm, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Fatalf("top line exceeds 80 cols (%d): %q", len(line), line)
		}
	}
}

func TestTopTrackNoneScoped(t *testing.T) {
	c := v02Context("primary", "system", "local")
	qid := int64(101)
	shopRow := facts.Statement{
		QueryID:    &qid,
		Username:   str("kbdiag_lab_order"),
		Datname:    str("kbdiag_lab_shop"),
		Calls:      5,
		TotalExecS: 0.25,
		MeanExecS:  0.05,
		MaxExecS:   0.1,
		Rows:       10,
		Query:      str("select 1"),
	}

	t.Run("track=none empty after pre-filter returns UNKNOWN skipped", func(t *testing.T) {
		// Simulates cmd/kbdiag/main.go filtering rows to empty after probe.SQLTop saw rows in another DB.
		rep := Top(c, facts.SQLTop{Status: facts.StatusOK, Track: "none", Rows: nil}, TopOptions{
			Limit: 20, By: "time", SQLDB: "kbdiag_lab_crm",
		})
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("verdict = %s, want UNKNOWN", rep.Verdict)
		}
		p := rep.Data[facts.SQLTopID]
		if p.Status != facts.StatusSkipped || !strings.Contains(orEmpty(p.Reason), "track=none") {
			t.Fatalf("probe status=%s reason=%q, want skipped with track=none", p.Status, orEmpty(p.Reason))
		}
		var sb strings.Builder
		if err := rep.WriteText(&sb); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sb.String(), "skipped: sys_stat_statements.track=none") {
			t.Fatalf("text output missing skipped reason:\n%s", sb.String())
		}
	})

	t.Run("track=none unfiltered input scoped inside scenario.Top returns UNKNOWN skipped", func(t *testing.T) {
		rep := Top(c, facts.SQLTop{Status: facts.StatusOK, Track: "none", Rows: []facts.Statement{shopRow}}, TopOptions{
			Limit: 20, By: "time", SQLDB: "kbdiag_lab_crm",
		})
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Fatalf("verdict = %s, want UNKNOWN", rep.Verdict)
		}
		p := rep.Data[facts.SQLTopID]
		if p.Status != facts.StatusSkipped || len(p.Rows) != 0 {
			t.Fatalf("probe status=%s rows=%d, want skipped and 0 rows", p.Status, len(p.Rows))
		}
	})

	t.Run("track=none with matching scoped row stays OK", func(t *testing.T) {
		rep := Top(c, facts.SQLTop{Status: facts.StatusOK, Track: "none", Rows: []facts.Statement{shopRow}}, TopOptions{
			Limit: 20, By: "time", SQLDB: "kbdiag_lab_shop", SQLUser: "kbdiag_lab_order",
		})
		if rep.Verdict != rule.VerdictOK {
			t.Fatalf("verdict = %s, want OK", rep.Verdict)
		}
		if len(rep.Data[facts.SQLTopID].Rows) != 1 {
			t.Fatalf("rows = %d, want 1", len(rep.Data[facts.SQLTopID].Rows))
		}
	})

	t.Run("track=top empty after scope filter stays OK", func(t *testing.T) {
		rep := Top(c, facts.SQLTop{Status: facts.StatusOK, Track: "top", Rows: []facts.Statement{shopRow}}, TopOptions{
			Limit: 20, By: "time", SQLDB: "kbdiag_lab_crm",
		})
		if rep.Verdict != rule.VerdictOK {
			t.Fatalf("verdict = %s, want OK", rep.Verdict)
		}
		if rep.Data[facts.SQLTopID].Status != facts.StatusOK || len(rep.Data[facts.SQLTopID].Rows) != 0 {
			t.Fatalf("probe status=%s rows=%d, want ok and 0 rows", rep.Data[facts.SQLTopID].Status, len(rep.Data[facts.SQLTopID].Rows))
		}
	})
}

func TestTopWidthsAndFilteredShare(t *testing.T) {
	rows := []facts.Statement{
		{QueryID: i64(-9223372036854775808), Datname: str("app"), TotalExecS: 3, Calls: 2, Rows: 17, SharedBlksHit: 9, SharedBlksRead: 1, Query: str("select '甲  乙'\x1b" + strings.Repeat("中", 100))},
		{Datname: str("app"), TotalExecS: 1}, {Datname: str("other"), TotalExecS: 100},
	}
	r := Top(facts.Context{}, facts.SQLTop{Status: facts.StatusOK, Rows: rows}, TopOptions{By: "time", Limit: 1, SQLDB: "app"})
	for _, width := range []int{40, 60, 80, 100, 120, 160} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		text := adversarialText(t, r)
		for _, want := range []string{"sql top OK", "-9223372036854775808", "75.0%", "90.0%", "rows=17", "甲  乙", `\x1b`, "--sql-db='app'"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %s: %s", want, text)
			}
		}
		if strings.Contains(text, "--sql-user=") || strings.Contains(text, "\x1b") {
			t.Fatal(text)
		}
		for _, line := range strings.Split(text, "\n") {
			if textWidth(line) > width {
				t.Fatal(width, line)
			}
		}
	}
}
