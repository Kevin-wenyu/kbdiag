package scenario

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden")

func str(s string) *string   { return &s }
func f64(f float64) *float64 { return &f }
func xid(x uint64) *uint64   { return &x }

// prdFacts reproduces the facts behind the PRD §5.1 sessions example.
func prdFacts() (facts.Context, facts.SessionActivity) {
	c := facts.Context{
		Version: "KingbaseES V008R006C009B0014", Role: "primary", Location: "local", User: "system",
		CollectedAt: time.Date(2026, 9, 23, 21, 40, 5, 0, time.FixedZone("CST", 8*3600)),
	}
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 236201, Usename: str("system"), Datname: str("test"), ApplicationName: str("kbdiag_inj_idle_txn"),
			BackendType: str("client backend"), State: str("idle in transaction"), BackendXID: xid(5855), BackendXmin: xid(5855),
			XactAgeS: f64(1830.4), QueryAgeS: f64(1830.4), StateAgeS: f64(1830.4),
			WaitEventType: str("Client"), WaitEvent: str("ClientRead"), Query: str("select txid_current();")},
		{PID: 236188, Usename: str("system"), Datname: str("test"), ApplicationName: str("ksql"), ClientAddr: str("192.168.105.1"),
			BackendType: str("client backend"), State: str("active"), BackendXmin: xid(5855),
			XactAgeS: f64(0.2), QueryAgeS: f64(0.2), StateAgeS: f64(0.2), Query: str("select * from orders where id = 42")},
	}}
	return c, a
}

var defaults = SessionsOptions{Limit: 50, Thresholds: rule.Defaults}

// prdExample extracts the JSON block under "#### 示例：<name>" in docs/PRD.md.
func prdExample(t *testing.T, name string) any {
	t.Helper()
	b, err := os.ReadFile("../../docs/PRD.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	i := strings.Index(doc, "#### 示例："+name+"\n")
	if i < 0 {
		t.Fatalf("PRD has no example %q", name)
	}
	doc = doc[i:]
	start := strings.Index(doc, "```json\n") + len("```json\n")
	end := start + strings.Index(doc[start:], "```")
	var v any
	if err := json.Unmarshal([]byte(doc[start:end]), &v); err != nil {
		t.Fatalf("PRD example %q: %v", name, err)
	}
	return v
}

// The PRD example is the JSON golden: any drift between contract and code fails here.
func TestSessionsMatchesPRD(t *testing.T) {
	c, a := prdFacts()
	var buf bytes.Buffer
	if err := Sessions(c, a, defaults).WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := prdExample(t, "sessions"); !reflect.DeepEqual(got, want) {
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("JSON differs from PRD §5.1 sessions example\n got: %s\nwant: %s", buf.String(), w)
	}
}

func TestSessionsTextGolden(t *testing.T) {
	c, a := prdFacts()
	assertGolden(t, "sessions", Sessions(c, a, defaults))
}

// sessionsCapture rebuilds a stage-0 capture as sessions facts, at the time
// the appendix A draft was taken.
func sessionsCapture(t *testing.T, name string, at time.Time) (facts.Context, facts.SessionActivity) {
	t.Helper()
	c := loadCapture(t, name)
	ctx := c.context(t)
	if !at.IsZero() {
		ctx.CollectedAt = at
	}
	return ctx, c.sessionActivity(t)
}

func at(h, m, s int) time.Time { return time.Date(2026, 9, 26, h, m, s, 0, cst) }

// The first four goldens are the plan's appendix A drafts, copied by hand.
// Their facts are the stage-0 captures of the same state, taken 15 minutes
// later; the injected rows are set to the values the draft was drawn from.
func TestSessionsText(t *testing.T) {
	lowthr := SessionsOptions{Limit: 50, Thresholds: rule.Thresholds{IdleInTxnWarnS: 1}}
	t.Run("primary injected", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_idletxn_longq_lowthr", at(19, 26, 45))
		for i := range a.Rows {
			switch a.Rows[i].PID {
			case 801150:
				a.Rows[i].PID, a.Rows[i].XactAgeS, a.Rows[i].QueryAgeS, a.Rows[i].StateAgeS = 795860, f64(3.4), f64(2.4), f64(1.4)
			case 801314:
				a.Rows[i].PID, a.Rows[i].XactAgeS, a.Rows[i].QueryAgeS, a.Rows[i].StateAgeS = 795975, f64(0.4), f64(0.4), f64(0.4)
			}
		}
		assertGolden(t, "sessions_primary_injected", Sessions(c, a, lowthr))
	})
	t.Run("primary clean", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_clean", at(19, 26, 39))
		assertGolden(t, "sessions_primary_clean", Sessions(c, a, defaults))
	})
	t.Run("standby", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node2_clean", at(19, 26, 40))
		assertGolden(t, "sessions_standby", Sessions(c, a, defaults))
	})
	t.Run("kbdiag_ro", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_idletxn_longq_ro", at(19, 26, 46))
		rep := Sessions(c, a, defaults)
		if rep.Verdict != rule.VerdictUNKNOWN {
			t.Errorf("verdict = %s", rep.Verdict)
		}
		assertGolden(t, "sessions_ro", rep)
	})

	// Generated from the captures, then read line by line.
	t.Run("--all", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_idletxn_longq_lowthr", time.Time{})
		assertGolden(t, "sessions_all", Sessions(c, a, SessionsOptions{All: true, Limit: 50, Thresholds: rule.Thresholds{IdleInTxnWarnS: 1}}))
	})
	t.Run("--all kbdiag_ro", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_idletxn_longq_ro", time.Time{})
		assertGolden(t, "sessions_all_ro", Sessions(c, a, SessionsOptions{All: true, Limit: 50, Thresholds: rule.Defaults}))
	})
	t.Run("untracked", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_untracked", time.Time{})
		assertGolden(t, "sessions_untracked", Sessions(c, a, defaults))
	})
	t.Run("track_activities off", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_trackoff", time.Time{})
		assertGolden(t, "sessions_trackoff", Sessions(c, a, defaults))
	})
	t.Run("connections used up, limited", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_conn_all", time.Time{})
		assertGolden(t, "sessions_conn", Sessions(c, a, SessionsOptions{All: true, Limit: 5, Thresholds: rule.Defaults}))
	})
	t.Run("lock injection", func(t *testing.T) {
		c, a := sessionsCapture(t, "sessions_node1_lock", time.Time{})
		assertGolden(t, "sessions_lock", Sessions(c, a, defaults))
	})
}

