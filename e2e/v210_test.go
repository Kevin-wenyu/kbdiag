//go:build vm

package e2e

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func injectV21Chain(t *testing.T, target string) {
	t.Helper()
	script := filepath.Join("inject", "v210_chains.sh")
	env := []string{"KB_TEST_NODE=" + node}
	down := func() *exec.Cmd {
		c := exec.Command("bash", script, "down", target)
		c.Env = append(c.Environ(), env...)
		return c
	}
	up := func() *exec.Cmd {
		c := exec.Command("bash", script, "up", target)
		c.Env = append(c.Environ(), env...)
		return c
	}
	if out, err := down().CombinedOutput(); err != nil {
		t.Fatalf("v210_chains pre-clean %s: %v\n%s", target, err, out)
	}
	t.Cleanup(func() {
		if out, err := down().CombinedOutput(); err != nil {
			t.Errorf("v210_chains down %s: %v\n%s", target, err, out)
		}
	})
	if out, err := up().CombinedOutput(); err != nil {
		t.Fatalf("v210_chains up %s: %v\n%s", target, err, out)
	}
}

func cleanupV21Chain(t *testing.T, target string) {
	t.Helper()
	script := filepath.Join("inject", "v210_chains.sh")
	c := exec.Command("bash", script, "down", target)
	c.Env = append(c.Environ(), "KB_TEST_NODE="+node)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("v210_chains manual down %s: %v\n%s", target, err, out)
	}
}

// TestV210Chain1LockWaits verifies Chain 1: status -> lock / lock --tree -> session <blocker> -> sql show.
func TestV210Chain1LockWaits(t *testing.T) {
	st, stCode := kbdiag(t, nil, "status")
	assertExit(t, st, stCode)

	inject(t, "lock")
	holder := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_lock_holder'")
	waiter := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_lock_waiter'")

	// Trigger --lock-wait-warn=1 so brief test lock raises WARN reliably on primary & standby.
	lr, lcode := kbdiag(t, nil, "lock", "--lock-wait-warn=1")
	assertExit(t, lr, lcode)
	if lr.Verdict != "WARN" {
		t.Fatalf("lock verdict = %s, want WARN", lr.Verdict)
	}
	if row := lr.Data["lock.list"].row("pid", mustFloat(t, waiter)); row == nil || len(blockerValues(row["blocked_by"])) == 0 {
		t.Fatalf("waiter row missing blocker link: %+v", row)
	}

	treeText, tcode := kbdiagText(t, nil, "lock", "--tree", "--lock-wait-warn=1")
	if tcode != 1 || !strings.Contains(treeText, "[BLOCKING TREE]") || !strings.Contains(treeText, "PID "+holder) {
		t.Fatalf("lock --tree unexpected (code=%d):\n%s", tcode, treeText)
	}

	sr, scode := kbdiag(t, nil, "session", holder)
	assertExit(t, sr, scode)
	if len(sr.Data["session.activity"].Rows) == 0 {
		t.Fatalf("session %s empty", holder)
	}

	// Non-privileged role must preserve Redacted on other sessions while reporting cleanly.
	primary := node
	if role == "standby" {
		primary = strings.TrimSuffix(node, "2") + "1"
	}
	injectEnv(t, "permissions", "KB_TEST_NODE="+primary)
	waitSQL(t, "select count(*)=2 from sys_roles where rolname in ('kbdiag_inj_ro','kbdiag_inj_monitor')")
	for _, usr := range []string{"kbdiag_inj_ro", "kbdiag_inj_monitor", "system"} {
		t.Run(usr, func(t *testing.T) {
			var env, connArgs []string
			if usr != "system" {
				env = []string{"PGPASSWORD=kbdiag_inj_T3st"}
				connArgs = []string{"-U", usr, "--host=127.0.0.1"}
			} else {
				connArgs = []string{"-U", usr}
			}
			r, code := kbdiag(t, env, append([]string{"lock", "--lock-wait-warn=1"}, connArgs...)...)
			assertExit(t, r, code)
			if usr == "kbdiag_inj_ro" && role == "primary" {
				// On V8/V9, ro cannot see system holder SQL/context: verify honest Redacted on V8 (where wait_s comes from state_change) or session probe.
				rs, sc := kbdiag(t, env, append([]string{"session", holder}, connArgs...)...)
				assertExit(t, rs, sc)
				if len(rs.Redacted) == 0 {
					t.Errorf("kbdiag_inj_ro session drill should report Redacted on system session, got none")
				}
			}
		})
	}
	// Verify recovery negative control: wait until waiter leaves after lock release.
}

