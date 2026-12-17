package scenario

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func batch2Body(t *testing.T, rep *report.Report) string {
	t.Helper()
	var b bytes.Buffer
	if err := rep.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	if rep.Command == "locks" {
		return text
	}
	// The shared header/findings are owned by render.go; verify this batch's
	// hierarchy from its first domain section, including server-originated data.
	section := "OVERVIEW\n--------"
	if rep.Command == "txn" {
		section = "HORIZON\n-------"
	}
	start := strings.Index(text, section)
	if start < 0 {
		t.Fatalf("missing domain summary: %s", text)
	}
	return text[start:]
}
func batch2Lock(pid int32, rel, mode string, blockers ...int32) facts.Lock {
	return facts.Lock{PID: i32(pid), Locktype: "relation", Relation: str(rel), Mode: mode, WaitS: f64(30), BlockedBy: blockers}
}
func batch2Locks(t *testing.T, l facts.LockList, o LocksOptions) (*report.Report, string) {
	t.Helper()
	o.Thresholds = rule.Defaults
	r := Locks(facts.Context{}, l, o)
	return r, batch2Body(t, r)
}
func requireBatch2(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("missing %q in:\n%s", p, text)
		}
	}
}
func TestLocksTreeChainDDL(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	holder := batch2Lock(10, "public.t", "AccessShareLock")
	holder.Granted = true
	ddl := batch2Lock(20, "public.t", "AccessExclusiveLock", 10)
	reader := batch2Lock(30, "public.t", "AccessShareLock", 20, 20)
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{reader, holder, ddl}}
	r, text := batch2Locks(t, l, LocksOptions{Tree: true, Limit: 1})
	requireBatch2(t, text, "WARN  DDL queue pileup: PID 20 waiting AccessExclusiveLock on public.t blocks 1 downstream session", "ROOT BLOCKERS", "PID 10", "+- PID 20 [DDL queue predecessor]", "NEXT", "kbdiag session 10", "1 more waiters (--limit 0)")
	if strings.Index(text, "DDL queue pileup") > strings.Index(text, "SUMMARY") || strings.Contains(text, "+- PID 30") {
		t.Fatal(text)
	}
	_, full := batch2Locks(t, l, LocksOptions{Tree: true})
	requireBatch2(t, full, "      +- PID 30", "blocks=2")
	// A presentation flag cannot change any stable operation/probe/finding IDs
	// or discard direct evidence, even if --limit hides a row.
	if r.Command != "locks" || len(r.Findings) != 2 {
		t.Fatalf("contract changed: %+v", r)
	}
	for _, f := range r.Findings {
		if f.ID != "lock.waiting" || f.Evidence[0].ProbeID != "lock.list" {
			t.Fatalf("contract: %+v", f)
		}
		for _, key := range []string{"waiter_pid", "blocker_pids", "relation", "lock_mode", "wait_s"} {
			if _, ok := f.Evidence[0].Fields[key]; !ok {
				t.Errorf("missing evidence %s", key)
			}
		}
	}
}
func TestLocksTreeCycleAndDiamond(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	for _, tc := range []struct {
		name   string
		rows   []facts.Lock
		marker string
	}{
		{"cycle", []facts.Lock{batch2Lock(10, "t", "ShareLock", 20), batch2Lock(20, "t", "ShareLock", 10)}, "[cycle -> PID "},
		{"self", []facts.Lock{batch2Lock(10, "t", "ShareLock", 10)}, "[cycle -> PID "},
		{"diamond", []facts.Lock{batch2Lock(20, "t", "ShareLock", 10), batch2Lock(30, "t", "ShareLock", 10), batch2Lock(40, "t", "ShareLock", 20, 30)}, "(also blocked by PID 30)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, text := batch2Locks(t, facts.LockList{Status: facts.StatusOK, Rows: tc.rows}, LocksOptions{Tree: true})
			requireBatch2(t, text, tc.marker)
			if len(text) > 6000 {
				t.Fatal("unbounded tree")
			}
			if tc.name == "diamond" && (strings.Contains(text, "[cycle -> PID ") || strings.Count(text, "+- PID 40") != 1) {
				t.Fatal("DAG reported as cycle")
			}
		})
	}
}
func TestLocksTreeBudgetAndFilters(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	var rows []facts.Lock
	for pid := int32(2); pid <= 65; pid++ {
		rows = append(rows, batch2Lock(pid, "public.t", "ShareLock", pid-1))
	}
	rows = append(rows, batch2Lock(101, "public.other", "ShareLock", 100))
	l := facts.LockList{Status: facts.StatusOK, Rows: rows}
	_, text := batch2Locks(t, l, LocksOptions{Tree: true})
	if strings.Count(text, "+- PID ") != 65 {
		t.Fatalf("unlimited tree missing nodes: %s", text)
	}
	for _, o := range []LocksOptions{
		{Tree: true, FilterPID: 35},
		{Tree: true, FilterTable: "t"},
		{Tree: true, FilterPID: 35, FilterTable: "public.t"},
	} {
		r, text := batch2Locks(t, l, o)
		chainOnly := text
		if strings.Contains(chainOnly, "PID 101") || strings.Contains(chainOnly, "public.other") {
			t.Errorf("unrelated chain leaked: %s", chainOnly)
		}
		// All 65 waiting requests still participate in judgment.
		if len(r.Findings) != 65 {
			t.Fatalf("filter hid findings: %d", len(r.Findings))
		}
		requireBatch2(t, text, "PID 1  state=")
	}
	_, text = batch2Locks(t, l, LocksOptions{Tree: true, FilterPID: 999})
	requireBatch2(t, text, "No lock waits observed in this selection.")
	_, text = batch2Locks(t, l, LocksOptions{Tree: true, FilterPID: 35, FilterTable: "other"})
	requireBatch2(t, text, "No lock waits observed in this selection.")
}
func TestLocksTreePreparedAndUnknown(t *testing.T) {
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		batch2Lock(1, "public.t", "AccessExclusiveLock", 0, 0),
		{Locktype: "relation", Relation: str("public.t"), Mode: "RowExclusiveLock", Granted: true},
	}}
	_, text := batch2Locks(t, l, LocksOptions{Tree: true, FilterTable: "t"})
	requireBatch2(t, text, "PID 2PC", "kbdiag txn")
	r := Locks(facts.Context{}, facts.LockList{Status: facts.StatusError, Reason: "timeout"}, LocksOptions{Tree: true})
	text = batch2Body(t, r)
	requireBatch2(t, text, "UNKNOWN  locks: error", "timeout")
	if strings.Contains(text, "none observed") {
		t.Fatal("error presented as clean")
	}
}
func TestTxnHorizonSources(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	for _, tc := range []struct {
		name                    string
		backend, prepared, slot uint64
		want                    string
	}{
		{"backend", 80, 90, 100, "backend PID 7 xmin"},
		{"prepared", 100, 80, 90, "2PC pending"},
		{"slot", 100, 90, 80, "slot logical catalog_xmin"},
		{"wide xid", 1<<40 + 100, 1<<40 + 90, 1<<40 + 80, "slot logical catalog_xmin"},
		{"wraparound", 0xfffffff0, 10, 20, "backend PID 7 xmin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{
				{PID: 7, BackendXmin: &tc.backend, State: str("active"), Query: str("select\n 1")},
				{PID: 8, BackendXID: xid(tc.backend + 1), XactAgeS: f64(600), State: str("idle in transaction")},
			}}
			p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "pending", Transaction: tc.prepared}}}
			slots := facts.SlotList{Status: facts.StatusOK, Rows: []facts.Slot{{Name: "logical", CatalogXmin: &tc.slot}}}
			r := Txn(facts.Context{}, a, p, TxnOptions{Limit: 1, Slots: &slots, Thresholds: rule.Defaults})
			text := batch2Body(t, r)
			requireBatch2(t, text, tc.want, "OPEN TRANSACTIONS\n-----------------", "PREPARED TRANSACTIONS\n---------------------", "NEXT\n----", "kbdiag session 7", "kbdiag ha slots")
			if strings.Contains(text, "incomplete") {
				t.Errorf("complete snapshot marked partial: %s", text)
			}
			if r.Command != "txn" || len(r.Data[facts.SlotListID].Rows) != 1 {
				t.Fatalf("slot evidence missing: %+v", r.Data)
			}
		})
	}
}
func TestTxnMissingSlotsIsExplicit(t *testing.T) {
	text := batch2Body(t, Txn(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK}, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{}))
	requireBatch2(t, text, "slot.list not collected", "an older horizon holder may exist")
}

