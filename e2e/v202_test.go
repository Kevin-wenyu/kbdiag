//go:build vm

package e2e

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sqlLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func assertExit(t *testing.T, r report, code int) {
	t.Helper()
	want, ok := map[string]int{"OK": 0, "WARN": 1, "FAIL": 2, "UNKNOWN": 3}[r.Verdict]
	if !ok || code != want {
		t.Errorf("verdict=%s exit=%d want=%d", r.Verdict, code, want)
	}
}

func waitSQL(t *testing.T, sql string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if ksql(t, sql) == "t" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out: %s", sql)
}

func TestV202LockIdentity(t *testing.T) {
	if role != "primary" {
		t.Skip("database clone fixture requires primary; scale/drill test also runs on standby")
	}
	inject(t, "lock_identity")
	oid := ksqlDB(t, "kbdiag_inj_oid_seed", "select 'kbdiag_inj_local_decoy'::regclass::oid")
	if other := ksqlDB(t, "kbdiag_inj_oid_other", "select 'kbdiag_inj_foreign'::regclass::oid"); other != oid {
		t.Fatalf("fixture OIDs differ: %s/%s", oid, other)
	}
	pid := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_oid_waiter'")
	r, code := kbdiag(t, nil, "lock", pid, "-d", "kbdiag_inj_oid_seed")
	assertExit(t, r, code)
	found := false
	for _, row := range r.Data["lock.list"].rowsOf() {
		if str(row["pid"]) == pid && row["granted"] == false && row["locktype"] == "relation" {
			found = true
			if row["relation"] != "kbdiag_inj_oid_other."+oid {
				t.Errorf("cross-database lock mislabeled: %v", row)
			}
		}
	}
	if !found {
		t.Fatal("foreign waiter absent")
	}
}

