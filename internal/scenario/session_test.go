package scenario

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func TestSessionReusesPeerActivity(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 7, Usename: str("owner"), Datname: str("db"), State: str("active"), BackendType: str("client backend"), ClientAddr: str("2001:db8::7"), ClientPort: i32(54321), BackendAgeS: f64(3600), QueryID: str("9223372036854775808"), Query: str("select 1;\nselect 2;")},
		{PID: 8, Usename: str("reader"), Datname: str("db"), ApplicationName: str("blocked-app"), Query: str("select\n  " + strings.Repeat("column, ", 30) + "1 from public.t")},
		{PID: 9, Usename: str("writer"), Datname: str("db"), ApplicationName: str("blocking-app"), Query: str("update public.t set id = 1")},
	}}
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(7), Locktype: "relation", Relation: str("public.t"), Mode: "RowExclusiveLock", Granted: true},
		{PID: i32(7), Locktype: "transactionid", Mode: "ShareLock", BlockedBy: []int32{9}, WaitS: f64(1)},
		{PID: i32(8), Locktype: "relation", Relation: str("public.t"), Mode: "AccessExclusiveLock", BlockedBy: []int32{7}, WaitS: f64(1)},
	}}
	rep, found := Session(facts.Context{Role: "primary"}, a, l, SessionOptions{PID: 7, Thresholds: rule.Defaults})
	if !found {
		t.Fatal("PID missing")
	}
	if len(rep.Data[facts.SessionActivityID].Rows) != 1 || rep.Data[facts.SessionActivityID].Rows[0][0] != int32(7) {
		t.Fatal("peer activity leaked into session JSON")
	}
	var out bytes.Buffer
	if err := rep.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, s := range []string{"SESSION 7\n---------", "SQL\n---", "WAITING FOR (1)\n---------------", "BLOCKING (1)\n------------", "HOLDS (1)\n---------", "NEXT\n----", "[2001:db8::7]:54321", "backend     : 1h", "queryid     : 9223372036854775808", "blocked-app", "blocking-app", "reader/db", "  select 1;\n  select 2;", "kbdiag session 9", "kbdiag lock --tree", "kbdiag lock --table 'public.t'"} {
		if !strings.Contains(text, s) {
			t.Errorf("missing %q in:\n%s", s, text)
		}
	}
	for _, width := range []int{40, 80, 160} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		out.Reset()
		_ = rep.WriteText(&out)
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.Contains(line, "blocker_sql") && len(line) > width {
				t.Errorf("summary exceeds width %d: %s", width, line)
			}
		}
	}
}

func TestSessionPeerVisibilityAndEmptySections(t *testing.T) {
	for _, tt := range []struct {
		name  string
		peer  facts.Session
		known bool
		want  []string
	}{
		{"masked", facts.Session{PID: 8, Usename: str("reader"), Datname: str("db"), ApplicationName: str("app"), Query: str("<insufficient privilege>")}, true, []string{"reader/db", "?"}},
		{"untracked", facts.Session{PID: 8, State: str("disabled"), Query: str("stale SQL must not appear")}, true, []string{"-/-", "?"}},
		{"ended", facts.Session{}, false, []string{"?/?", "?"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 7}}}
			if tt.known {
				a.Rows = append(a.Rows, tt.peer)
			}
			l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{PID: i32(8), Locktype: "relation", Mode: "AccessExclusiveLock", BlockedBy: []int32{7}}}}
			rep, _ := Session(facts.Context{}, a, l, SessionOptions{PID: 7, Thresholds: rule.Defaults})
			var out bytes.Buffer
			_ = rep.WriteText(&out)
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Fatalf("peer visibility missing %q:\n%s", w, out.String())
				}
			}
			if strings.Contains(out.String(), "stale SQL") {
				t.Fatalf("peer visibility leaked stale SQL:\n%s", out.String())
			}
			for _, title := range []string{"WAITING FOR (0)", "BLOCKING (0)", "HOLDS (0)", "WAITING FOR (", "HOLDS ("} {
				if strings.Contains(out.String(), title) {
					t.Errorf("unexpected empty section %s", title)
				}
			}
		})
	}
}

func TestSessionTableNextEscapesHostileNames(t *testing.T) {
	for _, rel := range []string{"public.a'b", "public.bad\x1b[2J", "public.bad\x9b"} {
		a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 7}}}
		l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{{PID: i32(7), Locktype: "relation", Relation: str(rel), Mode: "AccessShareLock", Granted: true}}}
		rep, _ := Session(facts.Context{}, a, l, SessionOptions{PID: 7, Thresholds: rule.Defaults})
		var out bytes.Buffer
		_ = rep.WriteText(&out)
		if strings.ContainsAny(out.String(), "\x1b\x9b") {
			t.Fatalf("unsafe terminal data: %q", out.String())
		}
		if rel == "public.a'b" && !strings.Contains(out.String(), "kbdiag lock --table 'public.a'\\''b'") {
			t.Fatalf("bad shell quoting: %s", out.String())
		}
	}
}

func TestSessionIdleInTxnWaitAndNarrowPeer(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 10, Usename: str("system"), Datname: str("test"), ApplicationName: str("kbdiag_day2_holder"),
			BackendType: str("client backend"), State: str("idle in transaction"), StateAgeS: f64(2),
			WaitEventType: str("Client"), WaitEvent: str("ClientRead"), Query: str("update t set x = 1")},
		{PID: 20, Usename: str("system"), Datname: str("test"), ApplicationName: str("kbdiag_day2_waiter"),
			BackendType: str("client backend"), State: str("active"), Query: str("update t set x = 2")},
	}}
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(20), Locktype: "transactionid", Mode: "ShareLock", BlockedBy: []int32{10}, WaitS: f64(2)},
		{PID: i32(10), Locktype: "relation", Relation: str("public.t1"), Mode: "RowExclusiveLock", Granted: true},
		{PID: i32(10), Locktype: "relation", Relation: str("public.t1_idx1"), Mode: "RowExclusiveLock", Granted: true},
		{PID: i32(10), Locktype: "relation", Relation: str("public.t1_idx2"), Mode: "RowExclusiveLock", Granted: true},
	}}
	rep, found := Session(facts.Context{Role: "primary"}, a, l, SessionOptions{PID: 10, Thresholds: rule.Defaults})
	if !found {
		t.Fatal("missing pid")
	}
	var out bytes.Buffer
	_ = rep.WriteText(&out)
	text := out.String()
	for _, want := range []string{"Client:ClientRead  (waiting for client; SQL ended, txn open)", "2s", "transactionid", "ShareLock"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "w...") {
		t.Errorf("truncated waited time in:\n%s", text)
	}
	if strings.Count(text, "kbdiag lock --table") > 1 {
		t.Errorf("uncontested relation locks spammed NEXT:\n%s", text)
	}

	// fastpath function call waiting on Lock must NOT be labeled as waiting for client / SQL ended.
	afp := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
		{PID: 30, Usename: str("app"), Datname: str("db"), BackendType: str("client backend"),
			State: str("fastpath function call"), WaitEventType: str("Lock"), WaitEvent: str("relation"), Query: str("lo_open")},
	}}
	repFP, _ := Session(facts.Context{Role: "primary"}, afp, facts.LockList{Status: facts.StatusOK}, SessionOptions{PID: 30, Thresholds: rule.Defaults})
	out.Reset()
	_ = repFP.WriteText(&out)
	if !strings.Contains(out.String(), "wait        : Lock:relation\n") || strings.Contains(out.String(), "SQL ended") {
		t.Errorf("fastpath wait mislabeled:\n%s", out.String())
	}
}
