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

// TestV210Chain1LockWaits verifies Chain 1: status -> lock / lock --tree -> session <blocker> -> sql show,
// idle session decoy exclusion, strict 3-role behavior, and clean recovery after release.
func TestV210Chain1LockWaits(t *testing.T) {
	st, stCode := kbdiag(t, nil, "status")
	assertExit(t, st, stCode)

	t.Run("fault", func(t *testing.T) {
		injectV21Chain(t, "lock_v21")
		injectV21Chain(t, "idle_decoy")
		holder := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_lock_v21_holder'")
		waiter := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_lock_v21_waiter'")
		decoy := ksql(t, "select pid from sys_stat_activity where application_name='kbdiag_inj_idle_decoy'")

		lr, lcode := kbdiag(t, nil, "lock", "--lock-wait-warn=1")
		assertExit(t, lr, lcode)
		if lr.Verdict != "WARN" || lcode != 1 {
			t.Fatalf("lock verdict = (%s, %d), want (WARN, 1)", lr.Verdict, lcode)
		}
		if row := lr.Data["lock.list"].row("pid", mustFloat(t, waiter)); row == nil || len(blockerValues(row["blocked_by"])) == 0 {
			t.Fatalf("waiter row missing blocker link: %+v", row)
		}
		if row := lr.Data["lock.list"].row("pid", mustFloat(t, decoy)); row != nil {
			t.Fatalf("idle decoy leaked into lock.list: %+v", row)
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
		// Connect to sql show via real holder queryid (V9) or tracked holder statement in sys_stat_statements (V8).
		hasActivityQID := ksql(t, "select exists(select 1 from information_schema.columns where table_name='sys_stat_activity' and column_name='queryid')") == "t"
		var chain1QID string
		if hasActivityQID {
			chain1QID = ksql(t, "select coalesce(queryid::text, '') from sys_stat_activity where pid="+holder)
		}
		if chain1QID == "" {
			chain1QID = ksql(t, "select queryid::text from sys_stat_statements where (query like '%kbdiag_inj_lock_v21%' or query like '%pg_advisory_lock%') order by calls desc limit 1")
		}
		if chain1QID == "" {
			t.Fatalf("missing tracked queryid for lock_v21 holder")
		}
		shRes, shCode := kbdiag(t, nil, "sql", "show", "--id="+chain1QID)
		assertExit(t, shRes, shCode)
		if shRes.Data["sql.show"].Status != "ok" || len(shRes.Data["sql.show"].Rows) == 0 {
			t.Fatalf("sql show --id=%s returned empty profile: %+v", chain1QID, shRes.Data["sql.show"])
		}
		if row := shRes.Data["sql.show"].row("queryid_str", chain1QID); row == nil ||
			(!strings.Contains(fmt.Sprint(row["query"]), "kbdiag_inj_lock_v21") && !strings.Contains(fmt.Sprint(row["query"]), "pg_advisory_lock")) {
			t.Fatalf("sql show --id=%s did not return lock_v21 holder SQL: %+v", chain1QID, shRes.Data["sql.show"].Rows)
		}
		if hasActivityQID {
			if shCode != 0 || shRes.Data["sql.show.active"].Status != "ok" {
				t.Fatalf("V9 sql show --id=%s expected OK/0 with active status=ok: code=%d active=%+v", chain1QID, shCode, shRes.Data["sql.show.active"])
			}
		} else {
			if shRes.Data["sql.show.active"].Status != "skipped" {
				t.Fatalf("V8 sql show.active expected skipped capability without sys_stat_activity.queryid, got %+v", shRes.Data["sql.show.active"])
			}
		}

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
				if usr != "kbdiag_inj_ro" {
					if r.Verdict != "WARN" || code != 1 {
						t.Fatalf("%s under active lock got (%s, %d), want (WARN, 1)", usr, r.Verdict, code)
					}
					if len(r.Redacted) > 0 {
						t.Fatalf("%s unexpected redactions: %+v", usr, r.Redacted)
					}
				} else {
					if r.Verdict == "OK" || code == 0 {
						t.Fatalf("kbdiag_inj_ro under lock must not be OK/0: (%s, %d)", r.Verdict, code)
					}
					rs, sc := kbdiag(t, env, append([]string{"session", holder}, connArgs...)...)
					assertExit(t, rs, sc)
					if len(rs.Redacted) == 0 {
						t.Fatalf("kbdiag_inj_ro session drill should report Redacted on system session, got none")
					}
				}
			})
		}
	})

	t.Run("recovered", func(t *testing.T) {
		// Recovery negative control: once lock & idle_decoy cleanup finish, lock --tree must return OK/0.
		if got := ksql(t, "select count(*) from sys_stat_activity where application_name like 'kbdiag_inj_lock_%'"); got != "0" {
			t.Fatalf("stale lock sessions left before recovery check: %s", got)
		}
		recText, recCode := kbdiagText(t, nil, "lock", "--tree", "--lock-wait-warn=1")
		if recCode != 0 || !strings.Contains(recText, "No lock waits observed") || strings.Contains(recText, "[BLOCKING TREE]") {
			t.Fatalf("post-release lock --tree = code=%d, want 0 and empty waits:\n%s", recCode, recText)
		}
		recJSON, recJSONCode := kbdiag(t, nil, "lock", "--tree", "--lock-wait-warn=1")
		assertExit(t, recJSON, recJSONCode)
		if recJSONCode != 0 || recJSON.Verdict != "OK" {
			t.Fatalf("post-release lock JSON = (%s, %d), want (OK, 0)", recJSON.Verdict, recJSONCode)
		}
		for _, row := range recJSON.Data["lock.list"].rowsOf() {
			if row["granted"] == false {
				t.Fatalf("unexpected waiting lock row after release: %+v", row)
			}
		}
	})
}