// The list is what --limit trims; the summary and the findings see every row.
func TestSessionsLimit(t *testing.T) {
	c, _ := prdFacts()
	busy := func(pid int32, xact float64) facts.Session {
		return facts.Session{PID: pid, Usename: str("app"), Datname: str("test"), ApplicationName: str("web"),
			BackendType: str("client backend"), State: str("active"), XactAgeS: f64(xact), QueryAgeS: f64(xact), StateAgeS: f64(xact), Query: str("select 1")}
	}
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{busy(1, 30), busy(2, 20), busy(3, 10)}}
	cases := []struct {
		limit int
		shown int
		more  bool
	}{{0, 3, false}, {-1, 3, false}, {3, 3, false}, {2, 2, true}, {1, 1, true}}
	for _, x := range cases {
		var buf bytes.Buffer
		rep := Sessions(c, a, SessionsOptions{Limit: x.limit, Thresholds: rule.Defaults})
		if err := rep.WriteText(&buf); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if !strings.Contains(out, "\n  3      3    0    app   test  web  local\n") {
			t.Errorf("limit %d: the summary must count every session:\n%s", x.limit, out)
		}
		if n := strings.Count(out, "select 1"); n != x.shown {
			t.Errorf("limit %d: %d rows listed, want %d", x.limit, n, x.shown)
		}
		if got := strings.Contains(out, fmt.Sprintf("... %d more rows not shown (use --limit 0 to show all)", 3-x.shown)); got != x.more {
			t.Errorf("limit %d: truncation note = %v:\n%s", x.limit, got, out)
		}
		if !strings.Contains(out, "ACTIVE & IN-TXN SESSIONS (3)\n") {
			t.Errorf("limit %d: header must count every not-idle session:\n%s", x.limit, out)
		}
	}
}