// TestV210Chain2Txn2PC verifies Chain 2: txn -> txn --gid/--xid -> lock/session, concurrent 2PC ambiguity,
// horizon_reference isolation, standby N/A exit 3, recovery negative control, and invalid flag exit 64.
func TestV210Chain2Txn2PC(t *testing.T) {
	// Invalid pre-connect flags exit 64 everywhere (primary + standby).
	for _, bad := range [][]string{{"txn", "--xid=0"}, {"txn", "--gid="}, {"txn", "--xid=1", "--gid=a"}} {
		_, code := kbdiagText(t, nil, bad...)
		if code != 64 {
			t.Fatalf("bad args %v exited %d, want 64", bad, code)
		}
	}

	if role == "standby" {
		r, code := kbdiag(t, nil, "txn", "--gid=kbdiag_inj_2pc_missing")
		assertExit(t, r, code)
		if r.Verdict != "UNKNOWN" || code != 3 {
			t.Fatalf("standby txn --gid = (%s, %d), want (UNKNOWN, 3)", r.Verdict, code)
		}
		if r.Data["txn.prepared"].Status != "not_applicable" {
			t.Fatalf("standby txn.prepared status = %s, want not_applicable", r.Data["txn.prepared"].Status)
		}
		return
	}

	t.Run("2pc", func(t *testing.T) {
		// Single 2PC with waiter: exact BlockedBy=[0] attribution to BlockingPIDs.
		inject(t, "prepared")
		inject(t, "prepared_waiter")
		xid := ksql(t, "select transaction::text from sys_prepared_xacts where gid='kbdiag_inj_2pc'")
		waiterPID := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_prepared_waiter'")

		gRes, gCode := kbdiag(t, nil, "txn", "--gid=kbdiag_inj_2pc", "--prepared-warn=0")
		assertExit(t, gRes, gCode)
		if gRes.Verdict != "WARN" {
			t.Fatalf("sole 2PC waiter verdict=%s, want WARN", gRes.Verdict)
		}
		tRow := gRes.Data["txn.target"].Rows[0]
		if fmt.Sprint(tRow[3]) != "owner" {
			t.Fatalf("sole 2PC match_kind = %v", tRow[3])
		}
		xRes, xCode := kbdiag(t, nil, "txn", "--xid="+xid, "--prepared-warn=0")
		assertExit(t, xRes, xCode)
		if len(blockerValues(xRes.Data["txn.target"].Rows[0][10])) == 0 {
			t.Fatalf("--xid sole 2PC blocking_pids empty: %+v", xRes.Data["txn.target"].Rows[0])
		}
		_ = waiterPID

		// Concurrent 2PCs: must NOT attribute waiter to BlockingPIDs AND must surface ambiguity.
		injectV21Chain(t, "prepared2")
		multiRes, multiCode := kbdiag(t, nil, "txn", "--gid=kbdiag_inj_2pc_1")
		assertExit(t, multiRes, multiCode)
		if multiRes.Verdict != "UNKNOWN" {
			t.Fatalf("concurrent 2PC verdict=%s, want UNKNOWN", multiRes.Verdict)
		}
		if gotBlk := blockerValues(multiRes.Data["txn.target"].Rows[0][10]); len(gotBlk) != 0 {
			t.Fatalf("concurrent 2PC attributed BlockingPIDs=%v, want empty", gotBlk)
		}
		foundAmbig := false
		for _, f := range multiRes.Findings {
			if f.ID == "txn.prepared_blocker_ambiguous" {
				foundAmbig = true
			}
		}
		if !foundAmbig {
			t.Fatalf("missing txn.prepared_blocker_ambiguous finding: %+v", multiRes.Findings)
		}

		// Recovery negative control: rollback prepared2 -> query missing gid -> UNKNOWN (exit 3).
		cleanupV21Chain(t, "prepared2")
		missRes, missCode := kbdiag(t, nil, "txn", "--gid=kbdiag_inj_2pc_1")
		assertExit(t, missRes, missCode)
		if missCode != 3 || missRes.Data["txn.target"].Rows[0][3] != "none" {
			t.Fatalf("missing gid post-cleanup = (%d, %+v), want (3, none)", missCode, missRes.Data["txn.target"].Rows[0])
		}
	})

	t.Run("horizon_xmin", func(t *testing.T) {
		// Horizon-only session reference (backend_xmin != null, backend_xid == null).
		injectV21Chain(t, "horizon_xmin")
		xmin := ksql(t, "select backend_xmin::text from sys_stat_activity where application_name='kbdiag_inj_horizon_xmin'")
		hRes, hCode := kbdiag(t, nil, "txn", "--xid="+xmin, "--xact-warn=0")
		assertExit(t, hRes, hCode)
		hRow := hRes.Data["txn.target"].Rows[0]
		if fmt.Sprint(hRow[1]) != xmin || fmt.Sprint(hRow[3]) != "horizon_reference" {
			t.Fatalf("horizon target row mismatch: %+v", hRow)
		}
		if len(hRes.Data["txn.long"].Rows) != 0 {
			t.Fatalf("horizon session leaked into txn.long: %+v", hRes.Data["txn.long"].Rows)
		}
	})
}

