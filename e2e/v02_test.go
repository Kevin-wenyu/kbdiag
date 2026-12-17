//go:build vm

package e2e

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// v0.2 commands (plan 2026-09-27). Written in the cloud session without a
// VM; first run on both nodes in stage 13 (2026-09-28).

var (
	spaceDiskColumns   = []string{"path_kind", "path", "total_bytes", "used_bytes", "avail_bytes"}
	spaceWALColumns    = []string{"files", "bytes", "max_wal_size_bytes", "wal_keep_bytes", "wal_segment_bytes"}
	spaceTblspcColumns = []string{"spcname", "location", "size_bytes"}
	roEnv              = []string{"PGPASSWORD=kbdiag_ro_T3st"}
	roArgs             = []string{"--host", "127.0.0.1", "-U", "kbdiag_ro"}
)

// num reads a JSON number cell.
func num(t *testing.T, v any) float64 {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("not a number: %v", v)
	}
	return f
}

func TestSpace(t *testing.T) {
	r, code := kbdiag(t, nil, "space")
	if r.Verdict != "OK" || code != 0 || len(r.Findings) != 0 {
		t.Errorf("verdict=%s exit=%d findings=%v", r.Verdict, code, r.Findings)
	}
	// WAL: same count and size as ksql, within what a checkpoint may add or recycle
	w := okProbe(t, r, "space.wal", spaceWALColumns).rowsOf()[0]
	want := strings.Split(ksql(t, "select count(*) || ' ' || sum(size) from sys_ls_waldir()"), " ")
	files, _ := strconv.ParseFloat(want[0], 64)
	if d := num(t, w["files"]) - files; d > 2 || d < -2 {
		t.Errorf("wal files = %v, ksql %v", w["files"], files)
	}
	if num(t, w["max_wal_size_bytes"]) != 1024<<20 || num(t, w["wal_keep_bytes"]) != 512*16<<20 {
		t.Errorf("wal settings = %v", w)
	}
	// every tablespace, with a size for system
	ts := okProbe(t, r, "space.tablespaces", spaceTblspcColumns)
	if got := len(ts.Rows); strconv.Itoa(got) != ksql(t, "select count(*) from sys_tablespace") {
		t.Errorf("tablespaces = %d", got)
	}
	for _, row := range ts.rowsOf() {
		if row["size_bytes"] == nil {
			t.Errorf("system cannot see the size of %v", row["spcname"])
		}
	}
	// the socket run reads the disk: data_directory and sys_wal share one filesystem on the lab
	disk := okProbe(t, r, "space.disk", spaceDiskColumns).rowsOf()
	if len(disk) < 2 || disk[0]["path_kind"] != "data_directory" || disk[1]["path_kind"] != "wal" {
		t.Fatalf("disk rows = %v", disk)
	}
	out, _ := kbdiagText(t, nil, "space")
	if !strings.Contains(out, "\ndisk: 1 filesystem\n") || !textRow(out, "data_directory,", "wal") {
		t.Errorf("text does not merge data_directory and wal:\n%s", out)
	}

	t.Run("disk not applicable over TCP", func(t *testing.T) {
		ip := map[string]string{"kes-node1": "192.168.105.10", "kes-node2": "192.168.105.11"}[node]
		if ip == "" {
			t.Skipf("no internal IP known for %s", node)
		}
		r, code := kbdiag(t, roEnv, "space", "--host", ip, "-U", "kbdiag_ro")
		if p := r.Data["space.disk"]; p.Status != "not_applicable" || p.Reason == nil || *p.Reason != "remote connection" {
			t.Errorf("space.disk = %+v", p)
		}
		// the disks were not checked, so space must not say OK
		if r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("verdict=%s exit=%d", r.Verdict, code)
		}
	})
	t.Run("kbdiag_ro", func(t *testing.T) {
		r, code := kbdiag(t, roEnv, append([]string{"space"}, roArgs...)...)
		if p := r.Data["space.wal"]; p.Status != "skipped" || p.Reason == nil || !strings.Contains(*p.Reason, "sys_ls_waldir") {
			t.Errorf("space.wal = %+v", p)
		}
		// TCP cannot establish that this process shares the database filesystem.
		if p := r.Data["space.disk"]; p.Status != "not_applicable" {
			t.Errorf("space.disk over loopback = %+v", p)
		}
		hidden := 0
		for _, row := range okProbe(t, r, "space.tablespaces", spaceTblspcColumns).rowsOf() {
			if row["size_bytes"] == nil {
				hidden++
			}
		}
		if hidden == 0 || len(r.Redacted) != 1 || r.Redacted[0].RowsAffected != hidden {
			t.Errorf("hidden=%d redacted=%+v", hidden, r.Redacted)
		}
		if r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("verdict=%s exit=%d", r.Verdict, code)
		}
	})
}