// Edge cases a real instance produces less often than it could.
func TestSessionsTextEdges(t *testing.T) {
	c, _ := prdFacts()
	long := strings.Repeat("select * from orders where customer_id in (select id from customers) ", 3)
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		// multi-byte and wide characters must stay aligned
		{PID: 10, Usename: str("用户"), Datname: str("库"), ApplicationName: str("报表服务"), ClientAddr: str("10.0.0.1"),
			BackendType: str("client backend"), State: str("active"), XactAgeS: f64(7384), QueryAgeS: f64(65), StateAgeS: f64(65),
			WaitEventType: str("IO"), WaitEvent: str("DataFileRead"), Query: str(long)},
		// every nullable column NULL; a negative age from a clock step
		{PID: 11, BackendType: str("client backend"), State: str("idle in transaction (aborted)"), XactAgeS: f64(-2), Query: str("")},
		// control characters in SQL and application name
		{PID: 12, Usename: str("app"), ApplicationName: str("a\x1b[2Jb"), BackendType: str("client backend"), State: str("active"),
			XactAgeS: f64(0), QueryAgeS: f64(0), StateAgeS: f64(0), Query: str("select\n\t1;\x1b[31m")},
		{PID: 13, Usename: str("app"), BackendType: str("client backend"), State: str("idle")},
		// a long, wide application name in both tables
		{PID: 14, Usename: str("app"), ApplicationName: str(strings.Repeat("长应用名", 20)), BackendType: str("client backend"),
			State: str("active"), XactAgeS: f64(59.6), QueryAgeS: f64(0.5), StateAgeS: f64(0.5), Query: str("select 2")},
		// both redaction reasons in one report: two redacted lines
		{PID: 15, Usename: str("other"), Query: str("<insufficient privilege>")},
		{PID: 16, Usename: str("app"), BackendType: str("client backend"), State: str("disabled"), XactAgeS: f64(9), QueryAgeS: f64(9), Query: str("")},
		// a walsender over the socket comes from "local", as a client does
		{PID: 17, Usename: str("rep"), ApplicationName: str("pg_basebackup"), BackendType: str("walsender"), State: str("active")},
	}}
	rep := Sessions(c, a, SessionsOptions{All: true, Limit: 50, Thresholds: rule.Defaults})
	assertGolden(t, "sessions_edges_all", rep)
	assertGolden(t, "sessions_edges", Sessions(c, a, defaults))

	t.Run("no sessions at all", func(t *testing.T) {
		assertGolden(t, "sessions_empty", Sessions(c, facts.SessionActivity{Status: facts.StatusOK}, defaults))
	})
}

// Findings are judged on every row, not only the rows the limit leaves shown.
func TestSessionsLimitDoesNotHideFindings(t *testing.T) {
	c, a := prdFacts()
	a.Rows[0], a.Rows[1] = a.Rows[1], a.Rows[0]
	rep := Sessions(c, a, SessionsOptions{Limit: 1, Thresholds: rule.Defaults})
	p := rep.Data[facts.SessionActivityID]
	if len(p.Rows) != 1 || p.Truncated != 1 {
		t.Errorf("rows=%d truncated=%d", len(p.Rows), p.Truncated)
	}
	if len(rep.Findings) != 1 || rep.Verdict != rule.VerdictWARN {
		t.Errorf("verdict=%s findings=%d", rep.Verdict, len(rep.Findings))
	}
}

func TestSessionsSkipped(t *testing.T) {
	c, _ := prdFacts()
	a := facts.SessionActivity{Status: facts.StatusSkipped, Reason: "track_activities=off"}
	rep := Sessions(c, a, SessionsOptions{All: true, Limit: 50, Thresholds: rule.Defaults})
	p := rep.Data[facts.SessionActivityID]
	if rep.Verdict != rule.VerdictUNKNOWN || p.Status != facts.StatusSkipped || *p.Reason != "track_activities=off" || len(p.Rows) != 0 {
		t.Errorf("verdict=%s probe=%+v", rep.Verdict, p)
	}
}