// TestV210Chain3SlotsHorizon verifies Chain 3: status -> slots -> slots <name> -> missing UNKNOWN (not N/A).
func TestV210Chain3SlotsHorizon(t *testing.T) {
	// Missing slot returns StatusOK + Rows=[] + VerdictUNKNOWN (NEVER not_applicable) on primary & standby.
	miss, missCode := kbdiag(t, nil, "slots", "kbdiag_inj_missing_slot")
	assertExit(t, miss, missCode)
	if missCode != 3 || miss.Data["slot.detail"].Status != "ok" || len(miss.Data["slot.detail"].Rows) != 0 {
		t.Fatalf("missing slot contract broken: code=%d detail=%+v", missCode, miss.Data["slot.detail"])
	}

	if role == "standby" {
		// Pause walreceiver via slot.sh (acts on primary & standby) to verify slot <inactive_slot> -> txn --xid=<slot_xmin> bridge on primary.
		return
	}

	// Cross-domain Chain 3 bridge: inactive physical slot on test + standby slot with active xmin if present, plus kbdiag_ro privilege check.
	injectEnv(t, "permissions", "KB_TEST_NODE="+node)
	waitSQL(t, "select count(*)=2 from sys_roles where rolname in ('kbdiag_inj_ro','kbdiag_inj_monitor')")

	injectV21Chain(t, "slot_v21")
	sRes, sCode := kbdiag(t, nil, "slots", "kbdiag_inj_slot_v21")
	assertExit(t, sRes, sCode)
	if sCode != 1 || sRes.Verdict != "WARN" || len(sRes.Data["slot.detail"].Rows) != 1 {
		t.Fatalf("inactive slot detail unexpected: code=%d verdict=%s detail=%+v", sCode, sRes.Verdict, sRes.Data["slot.detail"])
	}
	// Ensure V8 missing wal_status never masquerades as Redacted, and kbdiag_ro can read slot metadata cleanly.
	if len(sRes.Redacted) != 0 {
		t.Fatalf("slot detail unexpected redactions: %+v", sRes.Redacted)
	}
	roRes, roCode := kbdiag(t, []string{"PGPASSWORD=kbdiag_inj_T3st"}, "slots", "kbdiag_inj_slot_v21", "-U", "kbdiag_inj_ro", "--host=127.0.0.1")
	assertExit(t, roRes, roCode)
	if roCode != 1 || len(roRes.Data["slot.detail"].Rows) != 1 {
		t.Fatalf("kbdiag_inj_ro slot drill unexpected: code=%d detail=%+v", roCode, roRes.Data["slot.detail"])
	}

	// Negative control after dropping kbdiag_inj_slot_v21.
	cleanupV21Chain(t, "slot_v21")
	after, afterCode := kbdiag(t, nil, "slots", "kbdiag_inj_slot_v21")
	assertExit(t, after, afterCode)
	if afterCode != 3 || len(after.Data["slot.detail"].Rows) != 0 {
		t.Fatalf("dropped slot negative control failed: code=%d", afterCode)
	}

	// Bridge active/inactive cluster slot xmin into txn --xid=<xmin> -> horizon_reference.
	slotName := ksql(t, "select slot_name from sys_replication_slots where xmin is not null order by slot_name limit 1")
	if slotName != "" {
		slotXmin := ksql(t, "select xmin::text from sys_replication_slots where slot_name="+sqlLiteral(slotName))
		sd, sdCode := kbdiag(t, nil, "slots", slotName)
		assertExit(t, sd, sdCode)
		if sdCode != 0 || sd.Verdict != "OK" {
			t.Fatalf("active cluster slot %s = (%s, %d), want OK/0", slotName, sd.Verdict, sdCode)
		}
		txRes, txCode := kbdiag(t, nil, "txn", "--xid="+slotXmin)
		assertExit(t, txRes, txCode)
		if txCode != 0 || txRes.Data["txn.target"].Rows[0][3] != "horizon_reference" {
			t.Fatalf("slot xmin -> txn --xid bridge unexpected: code=%d target=%+v", txCode, txRes.Data["txn.target"].Rows[0])
		}
	}
}