var clusterSyncColumns = []string{"conf_path", "synchronous", "synchronous_standby_names"}

var (
	freezeDBColumns    = []string{"datname", "datfrozenxid", "xid_age", "datminmxid", "mxid_age", "datallowconn"}
	freezeTableColumns = []string{"relation", "relkind", "relfrozenxid", "xid_age", "relminmxid", "mxid_age", "heap_bytes_est"}
	freezeLimitColumns = []string{"autovacuum_freeze_max_age", "autovacuum_multixact_freeze_max_age", "vacuum_freeze_table_age"}
)

// The lab's ages are a few thousand: only the negative case and the values
// can be checked; WARN and FAIL are L1/L2 only.
func TestFreeze(t *testing.T) {
	r, code := kbdiag(t, nil, "freeze", "--limit", "0")
	if r.Verdict != "OK" || code != 0 || len(r.Findings) != 0 {
		t.Errorf("verdict=%s exit=%d findings=%v", r.Verdict, code, r.Findings)
	}
	okProbe(t, r, "freeze.limits", freezeLimitColumns)
	dbs := okProbe(t, r, "freeze.databases", freezeDBColumns)
	want := ksql(t, "select string_agg(datname || ':' || age(datfrozenxid), ',' order by datname) from sys_database")
	// ages move while the test runs: compare the count only
	if len(dbs.Rows) != len(strings.Split(want, ",")) {
		t.Errorf("databases %v, ksql %q", dbs.Rows, want)
	}
	tables := okProbe(t, r, "freeze.tables", freezeTableColumns)
	// independent of the probe's filter: relfrozenxid 0 reads as age 2147483647
	n := ksql(t, "select count(*) from sys_class where relkind in ('r','m','t') and age(relfrozenxid) < 2147483647")
	if strconv.Itoa(len(tables.Rows)) != n {
		t.Errorf("tables = %d, ksql %s", len(tables.Rows), n)
	}
	for _, row := range tables.rowsOf() {
		if num(t, row["xid_age"]) >= 1<<31-1 {
			t.Errorf("relfrozenxid 0 leaked in: %v", row)
		}
		if !strings.Contains(str(row["relation"]), ".") {
			t.Errorf("relation not qualified: %v", row["relation"])
		}
	}
	if r.Context.Database != "test" {
		t.Errorf("context.database = %q", r.Context.Database)
	}
}

var (
	vacuumTableColumns    = []string{"schemaname", "relname", "n_live_tup", "n_dead_tup", "reltuples", "reloptions", "last_vacuum_age_s", "last_autovacuum_age_s", "vacuum_count", "autovacuum_count"}
	vacuumProgressColumns = []string{"pid", "datname", "relation", "phase", "heap_blks_total", "heap_blks_scanned", "is_autovacuum", "xact_age_s"}
	vacuumSettingColumns  = []string{"autovacuum", "track_counts", "autovacuum_vacuum_threshold", "autovacuum_vacuum_scale_factor", "autovacuum_naptime_s", "autovacuum_max_workers"}
)

func TestVacuum(t *testing.T) {
	r, code := kbdiag(t, nil, "vacuum", "--limit", "0")
	okProbe(t, r, "vacuum.settings", vacuumSettingColumns)
	if role == "standby" {
		for _, id := range []string{"vacuum.tables", "vacuum.progress"} {
			if p := r.Data[id]; p.Status != "not_applicable" {
				t.Errorf("%s on a standby = %+v", id, p)
			}
		}
		if r.Verdict != "OK" || code != 0 {
			t.Errorf("verdict=%s exit=%d", r.Verdict, code)
		}
		return
	}
	tables := okProbe(t, r, "vacuum.tables", vacuumTableColumns)
	if n := ksql(t, "select count(*) from sys_stat_user_tables"); strconv.Itoa(len(tables.Rows)) != n {
		t.Errorf("tables = %d, ksql %s", len(tables.Rows), n)
	}
	okProbe(t, r, "vacuum.progress", vacuumProgressColumns)
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("clean lab: verdict=%s exit=%d findings=%v", r.Verdict, code, r.Findings)
	}

	t.Run("autovacuum off for a table past its threshold", func(t *testing.T) {
		inject(t, "dead_tuples")
		r, code := kbdiag(t, nil, "vacuum")
		if got := findings(r, "vacuum.table_disabled", "relname", "kbdiag_inj_dead"); len(got) != 1 || got[0] != "WARN" || code != 1 {
			t.Errorf("findings=%v exit=%d", got, code)
		}
		out, _ := kbdiagText(t, nil, "vacuum")
		if !textRow(out, "public.kbdiag_inj_dead", "2050", "yes", "off") {
			t.Errorf("text does not list the table as due with autovacuum off:\n%s", out)
		}
	})
}

