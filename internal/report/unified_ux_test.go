package report

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestUnifiedDomainCoverageAndCleanOutput(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	for _, op := range []string{"status", "wal", "checkpoint", "repl", "slots", "cluster", "params", "license", "ha.summary", "inst.summary", "sessions", "locks", "txn", "top", "sql.show", "obj.summary", "check"} {
		for _, status := range []facts.Status{facts.StatusOK, facts.StatusSkipped, facts.StatusError} {
			t.Run(op+"/"+string(status), func(t *testing.T) {
				r := New(op, facts.Context{Role: "primary", User: "reader", Location: "local", CollectedAt: time.Unix(0, 0)}, rule.Result{Verdict: rule.VerdictOK})
				r.AddProbe("test.probe", status, "coverage unavailable", []string{}, [][]any{}, 0)
				switch op {
				case "check":
					r.SetCheck()
				case "top":
					r.SetTop(facts.SQLTop{Status: status}, "time", 0)
				case "sql.show":
					r.SetSQLShow(facts.SQLShow{Status: status, ActiveStatus: status}, facts.SQLShowOptions{})
				case "params":
					r.SetParams(facts.ParamsChanged{Status: status})
				case "license":
					r.SetLicense(facts.LicenseInfo{Status: status})
				case "inst.summary":
				default:
					r.layout = func(_ *Report, w io.Writer) error { _, err := fmt.Fprintln(w, "\nevidence: observed"); return err }
				}
				var before, after, out bytes.Buffer
				r.WriteJSON(&before)
				if err := r.WriteTextAt(&out, "db:54321"); err != nil {
					t.Fatal(err)
				}
				r.WriteJSON(&after)
				if !bytes.Equal(before.Bytes(), after.Bytes()) {
					t.Fatal("text changed JSON")
				}
				text := out.String()
				prefix := displayCommandLabel(op) + "  OK  ("
				if r.constitution != nil {
					prefix = displayCommandLabel(op) + " OK  "
				}
				if !strings.HasPrefix(text, prefix) {
					t.Fatal(text)
				}
				if strings.Contains(text, "Repeat this command") || strings.Contains(text, "No WARN/FAIL") || strings.Contains(text, "FINDINGS\n--------") {
					t.Fatal(text)
				}
				if status != facts.StatusOK && r.constitution != nil {
					if !strings.Contains(strings.Split(text, "\n\n")[0], "UNKNOWN  test.probe: coverage unavailable") {
						t.Fatal(text)
					}
				} else if status != facts.StatusOK {
					i := strings.Index(text, "COVERAGE\n--------")
					if i < 0 || i > strings.Index(text, "observed") {
						t.Fatal(text)
					}
				}
				for _, line := range strings.Split(strings.Split(text, "\n\n")[0], "\n") {
					if len(line) > 80 {
						t.Fatalf("wide header %q", line)
					}
				}
			})
		}
	}
}

func TestClusterEventsLimitPreservesJSON(t *testing.T) {
	r := New("cluster", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
	e := facts.ClusterEvents{Status: facts.StatusOK}
	for i := 0; i < 8; i++ {
		e.Rows = append(e.Rows, facts.ClusterEvent{Event: fmt.Sprintf("event_%d", i)})
	}
	r.SetCluster(facts.ClusterNodes{Status: facts.StatusOK}, e, facts.InstDownstreams{}, facts.ClusterSyncs{Status: facts.StatusNotApplicable})
	var before, after, limited, all bytes.Buffer
	r.WriteJSON(&before)
	r.WriteText(&limited)
	r.SetClusterEventsLimit(0)
	r.WriteText(&all)
	r.WriteJSON(&after)
	if strings.Contains(limited.String(), "event_5") || !strings.Contains(all.String(), "event_7") {
		t.Fatal(limited.String(), all.String())
	}
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatal("display limit changed JSON")
	}
}