func TestTxnPolishAudit(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []facts.Session
		want int32
	}{
		{"shared xmin with lower PID", []facts.Session{
			{PID: 1, BackendXmin: xid(100), XactAgeS: f64(700), State: str("active")},
			{PID: 90, BackendXID: xid(100), State: str("idle in transaction"), XactAgeS: f64(600)},
			{PID: 2, BackendXmin: xid(100), XactAgeS: f64(490)},
		}, 90},
		{"wraparound", []facts.Session{{PID: 1, BackendXID: xid(10)}, {PID: 90, BackendXID: xid(0xfffffff0)}}, 90},
		{"wide xid", []facts.Session{{PID: 1, BackendXID: xid(1<<40 + 10)}, {PID: 90, BackendXID: xid(1 << 40)}}, 90},
		{"xmin fallback", []facts.Session{{PID: 1, BackendXmin: xid(101)}, {PID: 90, BackendXmin: xid(100)}}, 90},
		{"transaction age fallback", []facts.Session{{PID: 1, XactAgeS: f64(10)}, {PID: 90, XactAgeS: f64(600)}}, 90},
		{"ignore stale untracked age", []facts.Session{{PID: 1, State: str("disabled"), XactAgeS: f64(999)}, {PID: 90, XactAgeS: f64(600)}}, 90},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := facts.SessionActivity{Status: facts.StatusOK, Rows: tc.rows}
			slots := facts.SlotList{Status: facts.StatusOK}
			r := Txn(facts.Context{}, a, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{Limit: 1, Slots: &slots, Thresholds: rule.Defaults})
			var before, after bytes.Buffer
			r.WriteJSON(&before)
			text := batch2Body(t, r)
			r.WriteJSON(&after)
			if !bytes.Equal(before.Bytes(), after.Bytes()) {
				t.Fatal("text mutated JSON")
			}
			next := strings.Split(text, "NEXT\n")[1]
			requireBatch2(t, next, fmt.Sprintf("kbdiag session %d", tc.want))
			openSec := strings.Split(strings.Split(text, "OPEN TRANSACTIONS\n-----------------")[1], "NEXT\n----")[0]
			requireBatch2(t, openSec, fmt.Sprintf("PID %d ", tc.want))
			if tc.name == "shared xmin with lower PID" {
				owner := strings.Index(text, "backend PID 90 xid (transaction owner)")
				snapshot := strings.Index(text, "backend PID 1 xmin (snapshot horizon)")
				if owner < 0 || snapshot < owner {
					t.Fatal(text)
				}
			}
		})
	}

	t.Run("untracked stale row alone emits no session NEXT", func(t *testing.T) {
		a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 1, State: str("disabled"), XactAgeS: f64(999)}}}
		slots := facts.SlotList{Status: facts.StatusOK}
		text := batch2Body(t, Txn(facts.Context{}, a, facts.TxnPrepared{Status: facts.StatusOK}, TxnOptions{Slots: &slots, Thresholds: rule.Defaults}))
		if strings.Contains(text, "kbdiag session 1") {
			t.Fatalf("stale untracked PID recommended in NEXT:\n%s", text)
		}
	})

	t.Run("2PC requires coordinator check and wraps cleanly at 80 and 120 cols", func(t *testing.T) {
		p := facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: "kb_very_long_prepared_gid_for_width_check", Owner: "system", Database: "test_db", Transaction: 90, AgeS: 3600}}}
		a := facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 42, BackendXID: xid(99), State: str("idle in transaction"), XactAgeS: f64(1200)}}}
		slots := facts.SlotList{Status: facts.StatusOK}
		for _, width := range []int{80, 120} {
			t.Setenv("COLUMNS", fmt.Sprint(width))
			r := Txn(facts.Context{Version: "KingbaseES V9", Role: "primary", Location: "local", User: "system", Database: "test_db"}, a, p, TxnOptions{Slots: &slots, Thresholds: rule.Defaults})
			var out bytes.Buffer
			if err := r.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			full := out.String()
			for _, line := range strings.Split(full, "\n") {
				if len(line) > width {
					t.Fatalf("width %d exceeded (%d): %q\n%s", width, len(line), line, full)
				}
			}
			norm := strings.Join(strings.Fields(full), " ")
			requireBatch2(t, norm, "prepared xid owner", "check 2PC coordinator", "before commit/rollback")
			if strings.Contains(full, "ROLLBACK PREPARED 'kb_") {
				t.Fatalf("unsafe direct ROLLBACK PREPARED recipe still emitted:\n%s", full)
			}
		}
		// rule.Txn used by check must also avoid recommending direct ROLLBACK PREPARED SQL.
		rr := rule.Txn(a, p, rule.Defaults)
		for _, f := range rr.Findings {
			if f.ID == "txn.prepared" {
				for _, n := range f.Next {
					if n.SQL != "" || !strings.Contains(n.Note, "coordinator") {
						t.Fatalf("rule.Txn should require coordinator check, got %+v", n)
					}
				}
			}
		}
	})
}
func TestWaitsSeparateCountedOnly(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	rows := []facts.Wait{
		{State: str("active"), WaitEventType: str("Lock"), WaitEvent: str("relation"), Sessions: 2, PIDs: []int32{7, 8}},
		{State: str("idle"), Sessions: 4, PIDs: []int32{10, 11, 12, 13}},
		{WaitEventType: str("Activity"), Sessions: 3, PIDs: []int32{20, 21, 22}},
		{State: str("disabled"), Sessions: 1, PIDs: []int32{30}},
		{Sessions: 2, Masked: 2, PIDs: []int32{40, 41}},
	}
	text := batch2Body(t, Waits(facts.Context{}, facts.WaitSummary{Status: facts.StatusOK, Rows: rows}))
	requireBatch2(t, text, "active/waiting : 2 visible (3 unknown: masked or untracked)", "ACTIVE / WAITING\n----------------", "Lock:relation", "7 8", "COUNTED ONLY\n------------", "4 idle", "3 background", "2 hidden", "1 untracked", "NEXT\n----", "kbdiag session 7", "kbdiag lock --tree")
	active := strings.Split(strings.Split(text, "ACTIVE / WAITING\n----------------")[1], "COUNTED ONLY\n------------")[0]
	if strings.Contains(active, "10") || strings.Contains(active, "20") || strings.Contains(active, "40") {
		t.Errorf("counted-only PIDs leaked: %s", active)
	}
}