var (
	archiveStatusColumns = []string{"archive_mode", "archive_command", "archive_timeout_s", "archived_count", "last_archived_wal", "last_archived_time", "last_archived_age_s",
		"failed_count", "last_failed_wal", "last_failed_time", "last_failed_age_s", "stats_reset"}
	archiveReadyColumns = []string{"ready", "done", "oldest_ready_age_s"}
)

// The lab's archive_command fails on node1 (stage 0): no injection needed.
// On node2 it succeeded last, so both outcomes are checked against ksql.
func TestArchive(t *testing.T) {
	// the archiver retries every minute: sample before and after kbdiag and
	// accept either
	failingSQL := "select coalesce(last_failed_time > last_archived_time or (last_archived_time is null and last_failed_time is not null), false) from sys_stat_archiver"
	readySQL := "select count(*) from sys_ls_archive_statusdir() where name like '%.ready'"
	failBefore, readyBefore := ksql(t, failingSQL), ksql(t, readySQL)
	r, code := kbdiag(t, nil, "archive")
	failAfter, readyAfter := ksql(t, failingSQL), ksql(t, readySQL)
	a := okProbe(t, r, "archive.status", archiveStatusColumns).rowsOf()[0]
	if a["archive_mode"] != ksql(t, "show archive_mode") {
		t.Errorf("archive_mode = %v", a["archive_mode"])
	}
	if failBefore != failAfter {
		t.Skipf("the archiver changed state during the run (%s -> %s)", failBefore, failAfter)
	}
	failing := failAfter
	wantWARN := failing == "t" && a["archive_mode"] != "off" && a["archive_command"] != nil && a["archive_command"] != "" && (role == "primary" || a["archive_mode"] == "always")
	if got := len(r.Findings) == 1 && r.Findings[0].ID == "archive.failing" && r.Findings[0].Level == "WARN"; got != wantWARN || (wantWARN && code != 1) {
		t.Errorf("failing=%s mode=%v findings=%+v exit=%d", failing, a["archive_mode"], r.Findings, code)
	}
	ready := okProbe(t, r, "archive.ready", archiveReadyColumns).rowsOf()[0]
	if n := str(ready["ready"]); n != readyBefore && n != readyAfter {
		t.Errorf("ready = %v", ready["ready"])
	}

	t.Run("kbdiag_ro", func(t *testing.T) {
		r, code := kbdiag(t, roEnv, append([]string{"archive"}, roArgs...)...)
		okProbe(t, r, "archive.status", archiveStatusColumns)
		if p := r.Data["archive.ready"]; p.Status != "skipped" {
			t.Errorf("archive.ready = %+v", p)
		}
		if (r.Verdict == "WARN") != wantWARN || code == 3 {
			t.Errorf("verdict=%s exit=%d: archive.ready must not make it UNKNOWN", r.Verdict, code)
		}
	})
}

var paramColumns = []string{"name", "setting", "unit", "source", "sourcefile", "sourceline", "boot_val", "reset_val", "context", "pending_restart"}

func TestParams(t *testing.T) {
	r, code := kbdiag(t, nil, "params")
	p := okProbe(t, r, "params.changed", paramColumns)
	// independent of the probe's filter: set in es_rep.conf on the lab, and
	// fixed at initdb
	if row := p.row("name", "max_connections"); row == nil || row["source"] != "configuration file" || row["setting"] != ksql(t, "show max_connections") {
		t.Errorf("max_connections row = %v", row)
	}
	for _, name := range []string{"block_size", "data_checksums", "lock_timeout"} {
		if p.row("name", name) != nil {
			t.Errorf("%s is listed: not set by anyone (or set by this connection)", name)
		}
	}
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("clean lab: verdict=%s exit=%d", r.Verdict, code)
	}

	if role == "primary" {
		t.Run("pending restart", func(t *testing.T) {
			inject(t, "pending_restart")
			r, code := kbdiag(t, nil, "params")
			if got := findings(r, "params.pending_restart", "name", "max_files_per_process"); len(got) != 1 || got[0] != "WARN" || code != 1 {
				t.Errorf("findings=%v exit=%d", got, code)
			}
			out, _ := kbdiagText(t, nil, "params")
			if !strings.Contains(out, "pending_restart=1\n") || !(textRow(out, "max_files_per_process") || strings.Contains(out, "NAME=max_files_per_process ")) {
				t.Errorf("text:\n%s", out)
			}
		})
	}

	t.Run("kbdiag_ro", func(t *testing.T) {
		r, code := kbdiag(t, roEnv, append([]string{"params"}, roArgs...)...)
		okProbe(t, r, "params.changed", paramColumns)
		if len(r.Redacted) != 2 || r.Redacted[0].Field != "sourcefile" || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("redacted=%+v verdict=%s exit=%d", r.Redacted, r.Verdict, code)
		}
	})
}