func TestCheckpointRatesAndResetWindow(t *testing.T) {
	at := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	age := 100.0
	for _, window := range []*float64{&age, nil} {
		r := New("checkpoint", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
		r.SetCheckpoint(facts.CheckpointStats{Status: facts.StatusOK, Rows: []facts.BGWriter{{StatsReset: &at, StatsResetAgeS: window, CheckpointsTimed: 100, BuffersCheckpoint: 200}}}, facts.CheckpointLast{}, facts.CheckpointSettings{})
		var out bytes.Buffer
		r.WriteText(&out)
		text := out.String()
		if !strings.Contains(text, "stats_reset=2026-11-30T08:00:00Z") {
			t.Fatal(text)
		}
		if window != nil && (!strings.Contains(text, "1.000 checkpoints/s") || !strings.Contains(text, "2.00 blocks/s")) {
			t.Fatal(text)
		}
		if window == nil && !strings.Contains(text, "rates unavailable") {
			t.Fatal(text)
		}
	}
}

func TestLockBlockerIdentityRedactionAndPreparedGID(t *testing.T) {
	pid := int32(1)
	waiter := int32(2)
	user, app, query, gid := "alice", "batch", "select secret", "prepared-7"
	for _, masked := range []bool{false, true} {
		r := New("locks", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
		r.AddProbe(facts.LockListID, facts.StatusOK, "", facts.LockColumns, [][]any{}, 0)
		r.SetLocksView([]facts.Lock{{PID: &pid, Granted: true, User: &user, App: &app, Query: &query, Masked: masked}, {PID: &waiter, BlockedBy: []int32{1}}}, LocksViewOptions{Tree: true})
		var out bytes.Buffer
		r.WriteText(&out)
		if masked && strings.Contains(out.String(), query) {
			t.Fatal("masked SQL leaked")
		}
		if !masked && (!strings.Contains(out.String(), "alice  app=batch") || !strings.Contains(out.String(), query)) {
			t.Fatal(out.String())
		}
	}
	r := New("locks", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
	r.AddProbe(facts.LockListID, facts.StatusOK, "", facts.LockColumns, [][]any{}, 0)
	r.SetLocks([]facts.Lock{{Granted: true, GID: &gid, Locktype: "transactionid"}, {PID: &waiter, Locktype: "transactionid", BlockedBy: []int32{0}}}, 0)
	var out bytes.Buffer
	r.WriteText(&out)
	if !strings.Contains(out.String(), "gid=prepared-7") {
		t.Fatal(out.String())
	}
}

func TestRedactionsPrecedeEvidenceAndPreserveJSON(t *testing.T) {
	r := New("space", facts.Context{}, rule.Result{Verdict: rule.VerdictUNKNOWN})
	r.AddRedacted([]facts.Redaction{{ProbeID: "space.disk", Field: "path", RowsAffected: 1, Reason: "insufficient privilege"}})
	r.layout = func(_ *Report, w io.Writer) error { _, err := fmt.Fprintln(w, "\nevidence: observed"); return err }
	var out, before, after bytes.Buffer
	r.WriteJSON(&before)
	r.WriteText(&out)
	r.WriteJSON(&after)
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatal("redaction rendering changed JSON")
	}
	if i := strings.Index(out.String(), "REDACTED\n--------"); i < 0 || i > strings.Index(out.String(), "observed") {
		t.Fatal(out.String())
	}
}

func TestParameterByteUnits(t *testing.T) {
	for _, tc := range []struct{ value, unit, want string }{{"32768", "8kB", "256 MB"}, {"80", "kB", "80 kB"}, {"500", "ms", "500 ms"}} {
		value, unit := tc.value, tc.unit
		if got := paramDisplay(facts.Param{Setting: &value, Unit: &unit}); got != tc.want {
			t.Fatalf("%s %s: got %s want %s", value, unit, got, tc.want)
		}
	}
}

func TestNamedParameter(t *testing.T) {
	value, unit := "123", "ms"
	v := paramsView{p: facts.ParamsChanged{Named: true, Status: facts.StatusOK, Rows: []facts.Param{{Name: "lock_timeout", Setting: &value, Unit: &unit, Source: "default", PendingRestart: true}}}}
	var buf bytes.Buffer
	if err := v.write(&buf); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"lock_timeout", "123", "ms", "default", "pending_restart", "true"} {
		if !strings.Contains(buf.String(), s) {
			t.Fatal(buf.String())
		}
	}
}

func TestClientActivity(t *testing.T) {
	var a clientActivity
	lock, timeout, lw := "Lock", "Timeout", "LWLock"
	a.add(nil, 1)
	a.add(&lock, 2)
	a.add(&timeout, 3)
	a.add(&lw, 1)
	if a != (clientActivity{1, 2, 4}) {
		t.Fatal(a)
	}
}

func TestReviewActions(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	c := facts.Context{Host: "kingbase-primary.internal", Endpoint: "kingbase-primary.internal:54321", Port: 54321, User: "monitor", Database: "sales_reporting", SSLMode: "require"}
	r := New("cluster", c, rule.Result{Verdict: rule.VerdictWARN})
	r.layout = func(*Report, io.Writer) error { return nil }
	r.Findings = []Finding{{ID: "inactive", Next: []Next{{Command: "kbdiag status", Note: "inactive"}}}, {ID: "detached", Next: []Next{{Command: "kbdiag status", Note: "detached"}, {Command: "kbdiag ha slots"}}}}
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), " status") != 1 || !strings.Contains(b.String(), " slots") {
		t.Error(b.String())
	}
	b.Reset()
	r = New("space", c, rule.Result{Verdict: rule.VerdictOK})
	r.SetSpace(facts.SpaceDisk{Status: facts.StatusOK})
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), "space OK ") {
		t.Fatal(b.String())
	}
	_, next, _ := strings.Cut(b.String(), "NEXT\n")
	if !strings.Contains(next, "\\\n") || !strings.Contains(next, "object table") || !strings.Contains(next, "sales_reporting") {
		t.Error(b.String())
	}
}
func TestReviewNamedSettings(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	v := "%m  [%p]  "
	p := facts.ParamsChanged{Status: facts.StatusOK, Named: true, Restricted: true, Rows: []facts.Param{{Name: "log_line_prefix", Setting: &v, Source: "default"}}}
	if rule.Params(p).Verdict != rule.VerdictOK {
		t.Error("unrelated settings hid a readable value")
	}
	p.Named = false
	if rule.Params(p).Verdict != rule.VerdictUNKNOWN {
		t.Error("inventory must be incomplete")
	}
	p.Named = true
	p.Rows[0].Source = "configuration file"
	if rule.Params(p).Verdict != rule.VerdictUNKNOWN {
		t.Error("missing file")
	}
	r := New("params", facts.Context{}, rule.Params(p))
	r.SetParams(p)
	r.AddProbe(facts.ParamsChangedID, p.Status, "", facts.ParamColumns, [][]any{p.Rows[0].Row()}, 0)
	var b, j bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteJSON(&j); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), v) || !strings.Contains(j.String(), v) {
		t.Error(b.String())
	}
}