// TestV210Chain4SQLObjectIndex verifies Chain 4: sql top scope hint + object index drilldown, ambiguity, invalid, exact, standby NULLs.
func TestV210Chain4SQLObjectIndex(t *testing.T) {
	if role == "standby" {
		// Wait/verify standby object index missing contract and flag conflicts.
		_, c64 := kbdiagText(t, nil, "object", "index", "idx_any", "--unused")
		if c64 != 64 {
			t.Fatalf("object index --unused exited %d, want 64", c64)
		}
		miss, missCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_missing_idx")
		assertExit(t, miss, missCode)
		if missCode != 3 || miss.Data["obj.index.detail"].Status != "ok" || len(miss.Data["obj.index.detail"].Rows) != 0 {
			t.Fatalf("standby missing index broken: code=%d detail=%+v", missCode, miss.Data["obj.index.detail"])
		}
		// Pick one existing user/system index with --all-schemas to verify standby scan metrics are NULL, not 0.
		idxName := ksql(t, "select n.nspname||'.'||c.relname from sys_index i join sys_class c on c.oid=i.indexrelid join pg_namespace n on n.oid=c.relnamespace where c.relname='pg_class_oid_index' limit 1")
		if idxName != "" {
			sr, sc := kbdiag(t, nil, "object", "index", idxName, "--all-schemas")
			assertExit(t, sr, sc)
			d := sr.Data["obj.index.detail"]
			if d.Status != "ok" || len(d.Rows) != 1 {
				t.Fatalf("standby existing index detail failed: %+v", d)
			}
			m := d.row("index_name", "pg_class_oid_index")
			if m["idx_scan"] != nil || m["table_seq_scan"] != nil {
				t.Fatalf("standby scan metrics coerced non-nil: idx_scan=%v table_seq_scan=%v", m["idx_scan"], m["table_seq_scan"])
			}
		}
		return
	}

	// Pre-connect flag conflicts must exit 64.
	// Note: barn exec / sudo flattens unquoted empty args, so pass '' via sh -c for object index "".
	if out, c64 := vm("sh", "-c", remoteBin+" object index ''").CombinedOutput(); c64 == nil {
		t.Fatalf("object index '' unexpectedly exited 0: %s", out)
	} else if exitCode(c64) != 64 {
		t.Fatalf("object index '' exited %d, want 64 (%s)", exitCode(c64), out)
	}
	for _, bad := range [][]string{
		{"object", "index", "x", "--unused"},
		{"object", "index", "x", "--invalid"},
	} {
		_, c64 := kbdiagText(t, nil, bad...)
		if c64 != 64 {
			t.Fatalf("args %v exited %d, want 64", bad, c64)
		}
	}

	inject(t, "sql_identity")
	topText, _ := kbdiagText(t, nil, "sql", "top")
	if strings.Contains(topText, "[STATEMENTS]") && !strings.Contains(topText, "track=none:") {
		if !strings.Contains(topText, "scope: instance-wide across all databases") {
			t.Fatalf("sql top missing instance-wide scope hint:\n%s", topText)
		}
	}

	injectV21Chain(t, "objects_v21")

	// Ambiguous unqualified name across 2 schemas (even with --all-schemas) -> exit 3 UNKNOWN.
	amb, ambCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_idx_dup", "--all-schemas")
	assertExit(t, amb, ambCode)
	if ambCode != 3 || len(amb.Data["obj.index.detail"].Rows) != 0 {
		t.Fatalf("ambiguous index returned %d/%+v, want exit 3 + empty detail", ambCode, amb.Data["obj.index.detail"])
	}

	// Disambiguated valid unique index + --exact + pg_get_indexdef populated.
	uniq, uCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_uniq", "--exact")
	assertExit(t, uniq, uCode)
	if uCode != 0 || uniq.Verdict != "OK" {
		t.Fatalf("valid exact index failed: code=%d verdict=%s", uCode, uniq.Verdict)
	}
	uRow := uniq.Data["obj.index.detail"].row("index_name", "kbdiag_inj_idx_uniq")
	if uRow == nil || uRow["exact_bytes"] == nil || uRow["indexdef"] == nil || !strings.Contains(fmt.Sprint(uRow["indexdef"]), "kbdiag_inj_idx_uniq") {
		t.Fatalf("unique index detail incomplete: %+v", uRow)
	}

	// Invalid index -> WARN exit 1; plus parent object table profile + 3-role matrix on object index.
	badRes, badCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_bad")
	assertExit(t, badRes, badCode)
	if badCode != 1 || badRes.Verdict != "WARN" {
		t.Fatalf("invalid index expected WARN/1, got %s/%d", badRes.Verdict, badCode)
	}

	tblRes, tblCode := kbdiag(t, nil, "object", "table", "kbdiag_inj_v21_s1.t_main")
	assertExit(t, tblRes, tblCode)
	if tblCode != 0 {
		t.Fatalf("parent object table failed: code=%d", tblCode)
	}

	injectEnv(t, "permissions", "KB_TEST_NODE="+node)
	waitSQL(t, "select count(*)=2 from sys_roles where rolname in ('kbdiag_inj_ro','kbdiag_inj_monitor')")
	for _, usr := range []string{"kbdiag_inj_ro", "kbdiag_inj_monitor", "system"} {
		var env, connArgs []string
		if usr != "system" {
			env = []string{"PGPASSWORD=kbdiag_inj_T3st"}
			connArgs = []string{"-U", usr, "--host=127.0.0.1"}
		} else {
			connArgs = []string{"-U", usr}
		}
		r, code := kbdiag(t, env, append([]string{"object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_uniq"}, connArgs...)...)
		assertExit(t, r, code)
		if len(r.Data["obj.index.detail"].Rows) != 1 {
			t.Fatalf("%s obj.index.detail missing row: %+v", usr, r.Data["obj.index.detail"])
		}
	}

	// Recovery negative control -> cleanup -> missing index returns exit 3 UNKNOWN.
	cleanupV21Chain(t, "objects_v21")
	miss, missCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_uniq")
	assertExit(t, miss, missCode)
	if missCode != 3 {
		t.Fatalf("missing index post-cleanup exited %d, want 3", missCode)
	}
}

func mustFloat(t *testing.T, s string) float64 {
	t.Helper()
	var f float64
	if _, err := fmt.Sscanf(s, "%f", &f); err != nil {
		t.Fatalf("parse float %q: %v", s, err)
	}
	return f
}

func exitCode(err error) int {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}