var (
	replDownstreamColumns = []string{"pid", "application_name", "client_addr", "state", "sync_state", "sync_priority", "sent_lsn", "write_lsn", "flush_lsn", "replay_lsn",
		"sent_lag_bytes", "flush_lag_bytes", "replay_lag_bytes", "write_lag_s", "flush_lag_s", "replay_lag_s", "reply_age_s"}
	replSyncColumns   = []string{"synchronous_standby_names", "synchronous_commit"}
	replReplayColumns = []string{"receive_lsn", "replay_lsn", "replay_gap_bytes", "last_replay_age_s", "replay_paused"}
)

func TestRepl(t *testing.T) {
	r, code := kbdiag(t, nil, "repl")
	d := okProbe(t, r, "repl.downstreams", replDownstreamColumns)
	want := ksql(t, "select string_agg(application_name || ':' || state, ',' order by application_name, pid) from sys_stat_replication")
	var got []string
	for _, row := range d.rowsOf() {
		got = append(got, str(row["application_name"])+":"+str(row["state"]))
		if b, ok := row["sent_lag_bytes"].(float64); !ok || b < 0 {
			t.Errorf("sent_lag_bytes = %v", row["sent_lag_bytes"])
		}
	}
	if strings.Join(got, ",") != want {
		t.Errorf("downstreams %v, ksql %q", got, want)
	}
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("clean lab: verdict=%s exit=%d findings=%+v", r.Verdict, code, r.Findings)
	}
	if role == "standby" {
		okProbe(t, r, "repl.replay", replReplayColumns)
		if p := r.Data["repl.sync"]; p.Status != "not_applicable" {
			t.Errorf("repl.sync on a standby = %+v", p)
		}
		// repl.replay_paused is L1/L2 only: pausing replay on the lab's
		// standby would hold every commit on the primary (remote_apply)
		return
	}
	okProbe(t, r, "repl.sync", replSyncColumns)
	if p := r.Data["repl.replay"]; p.Status != "not_applicable" {
		t.Errorf("repl.replay on a primary = %+v", p)
	}
	// stage 0: with the standby's walreceiver paused, sys_stat_replication is
	// empty. The lab's repmgr (synchronous='quorum') clears
	// synchronous_standby_names about 2s after the standby drops (hamgr.log,
	// VM 2026-09-28), so which case this run sees is a race: judge by the
	// names kbdiag itself read.
	t.Run("standby walreceiver paused", func(t *testing.T) {
		inject(t, "slot")
		r, code := kbdiag(t, nil, "repl")
		sync := okProbe(t, r, "repl.sync", replSyncColumns).rowsOf()
		if len(sync) != 1 {
			t.Fatalf("repl.sync = %v", sync)
		}
		if names, _ := sync[0]["synchronous_standby_names"].(string); names == "" {
			t.Logf("repmgr already degraded to async")
			if len(r.Findings) != 0 || code != 0 {
				t.Errorf("no synchronous standby required: findings=%+v exit=%d", r.Findings, code)
			}
			return
		}
		if len(r.Findings) != 1 || r.Findings[0].ID != "repl.sync_short" || r.Findings[0].Level != "WARN" || code != 1 {
			t.Errorf("findings=%+v exit=%d", r.Findings, code)
		}
	})
}

var (
	clusterNodeColumns  = []string{"node_id", "node_name", "type", "upstream_node_id", "active", "priority", "location", "slot_name", "is_local"}
	clusterEventColumns = []string{"node_id", "event", "successful", "event_time", "event_age_s", "details"}
)