func TestReviewSettingRoundTrip(t *testing.T) {
	if namedSetting(nil, 80) != "-" {
		t.Fatal("missing setting")
	}
	for _, v := range []string{"", "-", strings.Repeat("  中文  \\ \"\t\n", 30) + "  "} {
		var got string
		for _, line := range strings.Split(namedSetting(&v, 80), "\n") {
			piece, err := strconv.Unquote(strings.TrimSpace(line))
			if err != nil || len(line) > 80 {
				t.Fatalf("%q: %v", line, err)
			}
			got += piece
		}
		if got != v {
			t.Fatalf("round trip %q != %q", got, v)
		}
	}
}

func TestReviewNamedSettingAtTerminalWidth(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	value := "reporting, tenant_data, public, staging"
	r := New("params", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
	r.SetParams(facts.ParamsChanged{Status: facts.StatusOK, Named: true, Rows: []facts.Param{{Name: "search_path", Setting: &value, Source: "default"}}})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	var got string
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.Contains(line, "\"") {
			if len(line) > 60 || len(line) < 20 {
				t.Fatal(line)
			}
			s, err := strconv.Unquote(line[20:])
			if err != nil {
				t.Fatal(line)
			}
			got += s
		}
	}
	if got != value {
		t.Fatal(b.String())
	}
}

func TestMaintWrappedIdentifiers(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	r := New("maint.summary", facts.Context{Database: "test"}, rule.Result{Verdict: rule.VerdictOK})
	r.AddProbe("maint.scope", facts.StatusOK, "", []string{"table_database", "table_schemas"}, [][]any{{"test", "客户  数据\x1b, " + strings.Repeat("sales", 12)}}, 0)
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `客户  数据\x1b`) {
		t.Fatal(b.String())
	}
}

func TestMaintSQLWhitespace(t *testing.T) {
	var b bytes.Buffer
	writeRawSQLNext(&b, "  ", `VACUUM "sales"."orders  archive"`, "inspect on the primary after checking the horizon", 32)
	if !strings.Contains(b.String(), "orders  archive") {
		t.Fatal(b.String())
	}
}

type profileWriter struct{ bytes.Buffer }

func (w *profileWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("identity")) {
		return 0, io.ErrClosedPipe
	}
	return w.Buffer.Write(p)
}

func TestSQLShowProfileWriteError(t *testing.T) {
	r := New("sql.show", facts.Context{}, rule.Result{Verdict: rule.VerdictOK})
	r.SetSQLShow(facts.SQLShow{Status: facts.StatusOK, Rows: []facts.SQLProfile{{}}}, facts.SQLShowOptions{})
	if err := RenderSQLShow(&profileWriter{}, r); err != io.ErrClosedPipe {
		t.Fatalf("profile write error: %v", err)
	}
}