func TestWaitsWalsenderAndMaskedHonesty(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	// Walsender idling in Activity is counted separately from generic background.
	text := batch2Body(t, Waits(facts.Context{Role: "primary"}, facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{WaitEventType: str("Activity"), WaitEvent: str("WalSenderMain"), State: str("active"), Sessions: 1, PIDs: []int32{50}, Background: []int32{50}, Walsenders: []int32{50}},
		{WaitEventType: str("Activity"), WaitEvent: str("CheckpointerMain"), Sessions: 2, PIDs: []int32{20, 21}, Background: []int32{20, 21}},
	}}))
	requireBatch2(t, text, "1 walsender (idle/main loop)", "2 background", "No active or waiting sessions observed")

	// Masked sessions must not print "No active or waiting sessions observed".
	masked := batch2Body(t, Waits(facts.Context{Role: "primary"}, facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{
		{Sessions: 4, Masked: 4, PIDs: []int32{1, 2, 3, 4}},
	}}))
	requireBatch2(t, masked, "active/waiting : 0 visible (4 unknown: masked or untracked)", "No visible active or waiting sessions (4 hidden/untracked; state unknown)")
	if strings.Contains(masked, "No active or waiting sessions observed") {
		t.Fatalf("misleading empty message when sessions are masked:\n%s", masked)
	}
}