func TestSessionsPolishFeatures(t *testing.T) {
	c, _ := prdFacts()
	port := int32(54321)
	a := facts.SessionActivity{
		Status: facts.StatusOK,
		Rows: []facts.Session{
			// idle session that is directly blocking pid 20: must still be shown by default
			{PID: 10, Usename: str("app"), Datname: str("test"), ApplicationName: str("order-svc"), ClientAddr: str("10.0.0.1"), ClientPort: &port,
				BackendType: str("client backend"), State: str("idle"), XactAgeS: f64(5), QueryAgeS: f64(5), StateAgeS: f64(5),
				BlockingPIDs: []int32{}, Query: str("select 1")},
			// waiting session blocked by 10, shorter xact but longer query
			{PID: 20, Usename: str("app"), Datname: str("test"), ApplicationName: str("order-svc"), ClientAddr: str("10.0.0.1"), ClientPort: &port,
				BackendType: str("client backend"), State: str("active"), XactAgeS: f64(30), QueryAgeS: f64(120), StateAgeS: f64(30),
				WaitEventType: str("Lock"), WaitEvent: str("relation"), BlockingPIDs: []int32{10}, Query: str("update orders\n\tset x = 1")},
			// masked session belonging to another user
			{PID: 30, Usename: str("other"), Datname: str("test"), Query: str("<insufficient privilege>")},
		},
	}

	// Default compact view sorted by query: pid 20 before pid 10, pid 10 kept because blocking 1, compact SQL collapses \n/\t
	var buf bytes.Buffer
	rep := Sessions(c, a, SessionsOptions{Sort: "query", SQLLen: 80, Thresholds: rule.Defaults})
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"blocking 1", "by 10", "update orders set x = 1", "SORTED BY QUERY AGE", "BLOCKING FOCUS\n", "NEXT\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Index(out, "\n  20 ") > strings.Index(out, "\n  10 ") {
		t.Errorf("expected pid 20 (query 120s) before pid 10 (query 5s):\n%s", out)
	}

	// Identity filter --session-user app must NOT count user "other"'s hidden session
	buf.Reset()
	rep = Sessions(c, a, SessionsOptions{SessionUser: "app", Thresholds: rule.Defaults})
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "MATCHING SESSIONS (user=app) (2)\n") {
		t.Errorf("hidden session of another user leaked into --session-user app header:\n%s", buf.String())
	}

	// --wide shows client:port and application
	buf.Reset()
	rep = Sessions(c, a, SessionsOptions{Wide: true, Thresholds: rule.Defaults})
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "10.0.0.1:54321") || !strings.Contains(buf.String(), "order-svc") {
		t.Errorf("wide view missing client:port or application:\n%s", buf.String())
	}

	// Identity filters (--app) must keep ordinary idle sessions hidden unless --state idle or --all is passed.
	aIdle := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 100, Usename: str("app"), Datname: str("test"), ApplicationName: str("order-svc"), BackendType: str("client backend"), State: str("active"), XactAgeS: f64(3), Query: str("select 1")},
		{PID: 101, Usename: str("app"), Datname: str("test"), ApplicationName: str("order-svc"), BackendType: str("client backend"), State: str("idle"), Query: str("select 0")},
	}}
	buf.Reset()
	_ = Sessions(c, aIdle, SessionsOptions{App: "order-svc", Thresholds: rule.Defaults}).WriteText(&buf)
	if !strings.Contains(buf.String(), "100") || strings.Contains(buf.String(), "101") {
		t.Errorf("--app unexpectedly pulled in idle session:\n%s", buf.String())
	}
	buf.Reset()
	_ = Sessions(c, aIdle, SessionsOptions{App: "order-svc", State: "idle", Thresholds: rule.Defaults}).WriteText(&buf)
	if !strings.Contains(buf.String(), "101") {
		t.Errorf("--app --state idle did not show idle session:\n%s", buf.String())
	}

	// 80-column narrow layout keeps every table and subline within 80 columns and retains APP, even with long names.
	t.Setenv("COLUMNS", "80")
	a80 := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 90740, Usename: str("system"), Datname: str("test"), ApplicationName: str("kbdiag_day2_holder"),
			BackendType: str("client backend"), State: str("idle in transaction"), XactAgeS: f64(2), QueryAgeS: f64(2), StateAgeS: f64(2),
			WaitEventType: str("Client"), WaitEvent: str("ClientRead"), BlockingPIDs: []int32{}, Query: str("UPDATE public.kb_sess_day2 SET val='hold' WHERE id=1;")},
		{PID: 90743, Usename: str("long_user_name_123"), Datname: str("very_long_database_name"), ApplicationName: str("very_long_app_name_12345"),
			BackendType: str("client backend"), State: str("active"), XactAgeS: f64(2), QueryAgeS: f64(2), StateAgeS: f64(2),
			WaitEventType: str("Lock"), WaitEvent: str("transactionid"), BlockingPIDs: []int32{90740}, Query: str("UPDATE public.kb_sess_day2 SET val='wait' WHERE id=1;")},
	}}
	buf.Reset()
	_ = Sessions(c, a80, SessionsOptions{Thresholds: rule.Defaults}).WriteText(&buf)
	for _, line := range strings.Split(buf.String(), "\n") {
		if len(line) > 80 {
			t.Errorf("80-col line overflow (%d): %s", len(line), line)
		}
	}
	if !strings.Contains(buf.String(), "(kbdiag_day2_holder)") || !strings.Contains(buf.String(), "blocking    : 1 direct blocker -> 1 waiting session") {
		t.Errorf("missing narrow app or blocking overview:\n%s", buf.String())
	}

	// Session findings (e.g. idle in transaction (aborted)) must also wrap inside 80 columns.
	aIdleAborted := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 12345, Usename: str("app"), Datname: str("test"), BackendType: str("client backend"),
			State: str("idle in transaction (aborted)"), XactAgeS: f64(450), StateAgeS: f64(450), Query: str("SELECT 1")},
	}}
	buf.Reset()
	_ = Sessions(c, aIdleAborted, SessionsOptions{Thresholds: rule.Defaults}).WriteText(&buf)
	for _, line := range strings.Split(buf.String(), "\n") {
		if len(line) > 80 {
			t.Errorf("session finding exceeds 80 cols (%d): %q", len(line), line)
		}
	}
}