// TestV210Chain2Txn2PC verifies Chain 2: txn -> txn --gid/--xid -> lock/session, concurrent 2PC ambiguity,
// horizon_reference isolation, standby N/A exit 3, recovery negative control to OK/0, and invalid flag exit 64.
func TestV210Chain2Txn2PC(t *testing.T) {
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

	t.Run("sole_2pc", func(t *testing.T) {
		inject(t, "prepared")
		inject(t, "prepared_waiter")
		xid := ksql(t, "select transaction::text from sys_prepared_xacts where gid='kbdiag_inj_2pc'")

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
		blks := blockerValues(xRes.Data["txn.target"].Rows[0][10])
		if len(blks) == 0 {
			t.Fatalf("--xid sole 2PC blocking_pids empty: %+v", xRes.Data["txn.target"].Rows[0])
		}
		// Jump to lock/session for the attributed blocker waiter PID.
		lr, lc := kbdiag(t, nil, "lock", fmt.Sprint(blks[0]))
		assertExit(t, lr, lc)
	})

	t.Run("concurrent_2pc", func(t *testing.T) {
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
	})

	t.Run("horizon_xmin", func(t *testing.T) {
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

	t.Run("recovered_overview", func(t *testing.T) {
		overview, oCode := kbdiag(t, nil, "txn")
		assertExit(t, overview, oCode)
		if overview.Verdict != "OK" || oCode != 0 {
			t.Fatalf("post-recovery txn overview = (%s, %d), want (OK, 0)", overview.Verdict, oCode)
		}
		missRes, missCode := kbdiag(t, nil, "txn", "--gid=kbdiag_inj_2pc_1")
		assertExit(t, missRes, missCode)
		if missCode != 3 || missRes.Data["txn.target"].Rows[0][3] != "none" {
			t.Fatalf("missing gid post-cleanup = (%d, %+v), want (3, none)", missCode, missRes.Data["txn.target"].Rows[0])
		}
	})
}

// TestV210Chain3SlotsHorizon verifies Chain 3: status -> slots -> slots <name> -> txn --xid=<xmin>,
// capability-vs-redacted honesty, missing slot UNKNOWN (not N/A), and recovery check.
func TestV210Chain3SlotsHorizon(t *testing.T) {
	miss, missCode := kbdiag(t, nil, "slots", "kbdiag_inj_missing_slot")
	assertExit(t, miss, missCode)
	if missCode != 3 || miss.Data["slot.detail"].Status != "ok" || len(miss.Data["slot.detail"].Rows) != 0 {
		t.Fatalf("missing slot contract broken: code=%d detail=%+v", missCode, miss.Data["slot.detail"])
	}

	if role == "standby" {
		return
	}

	injectEnv(t, "permissions", "KB_TEST_NODE="+node)
	waitSQL(t, "select count(*)=2 from sys_roles where rolname in ('kbdiag_inj_ro','kbdiag_inj_monitor')")

	t.Run("inactive_and_recovered", func(t *testing.T) {
		injectV21Chain(t, "slot_v21")
		sRes, sCode := kbdiag(t, nil, "slots", "kbdiag_inj_slot_v21")
		assertExit(t, sRes, sCode)
		if sCode != 1 || sRes.Verdict != "WARN" || len(sRes.Data["slot.detail"].Rows) != 1 {
			t.Fatalf("inactive slot detail unexpected: code=%d verdict=%s detail=%+v", sCode, sRes.Verdict, sRes.Data["slot.detail"])
		}
		if len(sRes.Redacted) != 0 {
			t.Fatalf("slot detail unexpected redactions: %+v", sRes.Redacted)
		}
		roRes, roCode := kbdiag(t, []string{"PGPASSWORD=kbdiag_inj_T3st"}, "slots", "kbdiag_inj_slot_v21", "-U", "kbdiag_inj_ro", "--host=127.0.0.1")
		assertExit(t, roRes, roCode)
		if roCode != 1 || len(roRes.Data["slot.detail"].Rows) != 1 {
			t.Fatalf("kbdiag_inj_ro slot drill unexpected: code=%d detail=%+v", roCode, roRes.Data["slot.detail"])
		}

		cleanupV21Chain(t, "slot_v21")
		after, afterCode := kbdiag(t, nil, "slots", "kbdiag_inj_slot_v21")
		assertExit(t, after, afterCode)
		if afterCode != 3 || len(after.Data["slot.detail"].Rows) != 0 {
			t.Fatalf("dropped slot negative control failed: code=%d", afterCode)
		}

		listRes, listCode := kbdiag(t, nil, "slots")
		assertExit(t, listRes, listCode)
		if row := listRes.Data["slot.list"].row("slot_name", "kbdiag_inj_slot_v21"); row != nil {
			t.Fatalf("dropped test slot still in slot.list: %+v", row)
		}
		if ksql(t, "select count(*) from sys_replication_slots where not active") == "0" && (listCode != 0 || listRes.Verdict != "OK") {
			t.Fatalf("clean cluster slots overview = (%s, %d), want (OK, 0)", listRes.Verdict, listCode)
		}
	})

	// Bridge cluster slot xmin strictly without silent skip into txn --xid=<xmin>.
	// Active standby feedback can advance xmin while the probe runs, so retry only
	// when independent SQL confirms the slot's xmin moved past the queried value.
	slotName := ksql(t, "select slot_name from sys_replication_slots where xmin is not null order by slot_name limit 1")
	if slotName == "" {
		t.Fatal("expected at least one replication slot with non-null xmin for Chain 3 -> txn --xid bridge")
	}
	sd, sdCode := kbdiag(t, nil, "slots", slotName)
	assertExit(t, sd, sdCode)
	if sdCode != 0 || sd.Verdict != "OK" {
		t.Fatalf("active cluster slot %s = (%s, %d), want OK/0", slotName, sd.Verdict, sdCode)
	}
	for attempt := 0; attempt < 3; attempt++ {
		slotXmin := ksql(t, "select xmin::text from sys_replication_slots where slot_name="+sqlLiteral(slotName))
		txRes, txCode := kbdiag(t, nil, "txn", "--xid="+slotXmin)
		assertExit(t, txRes, txCode)
		if txCode == 0 && txRes.Data["txn.target"].Rows[0][3] == "horizon_reference" {
			break
		}
		latestXmin := ksql(t, "select xmin::text from sys_replication_slots where slot_name="+sqlLiteral(slotName))
		if attempt == 2 || latestXmin == slotXmin {
			t.Fatalf("slot xmin -> txn --xid bridge unexpected (slotXmin=%s latest=%s): code=%d target=%+v", slotXmin, latestXmin, txCode, txRes.Data["txn.target"].Rows[0])
		}
	}
}

// TestV210Chain4SQLObjectIndex verifies Chain 4: sql top -> sql show -> object table / object index,
// ambiguity, invalid, exact, standby NULLs, missing index UNKNOWN (3), and flag conflicts (64).
func TestV210Chain4SQLObjectIndex(t *testing.T) {
	if role == "standby" {
		_, c64 := kbdiagText(t, nil, "object", "index", "idx_any", "--unused")
		if c64 != 64 {
			t.Fatalf("object index --unused exited %d, want 64", c64)
		}
		miss, missCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_missing_idx")
		assertExit(t, miss, missCode)
		if missCode != 3 || miss.Data["obj.index.detail"].Status != "ok" || len(miss.Data["obj.index.detail"].Rows) != 0 {
			t.Fatalf("standby missing index broken: code=%d detail=%+v", missCode, miss.Data["obj.index.detail"])
		}
		idxName := ksql(t, "select n.nspname||'.'||c.relname from sys_index i join sys_class c on c.oid=i.indexrelid join pg_namespace n on n.oid=c.relnamespace where n.nspname in ('pg_catalog','sys_catalog') and i.indisvalid and i.indisready and i.indislive order by c.oid limit 1")
		if idxName == "" || !strings.Contains(idxName, ".") {
			t.Fatalf("missing valid catalog index on standby: %q", idxName)
		}
		shortName := strings.SplitN(idxName, ".", 2)[1]
		sr, sc := kbdiag(t, nil, "object", "index", idxName, "--all-schemas")
		assertExit(t, sr, sc)
		d := sr.Data["obj.index.detail"]
		if d.Status != "ok" || len(d.Rows) != 1 {
			t.Fatalf("standby existing index detail failed: %+v", d)
		}
		m := d.row("index_name", shortName)
		if m == nil || m["idx_scan"] != nil || m["table_seq_scan"] != nil {
			t.Fatalf("standby scan metrics missing or coerced non-nil: %+v", m)
		}
		return
	}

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
	injectV21Chain(t, "objects_v21")

	// sql top must return OK/0, show instance-wide scope hint, and carry the fixture table query -> sql show.
	topText, topTextCode := kbdiagText(t, nil, "sql", "top")
	if topTextCode != 0 || !strings.Contains(topText, "scope: instance-wide across all databases") {
		t.Fatalf("sql top text code=%d missing scope hint:\n%s", topTextCode, topText)
	}
	topJSON, topJSONCode := kbdiag(t, nil, "sql", "top", "--limit=0")
	assertExit(t, topJSON, topJSONCode)
	if topJSONCode != 0 {
		t.Fatalf("sql top JSON exited %d, want 0", topJSONCode)
	}
	seenTopRow := false
	for _, row := range topJSON.Data["sql.top"].rowsOf() {
		if strings.Contains(fmt.Sprint(row["query"]), "kbdiag_inj_v21_s1.t_main") {
			seenTopRow = true
			break
		}
	}
	if !seenTopRow {
		t.Fatalf("sql.top missing tracked query referencing kbdiag_inj_v21_s1.t_main")
	}
	targetQID := ksql(t, "select queryid::text from sys_stat_statements where query like '%kbdiag_inj_v21_s1.t_main%' order by calls desc limit 1")
	if targetQID == "" {
		t.Fatalf("missing queryid for kbdiag_inj_v21_s1.t_main in sys_stat_statements")
	}
	showRes, showCode := kbdiag(t, nil, "sql", "show", "--id="+targetQID)
	assertExit(t, showRes, showCode)
	if len(showRes.Data["sql.show"].Rows) == 0 {
		t.Fatalf("sql show --id=%s returned empty profile", targetQID)
	}

	// Ambiguous unqualified index name across 2 schemas (even with --all-schemas) -> exit 3 UNKNOWN.
	amb, ambCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_idx_dup", "--all-schemas")
	assertExit(t, amb, ambCode)
	if ambCode != 3 || len(amb.Data["obj.index.detail"].Rows) != 0 {
		t.Fatalf("ambiguous index returned %d/%+v, want exit 3 + empty detail", ambCode, amb.Data["obj.index.detail"])
	}

	// Parent table + unique valid index (--exact & pg_get_indexdef) + invalid index (WARN/1).
	tblRes, tblCode := kbdiag(t, nil, "object", "table", "kbdiag_inj_v21_s1.t_main")
	assertExit(t, tblRes, tblCode)
	if tblCode != 0 {
		t.Fatalf("parent object table failed: code=%d", tblCode)
	}
	uniq, uCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_uniq", "--exact")
	assertExit(t, uniq, uCode)
	if uCode != 0 || uniq.Verdict != "OK" {
		t.Fatalf("valid exact index failed: code=%d verdict=%s", uCode, uniq.Verdict)
	}
	uRow := uniq.Data["obj.index.detail"].row("index_name", "kbdiag_inj_idx_uniq")
	if uRow == nil || uRow["exact_bytes"] == nil || uRow["indexdef"] == nil || !strings.Contains(fmt.Sprint(uRow["indexdef"]), "kbdiag_inj_idx_uniq") {
		t.Fatalf("unique index detail incomplete: %+v", uRow)
	}
	badRes, badCode := kbdiag(t, nil, "object", "index", "kbdiag_inj_v21_s1.kbdiag_inj_idx_bad")
	assertExit(t, badRes, badCode)
	if badCode != 1 || badRes.Verdict != "WARN" {
		t.Fatalf("invalid index expected WARN/1, got %s/%d", badRes.Verdict, badCode)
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
		if code != 0 || len(r.Data["obj.index.detail"].Rows) != 1 {
			t.Fatalf("%s obj.index.detail unexpected: code=%d detail=%+v", usr, code, r.Data["obj.index.detail"])
		}
	}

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