func TestCluster(t *testing.T) {
	r, code := kbdiag(t, nil, "cluster")
	if r.Context.Database != "esrep" {
		t.Errorf("cluster without -d connected to %q, want esrep", r.Context.Database)
	}
	nodes := okProbe(t, r, "cluster.nodes", clusterNodeColumns)
	okProbe(t, r, "cluster.events", clusterEventColumns)
	if n := ksqlDB(t, "esrep", "select count(*) from repmgr.nodes"); strconv.Itoa(len(nodes.Rows)) != n {
		t.Errorf("nodes = %d, ksql %s", len(nodes.Rows), n)
	}
	local := 0
	for _, row := range nodes.rowsOf() {
		if row["is_local"] == true {
			local++
			wantType := map[string]string{"primary": "primary", "standby": "standby"}[role]
			if row["type"] != wantType {
				t.Errorf("this node %v has type %v, the database is a %s", row["node_name"], row["type"], role)
			}
		}
	}
	if local != 1 || r.Verdict != "OK" || code != 0 {
		t.Errorf("local=%d verdict=%s exit=%d findings=%+v", local, r.Verdict, code, r.Findings)
	}

	// repmgr.conf's synchronous against the primary's list (2026-10-07)
	sync := r.Data["cluster.sync"]
	if role != "primary" {
		if sync.Status != "not_applicable" {
			t.Errorf("cluster.sync on a standby = %+v", sync)
		}
	} else {
		row := okProbe(t, r, "cluster.sync", clusterSyncColumns).rowsOf()
		if len(row) != 1 {
			t.Fatalf("cluster.sync rows = %+v", row)
		}
		conf := ""
		for _, line := range strings.Split(vmOut(t, "cat", str(row[0]["conf_path"])), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "synchronous="); ok {
				conf = strings.Trim(v, `'"`)
			}
		}
		got := row[0]["synchronous_standby_names"]
		if got == nil {
			got = ""
		}
		if len(row) != 1 || conf == "" || row[0]["synchronous"] != conf || got != ksql(t, "show synchronous_standby_names") {
			t.Errorf("cluster.sync = %+v, repmgr.conf synchronous=%q, ksql names=%q", row, conf, ksql(t, "show synchronous_standby_names"))
		}
	}

	// -d names the metadata database; one without it is not "no cluster"
	t.Run("-d test has no repmgr schema", func(t *testing.T) {
		r, code := kbdiag(t, nil, "cluster", "-d", "test")
		if p := r.Data["cluster.nodes"]; p.Status != "skipped" || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("nodes=%+v verdict=%s exit=%d", p, r.Verdict, code)
		}
	})
	t.Run("kbdiag_ro", func(t *testing.T) {
		r, code := kbdiag(t, roEnv, append([]string{"cluster"}, roArgs...)...)
		if p := r.Data["cluster.nodes"]; p.Status != "skipped" || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("nodes=%+v verdict=%s exit=%d", p, r.Verdict, code)
		}
	})
	if role == "primary" {
		t.Run("standby walreceiver paused", func(t *testing.T) {
			inject(t, "slot")
			r, code := kbdiag(t, nil, "cluster")
			// repmgrd empties synchronous_standby_names about 2 s after the
			// standby goes; judge by the list kbdiag read, as in TestRepl
			want := "cluster.detached"
			if row := r.Data["cluster.sync"].rowsOf(); len(row) == 1 && (row[0]["synchronous_standby_names"] == nil || row[0]["synchronous_standby_names"] == "") {
				want += ",cluster.sync_degraded"
			}
			var ids []string
			for _, f := range r.Findings {
				ids = append(ids, f.ID)
			}
			if strings.Join(ids, ",") != want || code != 1 {
				t.Errorf("findings=%v want %s exit=%d", ids, want, code)
			}
		})
	}
}

// ksqlDB is ksql against another database.
func ksqlDB(t *testing.T, db, sql string) string {
	t.Helper()
	c := vm("ksql", "-d", db, "-U", "system", "-p", "54321", "-v", "ON_ERROR_STOP=1", "-Atq", "-f", "-")
	c.Stdin = strings.NewReader(sql)
	out, err := c.Output()
	if err != nil {
		t.Fatalf("ksql -d %s %q: %v", db, sql, err)
	}
	return strings.TrimSpace(string(out))
}

var (
	objectTableColumns = []string{"schemaname", "relname", "relkind", "total_bytes", "table_bytes", "index_bytes", "toast_bytes", "reltuples"}
	objectIndexColumns = []string{"schemaname", "relname", "table_name", "bytes"}
)

func TestTopObjects(t *testing.T) {
	r, code := kbdiag(t, nil, "top-objects", "--limit", "0")
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("verdict=%s exit=%d", r.Verdict, code)
	}
	tables := okProbe(t, r, "object.tables", objectTableColumns)
	if n := ksql(t, "select count(*) from sys_class where relkind in ('r','p','m')"); strconv.Itoa(len(tables.Rows)) != n {
		t.Errorf("tables = %d, ksql %s", len(tables.Rows), n)
	}
	// Default estimates use catalog pages; exact size is an explicit opt-in.
	for _, row := range tables.rowsOf()[:min(3, len(tables.Rows))] {
		name := str(row["schemaname"]) + "." + str(row["relname"])
		want := ksql(t, fmt.Sprintf("select relpages::bigint * current_setting('block_size')::bigint from sys_class where oid=%s::regclass", sqlLiteral(name)))
		if str(row["table_bytes"]) != want {
			t.Errorf("%s estimated heap=%v want %s", name, row["table_bytes"], want)
		}
		wantTotal := ksql(t, `select (c.relpages::bigint
 + coalesce((select sum(i.relpages::bigint) from sys_index x join sys_class i on i.oid=x.indexrelid where x.indrelid=c.oid),0)
 + coalesce((select relpages::bigint from sys_class where oid=c.reltoastrelid),0)
 + coalesce((select sum(i.relpages::bigint) from sys_index x join sys_class i on i.oid=x.indexrelid where x.indrelid=c.reltoastrelid),0))
 * current_setting('block_size')::bigint from sys_class c where c.oid=`+sqlLiteral(name)+`::regclass`)
		if str(row["total_bytes"]) != wantTotal {
			t.Errorf("%s estimated total=%v want %s", name, row["total_bytes"], wantTotal)
		}
	}
	exact, exactCode := kbdiag(t, nil, "top-objects", "--exact", "--limit", "3")
	assertExit(t, exact, exactCode)
	if len(exact.Data["object.tables"].Rows) == 0 {
		t.Fatal("exact size probe returned no rows")
	}
	for _, row := range exact.Data["object.tables"].rowsOf() {
		name := str(row["schemaname"]) + "." + str(row["relname"])
		want := ksql(t, "select pg_total_relation_size("+sqlLiteral(name)+"::regclass)")
		if str(row["total_bytes"]) != want {
			t.Errorf("%s exact=%v want %s", name, row["total_bytes"], want)
		}
	}
	okProbe(t, r, "object.indexes", objectIndexColumns)
	out, _ := kbdiagText(t, nil, "top-objects")
	if !strings.Contains(out, "\ntables in test: ") || !strings.Contains(out, "more not shown") {
		t.Errorf("text:\n%s", out)
	}
}