func TestLocksAuditEnhancements(t *testing.T) {
	t.Run("V9 wait_s not falsely redacted when WaitS present", func(t *testing.T) {
		l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
			{PID: i32(10), Locktype: "relation", Relation: str("public.t"), Mode: "RowExclusiveLock", Granted: true, Masked: true},
			{PID: i32(20), Locktype: "relation", Relation: str("public.t"), Mode: "AccessExclusiveLock", WaitS: f64(12), BlockedBy: []int32{10}, Masked: true},
		}}
		rep := Locks(facts.Context{Role: "primary"}, l, LocksOptions{Thresholds: rule.Defaults})
		if len(rep.Redacted) != 0 {
			t.Fatalf("unexpected redaction when WaitS is known: %+v", rep.Redacted)
		}
		var out bytes.Buffer
		_ = rep.WriteText(&out)
		if strings.Contains(out.String(), "lock.list.wait_s") || !strings.Contains(out.String(), "state=masked") {
			t.Fatalf("bad V9 ro output:\n%s", out.String())
		}
	})

	t.Run("two independent 2PCs stay isolated", func(t *testing.T) {
		gidA, gidB, xidA, xidB := "prep,a", "prep:b;c", "100", "200"
		l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
			{Locktype: "transactionid", Mode: "ExclusiveLock", Granted: true, GID: &gidA, XID: &xidA},
			{Locktype: "transactionid", Mode: "ExclusiveLock", Granted: true, GID: &gidB, XID: &xidB},
			{PID: i32(10), Locktype: "transactionid", Mode: "ShareLock", WaitS: f64(5), BlockedBy: []int32{0}, GID: &gidA, XID: &xidA},
			{PID: i32(20), Locktype: "transactionid", Mode: "ShareLock", WaitS: f64(5), BlockedBy: []int32{0}, GID: &gidB, XID: &xidB},
		}}
		_, focused := batch2Locks(t, l, LocksOptions{FilterPID: 10})
		if !strings.Contains(focused, "PID 10") || strings.Contains(focused, "PID 20") {
			t.Fatalf("independent 2PC leaked across FilterPID:\n%s", focused)
		}
		for _, tree := range []bool{false, true} {
			_, full := batch2Locks(t, l, LocksOptions{Tree: tree})
			if cnt := strings.Count(full, "PID 2PC"); cnt != 2 {
				t.Fatalf("tree=%v expected 2 independent 2PC root holders, got %d:\n%s", tree, cnt, full)
			}
			if !strings.Contains(full, "gid=prep,a") || !strings.Contains(full, "gid=prep:b;c") {
				t.Fatalf("tree=%v missing separate 2PC GIDs:\n%s", tree, full)
			}
			if strings.Contains(full, "(holder details unavailable)") {
				t.Fatalf("tree=%v lost holder details on special-char GID:\n%s", tree, full)
			}
		}
	})

	t.Run("unprobed over 50 budget shows partial, by ?, and JSON null", func(t *testing.T) {
		l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
			{PID: i32(59), Locktype: "relation", Relation: str("public.t"), Mode: "ExclusiveLock", Granted: true, BlockedBy: nil},
			{PID: i32(60), Locktype: "relation", Relation: str("public.t"), Mode: "AccessShareLock", WaitS: f64(5), BlockedBy: nil},
			{PID: i32(61), Locktype: "relation", Relation: str("public.t"), Mode: "AccessShareLock", WaitS: f64(4), BlockedBy: []int32{}},
		}}
		rep, text := batch2Locks(t, l, LocksOptions{})
		requireBatch2(t, text, "1 unprobed", "UNPROBED WAITERS (1)", "PID 60 [blocker unprobed]")
		p := rep.Data[facts.LockListID]
		if p.Reason == nil || !strings.Contains(*p.Reason, "1 waiting rows unprobed") {
			t.Fatalf("missing partial reason on probe: %+v", p.Reason)
		}
		blocked0, ok := p.Rows[0][6].([]int32)
		if len(p.Rows) != 2 || !ok || blocked0 != nil {
			// Verify serialized JSON encodes unprobed waiting row as null vs probed empty [].
			t.Fatalf("unexpected rows[0]: %+v", p.Rows)
		}
		var jb bytes.Buffer
		if err := rep.WriteJSON(&jb); err != nil {
			t.Fatal(err)
		}
		js := jb.String()
		if !strings.Contains(js, "\"blocked_by\"") || !strings.Contains(js, "null\n") || !strings.Contains(js, "[]\n") {
			t.Fatalf("expected JSON null for unprobed waiting row and [] for probed row:\n%s", js)
		}
	})

	t.Run("80-col DDL predecessor, wrapped findings, and focus-preserving NEXT", func(t *testing.T) {
		t.Setenv("COLUMNS", "80")
		holder := batch2Lock(90, "public.kb_lock_very_long_table_name_for_width", "RowShareLock")
		holder.Granted, holder.User, holder.App, holder.Query = true, str("system"), str("holder"), str("SELECT * FROM public.kb_lock_very_long_table_name_for_width FOR UPDATE")
		ddl := batch2Lock(10, "public.kb_lock_very_long_table_name_for_width", "AccessExclusiveLock", 90)
		ddl.User, ddl.App, ddl.Query = str("system"), str("ddl"), str("ALTER TABLE public.kb_lock_very_long_table_name_for_width ADD COLUMN extra int")
		reader := batch2Lock(20, "public.kb_lock_very_long_table_name_for_width", "AccessShareLock", 10)
		root2 := batch2Lock(95, "public.other", "RowExclusiveLock")
		root2.Granted = true
		waiter2 := batch2Lock(96, "public.other", "AccessShareLock", 95)

		l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{reader, ddl, holder, root2, waiter2}}
		for _, o := range []LocksOptions{
			{},
			{Tree: true},
			{FilterPID: 20},
			{FilterTable: "public.kb_lock_very_long_table_name_for_width"},
		} {
			rep := Locks(facts.Context{Version: "KingbaseES V9", Role: "primary", Location: "local", User: "system", Database: "test"}, l, o)
			var out bytes.Buffer
			if err := rep.WriteText(&out); err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(out.String(), "\n") {
				if len(line) > 80 {
					t.Fatalf("mode %+v exceeded 80 cols (%d): %q\n%s", o, len(line), line, out.String())
				}
			}
		}
		_, text := batch2Locks(t, l, LocksOptions{})
		if !strings.Contains(text, "PID 90  state=") || !strings.Contains(text, "PID 10 [DDL queue predecessor]") {
			t.Fatalf("missing role/DDL labels:\n%s", text)
		}
		if strings.Contains(text, "AccessExc...") || !strings.Contains(text, "AccessExclusiveLock") {
			t.Fatalf("mode clipped in 80 cols:\n%s", text)
		}
		if strings.Index(text, "PID 90  state=") > strings.Index(text, "PID 10 [DDL queue predecessor]") {
			t.Fatalf("root holder not prioritized ahead of waiting blocker:\n%s", text)
		}
		next := strings.Split(text, "NEXT\n")[1]
		requireBatch2(t, next, "kbdiag session 90", "kbdiag lock --tree")

		_, focused := batch2Locks(t, l, LocksOptions{FilterTable: "public.kb_lock_very_long_table_name_for_width"})
		fNext := strings.Join(strings.Fields(strings.Split(focused, "NEXT\n")[1]), " ")
		requireBatch2(t, fNext, "kbdiag lock --tree --table 'public.kb_lock_very_long_table_name_for_width'", "kbdiag lock")
		if strings.Contains(focused, "PID 96") {
			t.Fatalf("unrelated chain leaked into table focus:\n%s", focused)
		}
	})
}
func TestBatch2HierarchyASCIIAndAdaptiveWidth(t *testing.T) {
	for _, width := range []int{40, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Setenv("COLUMNS", fmt.Sprint(width))
			long := strings.Repeat("中文\x1b[2J ", 80)
			for _, r := range []*report.Report{
				Locks(facts.Context{}, facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{batch2Lock(2, long, "AccessExclusiveLock", 1)}}, LocksOptions{Tree: true, FilterTable: long}),
				Txn(facts.Context{}, facts.SessionActivity{Status: facts.StatusOK, Rows: []facts.Session{{PID: 1, BackendXmin: xid(10), Query: &long, Usename: &long}}}, facts.TxnPrepared{Status: facts.StatusOK, Rows: []facts.Prepared{{GID: long, Transaction: 9}}}, TxnOptions{}),
				Waits(facts.Context{}, facts.WaitSummary{Status: facts.StatusOK, Rows: []facts.Wait{{State: str("active"), WaitEventType: &long, Sessions: 1, PIDs: []int32{1}}}}),
			} {
				text := batch2Body(t, r)
				if r.Command == "locks" {
					if strings.Contains(text, "\x1b") || !strings.Contains(text, "中文") {
						t.Fatal(text)
					}
				}
				for _, line := range strings.Split(text, "\n") {
					cols := len(line) - 2*strings.Count(line, "中文")
					if cols > width {
						t.Errorf("width %d exceeded: %q", width, line)
					}
					for _, c := range []byte(line) {
						if c < 32 || (c > 126 && r.Command != "locks") {
							t.Errorf("non ASCII/control byte %x in %q", c, line)
							break
						}
					}
				}
			}
		})
	}
}