func TestV202LockScale(t *testing.T) {
	inject(t, "lock_scale")
	last := ksql(t, "select max(pid) from sys_stat_activity where application_name like 'kbdiag_inj_scale_%' and application_name<>'kbdiag_inj_scale_holder'")
	holder := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_scale_holder'")
	r, code := kbdiag(t, nil, "lock", "--limit=0", "--tree")
	assertExit(t, r, code)
	waiters := 0
	for _, row := range r.Data["lock.list"].rowsOf() {
		if row["granted"] == false {
			waiters++
		}
	}
	if waiters < 55 {
		t.Errorf("only %d waiters collected", waiters)
	}
	// W1: a NULL edge beyond the 50-PID budget is incomplete evidence, never an empty blocker set.
	if len(r.Redacted) == 0 && r.Verdict == "OK" {
		t.Error("edge budget exhaustion falsely OK")
	}
	for _, cmd := range []string{"lock", "session"} {
		t.Run(cmd+" drill beyond edge budget", func(t *testing.T) {
			r, code := kbdiag(t, nil, cmd, last)
			assertExit(t, r, code)
			found := false
			for _, row := range r.Data["lock.list"].rowsOf() {
				if str(row["pid"]) != last || row["granted"] != false {
					continue
				}
				for _, b := range blockerValues(row["blocked_by"]) {
					if str(b) == holder {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("W1: target %s missing holder %s beyond 50-PID budget", last, holder)
			}
		})
	}
	if ksql(t, "select exists(select 1 from information_schema.columns where table_name='sys_locks' and column_name='waitstart')") == "t" {
		gap, err := strconv.ParseFloat(ksql(t, fmt.Sprintf("select extract(epoch from l.waitstart-a.state_change)::float8 from sys_locks l join sys_stat_activity a using(pid) where l.pid=%s and not l.granted", last)), 64)
		if err != nil || gap < 3.5 {
			t.Fatalf("waitstart fixture must differ from state_change by 4s: gap=%v err=%v", gap, err)
		}
		sql := fmt.Sprintf("select extract(epoch from now()-waitstart)::float8 from sys_locks where pid=%s and not granted", last)
		before, _ := strconv.ParseFloat(ksql(t, sql), 64)
		r, _ := kbdiag(t, nil, "lock", last)
		after, _ := strconv.ParseFloat(ksql(t, sql), 64)
		for _, row := range r.Data["lock.list"].rowsOf() {
			if str(row["pid"]) == last && row["granted"] == false {
				got, ok := row["wait_s"].(float64)
				if !ok || got < before-0.2 || got > after+0.2 {
					t.Errorf("V9 waitstart=%v outside [%.2f,%.2f]", row["wait_s"], before, after)
				}
			}
		}
	}
}

func blockerValues(v any) []any { a, _ := v.([]any); return a }

func TestV202CheckFault(t *testing.T) {
	if role != "primary" {
		t.Skip("dedicated administrative role fixture requires primary")
	}
	inject(t, "check_fault")
	// system can use reserved slots while TCP deliberately leaves the disk domain missing.
	r, code := kbdiag(t, []string{"PGPASSWORD=kbdiag_inj_T3st"}, "check", "--host=127.0.0.1", "-U=kbdiag_inj_admin")
	assertExit(t, r, code)
	if r.Verdict != "FAIL" || code != 2 {
		t.Errorf("combined FAIL/missing=%s/%d", r.Verdict, code)
	}
	found := false
	for _, f := range r.Findings {
		if f.ID == "inst.connections" && f.Level == "FAIL" {
			found = true
		}
	}
	if !found {
		t.Error("connection exhaustion fingerprint absent")
	}
	if r.Data["space.disk"].Status != "not_applicable" {
		t.Errorf("TCP disk=%+v", r.Data["space.disk"])
	}
	missing := false
	for _, row := range r.Data["check.domains"].rowsOf() {
		if row["status"] != "ok" {
			missing = true
		}
	}
	if !missing {
		t.Error("FAIL erased missing domains")
	}
}

func TestV202CheckBudget(t *testing.T) {
	start := time.Now()
	out, code := kbdiagText(t, nil, "check", "--json", "--total-timeout=1ns")
	if strings.TrimSpace(out) == "" {
		// A budget exhausted before opening the socket has no instance report.
		if code != 69 && code != 3 {
			t.Errorf("pre-connect budget exit=%d", code)
		}
	} else {
		var r report
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		assertExit(t, r, code)
		if r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("budget exhaustion=%s/%d", r.Verdict, code)
		}
	}
	if time.Since(start) > 10*time.Second {
		t.Error("tiny budget exceeded transport allowance")
	}
	waitSQL(t, "select not exists(select 1 from sys_stat_activity where application_name='kbdiag' and state='active')")
}

func TestV202CheckCancel(t *testing.T) {
	if role != "primary" {
		t.Skip("catalog lock fixture requires primary; budget cleanup runs on both roles")
	}
	env := []string{"KB_TEST_NODE=" + node}
	script := "inject/check_fault.sh"
	t.Cleanup(func() {
		if out, err := injectCmd(script, "cancel-down", env).CombinedOutput(); err != nil {
			t.Errorf("cancel cleanup: %v %s", err, out)
		}
	})
	if out, err := injectCmd(script, "cancel-up", env).CombinedOutput(); err != nil {
		t.Fatalf("cancel fixture: %v %s", err, out)
	}
	t.Run("collection budget", func(t *testing.T) {
		r, code := kbdiag(t, nil, "check", "--total-timeout=200ms")
		assertExit(t, r, code)
		missing := false
		for _, p := range r.Data {
			if p.Status == "skipped" && p.Reason != nil && strings.Contains(*p.Reason, "budget") {
				missing = true
			}
		}
		if code == 0 || !missing {
			t.Errorf("collection budget did not preserve missing coverage: verdict=%s exit=%d", r.Verdict, code)
		}
		waitSQL(t, "select not exists(select 1 from sys_stat_activity where application_name='kbdiag' and state='active')")
	})
	// Poll and signal on the VM to observe the bounded 500ms lock wait reliably.
	c := vm("bash", "-s")
	c.Stdin = strings.NewReader(`
set +e
./kbdiag-e2e check --json --total-timeout=20s >/tmp/kbdiag-e2e-cancel.json 2>/tmp/kbdiag-e2e-cancel.err &
diag_pid=$!
trap 'kill -KILL "$diag_pid" 2>/dev/null || true; rm -f /tmp/kbdiag-e2e-cancel.json /tmp/kbdiag-e2e-cancel.err' EXIT
for i in $(seq 1 100); do
 observed=$(ksql -d test -U system -p 54321 -Atqc "select exists(select 1 from sys_stat_activity where application_name='kbdiag' and state='active' and wait_event_type='Lock')")
 if [ "$observed" = t ]; then
  kill -INT "$diag_pid"
  wait "$diag_pid"; code=$?
  echo "observed_active_lock exit=$code"
  cat /tmp/kbdiag-e2e-cancel.json
  cat /tmp/kbdiag-e2e-cancel.err >&2
  exit 0
 fi
 sleep 0.02
done
cat /tmp/kbdiag-e2e-cancel.err >&2
cat /tmp/kbdiag-e2e-cancel.json >&2
echo "no active diagnostic lock wait observed" >&2
exit 1
`)
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("cancel: %v: %s", err, out)
	}
	parts := strings.SplitN(string(out), "\n", 2)
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "observed_active_lock exit=") {
		t.Fatalf("no cancellation observation: %s", out)
	}
	code, err := strconv.Atoi(strings.TrimPrefix(parts[0], "observed_active_lock exit="))
	if err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal([]byte(parts[1]), &r); err != nil {
		t.Fatalf("cancel did not preserve report: %v: %s", err, out)
	}
	assertExit(t, r, code)
	if code == 0 {
		t.Errorf("cancel falsely OK: %s", out)
	}
	waitSQL(t, "select not exists(select 1 from sys_stat_activity where application_name='kbdiag' and state='active')")
}