var (
	tableInfoColumns  = []string{"oid", "schemaname", "relname", "relkind", "relpersistence", "reltuples", "relpages", "reloptions", "xid_age", "mxid_age"}
	tableIndexColumns = []string{"indexrelname", "definition", "bytes", "is_unique", "is_primary", "is_valid", "idx_scan"}
)

func TestTable(t *testing.T) {
	t.Run("missing table", func(t *testing.T) {
		r, code := kbdiag(t, nil, "table", "no_such_tbl")
		if p := r.Data["table.info"]; p.Status != "ok" || len(p.Rows) != 0 || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("info=%+v verdict=%s exit=%d", p, r.Verdict, code)
		}
	})
	t.Run("empty name is a usage error", func(t *testing.T) {
		if _, code := kbdiagText(t, nil, "table", " "); code != 64 {
			t.Errorf("exit=%d", code)
		}
	})
	if role != "primary" {
		return // the test table is created on the primary
	}
	inject(t, "table")
	for _, name := range []string{"kbdiag_inj_tbl", "KBDIAG_INJ_TBL", "public.kbdiag_inj_tbl"} {
		r, code := kbdiag(t, nil, "table", name)
		info := okProbe(t, r, "table.info", tableInfoColumns)
		if len(info.Rows) != 1 || info.rowsOf()[0]["relname"] != "kbdiag_inj_tbl" || r.Verdict != "OK" || code != 0 {
			t.Errorf("%s: info=%v verdict=%s exit=%d", name, info.Rows, r.Verdict, code)
		}
	}
	r, _ := kbdiag(t, nil, "table", "kbdiag_inj_tbl")
	if ix := okProbe(t, r, "table.indexes", tableIndexColumns); len(ix.Rows) != 2 {
		t.Errorf("indexes = %v", ix.Rows)
	}
	if n := num(t, r.Data["table.stats"].rowsOf()[0]["n_dead_tup"]); n < 5000 {
		t.Errorf("n_dead_tup = %v", n)
	}
	// single quotes keep the double quotes through the remote shell
	if r, code := kbdiag(t, nil, "table", `'public."KBDIAG_INJ_TBL"'`); len(r.Data["table.info"].Rows) != 0 || code != 3 {
		t.Errorf("a quoted upper-case name must not resolve: exit=%d", code)
	}
	out, _ := kbdiagText(t, nil, "table", "kbdiag_inj_tbl")
	if !strings.Contains(out, "\npublic.kbdiag_inj_tbl  (table)\n") || !strings.Contains(out, "autovacuum threshold") {
		t.Errorf("text:\n%s", out)
	}
}

var topColumns = []string{"queryid", "username", "datname", "calls", "total_exec_s", "mean_exec_s", "max_exec_s", "rows", "shared_blks_hit", "shared_blks_read", "temp_blks_written", "query"}

// The lab runs with sys_stat_statements.track=none and an empty view
// (stage 0): the probe must say so, never answer OK with an empty list.
func TestTop(t *testing.T) {
	track := ksql(t, "select coalesce((select setting from sys_settings where name = 'sys_stat_statements.track'), '')")
	n := ksql(t, "select count(*) from sys_stat_statements")
	r, code := kbdiag(t, nil, "top")
	p := r.Data["sql.top"]
	if track == "none" && n == "0" {
		if p.Status != "skipped" || p.Reason == nil || !strings.Contains(*p.Reason, "track=none") || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("sql.top=%+v verdict=%s exit=%d", p, r.Verdict, code)
		}
		return
	}
	okProbe(t, r, "sql.top", topColumns)
}