func TestLockNarrowContext(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	h := batch2Lock(1234567, "archive.987654", "RowExclusiveLock")
	h.Granted = true
	h.User, h.App, h.ClientAddr = str("alice"), str("中文\x1b[2J\u202e"), str("2001:db8::feed")
	h.BackendType, h.State, h.XactAgeS = str("autovacuum worker"), str("idle in transaction"), f64(120)
	w := batch2Lock(2345678, "archive.987654", "AccessExclusiveLock", 1234567)
	w.WaitExact = true
	v := batch2Lock(3456789, "public.订单", "ShareLock", 1234567)
	c := facts.Context{Host: "db.example.org", Port: 54321, Endpoint: "db.example.org:54321", User: "kbdiag_ro", Database: "test"}
	render := func() string {
		r := Locks(c, facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{h, w, v}}, LocksOptions{Thresholds: rule.Defaults})
		var b bytes.Buffer
		if err := r.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "\\\n", " ")), " ")
	}
	out := render()
	requireBatch2(t, out, "1234567", "2345678", "3456789", "archive.987654", "public.订单", "AccessExclusiveLock", "alice@2001:db8::feed", "[autovacuum worker]", "xact=2m", "waited 30s", "waited <=30s (est.)", "中文\\x1b[2J\\u202e", "kbdiag -h 'db.example.org' -p 54321 -U 'kbdiag_ro' lock -d archive")
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Fatal(out)
	}
	h.Masked, h.XactAgeS = true, f64(0)
	out = render()
	if !strings.Contains(out, "state=masked") || strings.Contains(out, "xact=") {
		t.Fatal(out)
	}
}