func TestSessionPeerContextNarrow(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	c := facts.Context{Endpoint: "db.example.org:54321", Host: "db.example.org", Port: 54321, User: "reader", Database: "sales"}
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(41001), Granted: true, Locktype: "relation", Relation: str("public.订单"), Mode: "AccessExclusiveLock", User: str("上游"), ClientAddr: str("10.0.0.10"), App: str("结算"), Query: str("select 1")},
		{PID: i32(41002), Locktype: "relation", Relation: str("public.订单"), Mode: "AccessShareLock", WaitS: f64(16), BlockedBy: []int32{41001}, User: str("用户"), ClientAddr: str("2001:db8::abcd"), App: str("报表"), Query: str("select '中文\x1b\u202e'")},
	}}
	for _, tc := range []struct {
		pid  int32
		want []string
	}{
		{41001, []string{"BLOCKING", "41002", "用户@2001:db8::abcd", "报表", "中文\\x1b\\u202e"}},
		{41002, []string{"WAITING FOR", "41001", "上游@10.0.0.10", "结算", "select 1", "-h 'db.example.org' -p 54321 -U 'reader' -d 'sales' session 41001"}},
	} {
		a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: tc.pid, BackendType: str("client backend")}}}
		r, _ := Session(c, a, l, SessionOptions{PID: tc.pid, Thresholds: rule.Defaults})
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "\\\n", " ")), " ")
		requireBatch2(t, out, tc.want...)
		requireBatch2(t, out, "<=16s (est.)", "public.订单", "NEXT")
		if strings.ContainsAny(out, "\x1b\u202e") || strings.Contains(out, "--------") {
			t.Fatal(out)
		}
		if tc.pid == 41002 && len(r.Data[facts.LockListID].Rows) != 1 {
			t.Fatal("peer leaked into JSON")
		}
	}
}

func TestSessionActivitySourceAndBlock(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	s := facts.Session{PID: 1234567, BackendType: str("client backend"), Usename: str("用户"), Datname: str("订单"), ClientAddr: str("2001:db8::feed"), ApplicationName: str("应用"), State: str("active"), WaitEventType: str("IO"), WaitEvent: str("Read"), Query: str("select '账单'")}
	r := Sessions(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{s}}, SessionsOptions{})
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	requireBatch2(t, b.String(), "1234567", "用户@2001:db8::feed/订单", "应用", "账单", "IO:Read=1")
	if strings.Contains(b.String(), "?") || strings.Contains(b.String(), "non-lock waits") {
		t.Fatal(b.String())
	}
}