func TestV202SQLIdentity(t *testing.T) {
	if role != "primary" {
		t.Skip("statistics workload fixture requires primary")
	}
	inject(t, "sql_identity")
	r, code := kbdiag(t, nil, "sql", "top", "--by=calls", "--limit=0")
	assertExit(t, r, code)
	rows := r.Data["sql.top"].rowsOf()
	if r.Data["sql.top"].Status != "ok" || len(rows) == 0 {
		t.Fatalf("statistics unavailable: %+v", r.Data["sql.top"])
	}
	prev := 1e30
	identities := map[string]bool{}
	for _, row := range rows {
		n := num(t, row["calls"])
		if n > prev {
			t.Error("sql top calls not descending")
		}
		prev = n
		if q, _ := row["query"].(string); strings.Contains(q, "pg_sleep") {
			identities[str(row["datname"])+"/"+str(row["username"])] = true
		}
	}
	for _, db := range []string{"test", "kbdiag_inj_sql_db"} {
		for _, usr := range []string{"system", "kbdiag_inj_sql_user"} {
			if !identities[db+"/"+usr] {
				t.Errorf("missing statistics identity %s/%s", db, usr)
			}
		}
	}
	// Query IDs are signed int64; obtain text independently to avoid float64 precision loss.
	hasID := ksql(t, "select exists(select 1 from information_schema.columns where table_name='sys_stat_activity' and column_name='queryid')") == "t"
	id := ""
	if hasID {
		id = ksql(t, "select queryid::text from sys_stat_activity where application_name='kbdiag_inj_sql_active'")
	}
	if id == "" {
		id = ksql(t, "select queryid::text from sys_stat_statements where query like 'select pg_sleep%' and dbid=(select oid from sys_database where datname='test') and userid=(select oid from sys_roles where rolname='system') order by calls desc limit 1")
	}
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		t.Fatalf("queryid %q: %v", id, err)
	}
	for _, db := range []string{"test", "kbdiag_inj_sql_db"} {
		for _, usr := range []string{"system", "kbdiag_inj_sql_user"} {
			filtered, _ := kbdiag(t, nil, "sql", "top", "--sql-db="+db, "--sql-user="+usr, "--limit=0")
			if len(filtered.Data["sql.top"].Rows) == 0 {
				t.Errorf("empty filtered top %s/%s", db, usr)
			}
			for _, row := range filtered.Data["sql.top"].rowsOf() {
				if row["datname"] != db || row["username"] != usr {
					t.Errorf("top filter leaked %v", row)
				}
			}
		}
	}
	show, code := kbdiag(t, nil, "sql", "show", "--id="+id, "--sql-db=test", "--sql-user=system")
	assertExit(t, show, code)
	if len(show.Data["sql.show"].Rows) == 0 {
		t.Error("top -> show profile absent")
	}
	for _, row := range show.Data["sql.show"].rowsOf() {
		if row["datname"] != "test" || row["username"] != "system" || row["queryid_str"] != id {
			t.Errorf("show identity leaked: %v", row)
		}
	}
	if !hasID {
		if show.Data["sql.show.active"].Status != "skipped" {
			t.Error("missing queryid capability not skipped")
		}
		return
	}
	pid := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_sql_active'")
	found := false
	for _, row := range show.Data["sql.show.active"].rowsOf() {
		if str(row["pid"]) != pid {
			t.Errorf("active identity filter leaked decoy PID: %v", row)
		}
		if str(row["pid"]) == pid && row["queryid_str"] == id {
			found = true
		}
	}
	if !found {
		t.Error("show -> active PID absent")
	}
	session, code := kbdiag(t, nil, "session", pid)
	assertExit(t, session, code)
	if len(session.Data["session.activity"].Rows) == 0 {
		t.Error("active PID drill absent")
	}
}