var progressColumns = []string{"pid", "command", "datname", "relation", "phase", "done", "total", "unit", "running_s", "waiting_lockers"}

func TestProgress(t *testing.T) {
	r, code := kbdiag(t, nil, "progress")
	okProbe(t, r, "progress.list", progressColumns)
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("verdict=%s exit=%d", r.Verdict, code)
	}
	t.Run("kbdiag_ro may read the views", func(t *testing.T) {
		r, _ := kbdiag(t, roEnv, append([]string{"progress"}, roArgs...)...)
		okProbe(t, r, "progress.list", progressColumns)
	})
	// kbdiag_ro sees another user's CREATE INDEX with command NULL; that
	// row used to fail the whole probe (review 2026-10-07)
	t.Run("kbdiag_ro sees a masked CREATE INDEX", func(t *testing.T) {
		if r, _ := kbdiag(t, nil, "progress"); r.Context.Role != "primary" {
			t.Skip("CREATE INDEX needs the primary")
		}
		build := vm("ksql", "-d", "test", "-U", "system", "-p", "54321", "-c", "create index kbdiag_e2e_idx on public.orders(md5(id::text))")
		if err := build.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = build.Wait()
			ksql(t, "drop index if exists public.kbdiag_e2e_idx")
		}()
		for start := time.Now(); ksql(t, "select count(*) from sys_stat_progress_create_index") == "0"; {
			if time.Since(start) > 20*time.Second {
				t.Fatal("CREATE INDEX never showed up in sys_stat_progress_create_index")
			}
			time.Sleep(200 * time.Millisecond)
		}
		r, _ := kbdiag(t, roEnv, append([]string{"progress"}, roArgs...)...)
		if okProbe(t, r, "progress.list", progressColumns).row("command", "CREATE INDEX or REINDEX") == nil {
			t.Errorf("no masked CREATE INDEX row: %+v", r.Data["progress.list"])
		}
	})
}

var (
	checkpointStatsColumns = []string{"checkpoints_timed", "checkpoints_req", "checkpoint_write_s", "checkpoint_sync_s", "buffers_checkpoint", "buffers_clean",
		"maxwritten_clean", "buffers_backend", "buffers_backend_fsync", "buffers_alloc", "stats_reset", "stats_reset_age_s"}
	checkpointLastColumns = []string{"checkpoint_time", "checkpoint_age_s", "checkpoint_lsn", "redo_lsn", "redo_wal_file"}
)

func TestCheckpoint(t *testing.T) {
	r, code := kbdiag(t, nil, "checkpoint")
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("verdict=%s exit=%d", r.Verdict, code)
	}
	st := okProbe(t, r, "checkpoint.stats", checkpointStatsColumns).rowsOf()[0]
	// ksql runs after kbdiag: the counter can only have grown since
	want, _ := strconv.ParseFloat(ksql(t, "select checkpoints_timed from sys_stat_bgwriter"), 64)
	if got := num(t, st["checkpoints_timed"]); got > want || got < want-2 {
		t.Errorf("checkpoints_timed %v, ksql %v", got, want)
	}
	// the conversions, checked against the server's own
	// ksql runs after kbdiag: its total can only be the same or larger
	wms, _ := strconv.ParseFloat(ksql(t, "select checkpoint_write_time from sys_stat_bgwriter"), 64)
	if got := num(t, st["checkpoint_write_s"]) * 1000; got > wms+1 || got < wms-600_000 {
		t.Errorf("checkpoint_write_s %v, ksql %v ms", st["checkpoint_write_s"], wms)
	}
	set := r.Data["checkpoint.settings"].rowsOf()[0]
	if want := ksql(t, "select pg_size_bytes(current_setting('max_wal_size'))"); str(set["max_wal_size_bytes"]) != want {
		t.Errorf("max_wal_size_bytes %v, ksql %s", set["max_wal_size_bytes"], want)
	}
	last := okProbe(t, r, "checkpoint.last", checkpointLastColumns).rowsOf()[0]
	if last["redo_lsn"] == nil || last["redo_wal_file"] == nil {
		t.Errorf("last = %v", last)
	}
}

var walPositionColumns = []string{"in_recovery", "lsn", "wal_file"}

func TestWAL(t *testing.T) {
	r, code := kbdiag(t, nil, "wal")
	p := okProbe(t, r, "wal.position", walPositionColumns).rowsOf()[0]
	if (p["in_recovery"] == true) != (role == "standby") || p["lsn"] == nil {
		t.Errorf("position = %v", p)
	}
	if role == "primary" && p["wal_file"] == nil || role == "standby" && p["wal_file"] != nil {
		t.Errorf("wal_file = %v on a %s", p["wal_file"], role)
	}
	okProbe(t, r, "space.wal", spaceWALColumns)
	if r.Verdict != "OK" || code != 0 || len(r.Findings) != 0 {
		t.Errorf("verdict=%s exit=%d findings=%v", r.Verdict, code, r.Findings)
	}
	out, _ := kbdiagText(t, nil, "wal")
	if !strings.Contains(out, "\nwhat keeps WAL here\n") {
		t.Errorf("text:\n%s", out)
	}
}