func TestLocksPreferHighestImpactParent(t *testing.T) {
	t.Setenv("COLUMNS", "")
	first := batch2Lock(80, "public.t", "ExclusiveLock", 10, 20)
	first.Locktype = "tuple"
	second := first
	second.Mode = "ShareLock"
	_, out := batch2Locks(t, facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		first, second, batch2Lock(81, "public.t", "AccessShareLock", 20), batch2Lock(82, "public.t", "ShareLock", 80),
	}}, LocksOptions{})
	requireBatch2(t, out, "3 waiting sessions  4 lock requests", "PID 20  state=?  blocks=3", "ExclusiveLock on tuple public.t (row/txn lock wait)", "ShareLock on tuple", "(also blocked by PID 10)")
	if strings.Count(out, "+- PID 80") != 1 || strings.Count(out, "+- PID 82") != 1 || strings.Index(out, "+- PID 80") > strings.Index(out, "  PID 10  state=") {
		t.Fatal(out)
	}
}

func TestLocksQueueWarningsRequireDownstreamFinding(t *testing.T) {
	t.Setenv("COLUMNS", "")
	ddl := batch2Lock(20, "public.t", "AccessExclusiveLock", 10)
	reader := batch2Lock(30, "public.t", "AccessShareLock", 20)
	prepared := batch2Lock(40, "public.other", "ShareLock", 0)
	ddl.WaitS, reader.WaitS, prepared.WaitS = f64(2), f64(2), f64(2)
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{ddl, reader, prepared}}
	r, out := batch2Locks(t, l, LocksOptions{})
	requireBatch2(t, out, "ROOT BLOCKERS", "PID 2PC", "PID 20 [DDL queue predecessor]")
	if r.Verdict != rule.VerdictOK || strings.Contains(out, "WARN") {
		t.Fatal(out)
	}
	// A warning for the DDL itself does not implicate its readers or another chain.
	l.Rows[0].WaitS = f64(12)
	r, out = batch2Locks(t, l, LocksOptions{})
	if r.Verdict != rule.VerdictWARN || strings.Contains(out, "DDL queue pileup") || strings.Contains(out, "WARN  2PC") {
		t.Fatal(out)
	}
	l.Rows = append(l.Rows, batch2Lock(50, "public.t", "ShareLock", 30), batch2Lock(60, "public.other", "ShareLock", 40))
	_, out = batch2Locks(t, l, LocksOptions{Limit: 1})
	requireBatch2(t, out, "WARN  DDL queue pileup", "WARN  2PC prepared transaction")
}

func TestLocksLimitAndTupleWithoutRelation(t *testing.T) {
	t.Setenv("COLUMNS", "")
	l := facts.LockList{Status: facts.StatusOK, Rows: []facts.Lock{
		{PID: i32(20), Locktype: "tuple", Mode: "ExclusiveLock", WaitS: f64(2), BlockedBy: []int32{10}},
		batch2Lock(30, "public.t", "ShareLock"),
	}}
	_, out := batch2Locks(t, l, LocksOptions{Limit: 1})
	requireBatch2(t, out, "ExclusiveLock on tuple (row/txn lock wait)", "\n\n  ... 1 more waiters (--limit 0)")
	if strings.Contains(out, "UNPROBED WAITERS") {
		t.Fatal(out)
	}
}