func TestV202PermissionMatrix(t *testing.T) {
	primary := node
	if role == "standby" {
		primary = strings.TrimSuffix(node, "2") + "1"
	}
	injectEnv(t, "permissions", "KB_TEST_NODE="+primary)
	waitSQL(t, "select count(*)=2 from sys_roles where rolname in ('kbdiag_inj_ro','kbdiag_inj_monitor')")
	injectLock(t)
	for _, usr := range []string{"kbdiag_inj_ro", "kbdiag_inj_monitor", "system"} {
		t.Run(usr, func(t *testing.T) {
			env := []string(nil)
			if usr != "system" {
				env = []string{"PGPASSWORD=kbdiag_inj_T3st"}
			}
			for _, args := range [][]string{{"check"}, {"object"}, {"sql", "show", "--id=0", "--sql-user=system"}} {
				t.Run(strings.Join(args, " "), func(t *testing.T) {
					connArgs := []string{"-U", usr}
					if usr != "system" {
						connArgs = append(connArgs, "--host=127.0.0.1")
					}
					r, code := kbdiag(t, env, append(args, connArgs...)...)
					assertExit(t, r, code)
					if r.Context.User != usr || r.Context.Role != role {
						t.Errorf("matrix identity=%+v", r.Context)
					}
					if args[0] == "check" {
						if usr != "system" && (r.Data["space.disk"].Status != "not_applicable" || r.Data["space.wal"].Status != "not_applicable") {
							t.Error("remote disk inputs must be not_applicable")
						}
						if role == "standby" && r.Data["txn.prepared"].Status != "not_applicable" {
							t.Error("standby 2PC must be not_applicable")
						}
						if usr == "kbdiag_inj_ro" && len(r.Redacted) == 0 {
							t.Error("ordinary check hid permission loss")
						}
						if usr == "kbdiag_inj_ro" && r.Data["archive.ready"].Status != "skipped" {
							t.Errorf("directory privilege loss=%+v", r.Data["archive.ready"])
						}
					}
					if args[0] == "object" && (r.Data["obj.summary"].Status != "ok" || code != 0) {
						t.Errorf("catalog object coverage=%+v code=%d", r.Data["obj.summary"], code)
					}
					if args[0] == "sql" && usr == "kbdiag_inj_ro" {
						if code != 3 || (len(r.Redacted) == 0 && r.Data["sql.show"].Status != "skipped" && r.Data["sql.show.active"].Status != "skipped") {
							t.Errorf("hidden profiles/active SQL falsely clean: redacted=%+v code=%d", r.Redacted, code)
						}
					}
					if usr != "kbdiag_inj_ro" && len(r.Redacted) > 0 {
						t.Errorf("monitor/system unexpected redaction=%+v", r.Redacted)
					}
				})
			}
		})
	}
}