var licenseColumns = []string{"valid_days", "file", "product", "edition", "product_version", "produced_on", "validity_period", "floating_base", "mac", "max_connections"}

var seqColumns = []string{"schemaname", "sequencename", "data_type", "start_value", "min_value", "max_value", "increment_by", "cycle", "cache_size", "last_value", "readable"}

// TestLicense: the days left must equal get_license_validdays() and the
// fields what get_license_info() says, on either role and for kbdiag_ro (the
// functions are PUBLIC). The lab licenses are permanent, so only OK is seen
// here; WARN and FAIL need a license file about to expire (L1/L2 only).
func TestLicense(t *testing.T) {
	r, code := kbdiag(t, nil, "license")
	l := okProbe(t, r, "license.info", licenseColumns)
	rows := l.rowsOf()
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	row := rows[0]
	if want := ksql(t, "select get_license_validdays()"); str(row["valid_days"]) != want {
		t.Errorf("valid_days = %v, ksql %s", row["valid_days"], want)
	}
	info := ksql(t, "select get_license_info()")
	for col, name := range map[string]string{"edition": "细分版本模板名", "product_version": "产品版本号", "mac": "MAC地址"} {
		// a field the license does not use (禁用) is NULL
		if row[col] == nil {
			if !strings.Contains(info, name+" ------ 禁用") {
				t.Errorf("%s is NULL but get_license_info() has it", col)
			}
			continue
		}
		if v := str(row[col]); !strings.Contains(info, name+" --- 启用 --- "+v) {
			t.Errorf("%s = %q, not in get_license_info()", col, v)
		}
	}
	if file := str(row["file"]); file == "" || !strings.Contains(info, "License Type --- "+file) {
		t.Errorf("file = %q", file)
	}
	// the verdict the rule must give for these days, worked out here
	days, err := strconv.ParseInt(str(row["valid_days"]), 10, 64)
	if err != nil {
		t.Fatalf("valid_days %v: %v", row["valid_days"], err)
	}
	wantVerdict, wantCode := "OK", 0
	switch {
	case days == -2:
	case days < 0:
		wantVerdict, wantCode = "FAIL", 2
	case days <= 30:
		wantVerdict, wantCode = "WARN", 1
	}
	if r.Verdict != wantVerdict || code != wantCode || len(r.Findings) != 0 && wantVerdict == "OK" {
		t.Errorf("verdict=%s exit=%d findings=%+v", r.Verdict, code, r.Findings)
	}
	t.Run("kbdiag_ro", func(t *testing.T) {
		ro, code := kbdiag(t, roEnv, append([]string{"license"}, roArgs...)...)
		lr := okProbe(t, ro, "license.info", licenseColumns).rowsOf()
		if len(lr) != 1 || str(lr[0]["valid_days"]) != str(row["valid_days"]) || ro.Verdict != r.Verdict || code != wantCode {
			t.Errorf("kbdiag_ro: rows=%v verdict=%s exit=%d", lr, ro.Verdict, code)
		}
	})
}

func TestSeq(t *testing.T) {
	r, code := kbdiag(t, nil, "seq", "--limit", "0")
	l := okProbe(t, r, "seq.list", seqColumns)
	if n := ksql(t, "select count(*) from sys_sequences"); strconv.Itoa(len(l.Rows)) != n {
		t.Errorf("sequences = %d, ksql %s", len(l.Rows), n)
	}
	if r.Verdict != "OK" || code != 0 {
		t.Errorf("clean lab: verdict=%s exit=%d findings=%+v", r.Verdict, code, r.Findings)
	}
	t.Run("kbdiag_ro", func(t *testing.T) {
		r, code := kbdiag(t, roEnv, append([]string{"seq"}, roArgs...)...)
		if len(r.Redacted) != 1 || r.Redacted[0].Field != "last_value" || r.Verdict != "UNKNOWN" || code != 3 {
			t.Errorf("redacted=%+v verdict=%s exit=%d", r.Redacted, r.Verdict, code)
		}
	})
	if role == "primary" {
		t.Run("exhausted", func(t *testing.T) {
			inject(t, "seq")
			r, code := kbdiag(t, nil, "seq")
			if got := findings(r, "seq.exhausted", "sequencename", "kbdiag_inj_seq"); len(got) != 1 || got[0] != "FAIL" || code != 2 {
				t.Errorf("findings=%v exit=%d", got, code)
			}
		})
	}
}
