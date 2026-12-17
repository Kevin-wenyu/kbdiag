package scenario

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func v02Context(role, user, location string) facts.Context {
	return facts.Context{Version: "KingbaseES V008R006C009B0014", Role: role, Location: location, User: user,
		CollectedAt: time.Date(2026, 9, 27, 21, 20, 9, 0, cst)}
}

// spaceFacts rebuilds space from the stage 0 captures of one node and user.
// The disk comes from the shell capture (df -k): data_directory and sys_wal
// are on one filesystem there.
func spaceFacts(t *testing.T, nodeUser string) (facts.InstDatabases, facts.SpaceTablespaces, facts.SpaceWAL) {
	t.Helper()
	d := facts.InstDatabases{Status: facts.StatusOK}
	for _, m := range loadKsql(t, "space_"+nodeUser+"_dbsize").rows {
		if *m["datname"] == "template0" || *m["datname"] == "template1" {
			continue // inst.databases leaves templates out
		}
		d.Rows = append(d.Rows, facts.Database{Datname: *m["datname"], SizeBytes: kI64(t, m["bytes"])})
	}
	ts := facts.SpaceTablespaces{Status: facts.StatusOK}
	tc := loadKsql(t, "space_"+nodeUser+"_tablespace")
	if tc.err != "" {
		// kbdiag_ro: the probe's CASE asks only for the sizes it may read;
		// the capture's plain query failed at sys_global instead.
		sys := loadKsql(t, "space_node1_sys_tablespace")
		for _, m := range sys.rows {
			x := facts.Tablespace{Name: *m["spcname"], Location: m["location"]}
			if x.Name == "sys_default" {
				x.SizeBytes = kI64(t, m["bytes"])
			}
			ts.Rows = append(ts.Rows, x)
		}
	} else {
		for _, m := range tc.rows {
			ts.Rows = append(ts.Rows, facts.Tablespace{Name: *m["spcname"], Location: m["location"], SizeBytes: kI64(t, m["bytes"])})
		}
	}
	w := facts.SpaceWAL{Status: facts.StatusOK}
	wc := loadKsql(t, "space_"+nodeUser+"_waldir")
	if wc.err != "" {
		w = facts.SpaceWAL{Status: facts.StatusSkipped, Reason: "insufficient_privilege 42501: " + wc.err}
	} else {
		m := wc.rows[0]
		seg, keep, maxWAL := int64(16777216), int64(512*16777216), int64(1024<<20)
		w.Rows = []facts.WAL{{Files: *kI64(t, m["files"]), Bytes: *kI64(t, m["bytes"]), MaxWALSizeBytes: &maxWAL, WALKeepBytes: &keep, WALSegmentBytes: &seg}}
	}
	return d, ts, w
}

// node1's filesystem from shell_node1.txt: df -k 208449516 total,
// 14756708 used, 193692808 available.
func node1Disk(dir string) facts.SpaceDisk {
	d := facts.Disk{TotalBytes: 208449516 * 1024, UsedBytes: 14756708 * 1024, AvailBytes: 193692808 * 1024, FSID: "[1 2]"}
	return facts.SpaceDisk{Status: facts.StatusOK, Rows: []facts.Mount{{Kind: "data_directory", Path: dir, Disk: d}, {Kind: "wal", Path: dir + "/sys_wal", Disk: d}}}
}

// The goldens are the stage 2 drafts, written by hand from the captures
// before the code existed.
func TestSpaceText(t *testing.T) {
	dir := "/home/kingbase/cluster/install/kingbase/data"
	t.Run("primary", func(t *testing.T) {
		d, ts, w := spaceFacts(t, "node1_sys")
		rep := Space(v02Context("primary", "system", "local"), d, ts, w, node1Disk(dir))
		assertGolden(t, "space_primary", rep)
	})
	t.Run("kbdiag_ro, remote", func(t *testing.T) {
		d, ts, w := spaceFacts(t, "node1_ro")
		disk := facts.SpaceDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}
		rep := Space(v02Context("primary", "kbdiag_ro", "remote"), d, ts, w, disk)
		assertGolden(t, "space_ro", rep)
		if rep.Verdict != rule.VerdictUNKNOWN || len(rep.Findings) != 0 {
			t.Errorf("verdict %s, findings %v", rep.Verdict, rep.Findings)
		}
	})
}

// Several filesystems (WAL and a tablespace elsewhere), WAL past what the
// settings keep, a filesystem without an id, sizes in TB, settings not
// visible, an escaped path, and a disk error.
func TestSpaceTextEdges(t *testing.T) {
	c := v02Context("primary", "system", "local")
	tb := uint64(3) << 40
	disk := facts.SpaceDisk{Status: facts.StatusOK, Rows: []facts.Mount{
		{Kind: "data_directory", Path: "/data", Disk: facts.Disk{TotalBytes: tb, UsedBytes: tb - 1<<30, AvailBytes: 1 << 30, FSID: "a"}},
		{Kind: "wal", Path: "/data/sys_wal", Disk: facts.Disk{TotalBytes: 100 << 30, UsedBytes: 99 << 30, AvailBytes: 0, FSID: "b"}},
		{Kind: "tablespace", Path: "/ts/\x1b[2Jone", Disk: facts.Disk{TotalBytes: tb, UsedBytes: tb - 1<<30, AvailBytes: 1 << 30, FSID: "a"}},
		{Kind: "tablespace", Path: "/ts/two", Disk: facts.Disk{}},
	}}
	seg, keep, maxWAL := int64(16<<20), int64(0), int64(1<<30)
	w := facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{Files: 1, Bytes: 5 << 30, MaxWALSizeBytes: &maxWAL, WALKeepBytes: &keep, WALSegmentBytes: &seg}}}
	loc := "/ts/two"
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{{Name: "two", Location: &loc, SizeBytes: i64(0)}}}
	d := facts.InstDatabases{Status: facts.StatusOK}
	rep := Space(c, d, ts, w, disk)
	assertGolden(t, "space_edges", rep)
	// the WAL filesystem has 0 bytes free, less than one segment
	if rep.Verdict != rule.VerdictFAIL || len(rep.Findings) != 1 || rep.Findings[0].ID != "space.disk_full" {
		t.Errorf("verdict=%s findings=%+v", rep.Verdict, rep.Findings)
	}

	// settings not visible: no reference, no hint
	w.Rows[0].MaxWALSizeBytes, w.Rows[0].WALKeepBytes, w.Rows[0].WALSegmentBytes = nil, nil, nil
	rep = Space(c, facts.InstDatabases{Status: facts.StatusError, Reason: "XX000: boom"}, facts.SpaceTablespaces{Status: facts.StatusOK},
		w, facts.SpaceDisk{Status: facts.StatusError, Reason: "statfs /data: input/output error"})
	assertGolden(t, "space_errors", rep)
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict = %s", rep.Verdict)
	}
}

func TestSpacePartialDiskUnknownKeepAnd80Cols(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	c := v02Context("primary", "system", "local")
	disk := facts.SpaceDisk{
		Status: facts.StatusSkipped,
		Reason: "insufficient_privilege: statfs /data/sys_wal: permission denied",
		Rows: []facts.Mount{{
			Kind: "data_directory", Path: "/data",
			Disk: facts.Disk{TotalBytes: 200 << 30, UsedBytes: 20 << 30, AvailBytes: 180 << 30, FSID: "1"},
		}},
	}
	seg, maxWAL := int64(16<<20), int64(1<<30)
	// WALKeepBytes=nil must suppress the "Exceeds max_wal_size ..." claim.
	w := facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{Files: 100, Bytes: 2 << 30, MaxWALSizeBytes: &maxWAL, WALKeepBytes: nil, WALSegmentBytes: &seg}}}
	longLoc := "/mnt/kingbase/tablespaces/very_long_production_analytics_tablespace_01"
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{{Name: "analytics_archive_ts", Location: &longLoc, SizeBytes: i64(10 << 30)}}}
	rep := Space(c, facts.InstDatabases{Status: facts.StatusOK}, ts, w, disk)
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	var joinedParts []string
	for _, l := range strings.Split(out, "\n") {
		joinedParts = append(joinedParts, strings.TrimSpace(l))
	}
	joinedOut := strings.Join(joinedParts, "")
	for _, want := range []string{
		"disk: insufficient_privilege: statfs /data/sys_wal:",
		"partial", "data_directory",
		"NAME=analytics_archive_ts",
		"SIZE=10 GB",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(joinedOut, "LOCATION=/mnt/kingbase/tablespaces/very_long_production_analytics_tablespace_01") {
		t.Errorf("missing location in:\n%s", out)
	}
	if strings.Contains(out, "Exceeds max_wal_size") {
		t.Errorf("unexpected comparison hint with nil WALKeepBytes:\n%s", out)
	}
	if strings.Count(out, "DISK\n") != 1 {
		t.Errorf("expected single DISK section, got:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line exceeds 80 cols (%d): %q", len(line), line)
		}
	}
}

func TestSpaceFilesystemBounds(t *testing.T) {
	c := v02Context("primary", "kbdiag_ro", "local")
	disk := node1Disk("/数据")
	loc := "/索引"
	disk.Rows[1].FSID = "b"
	disk.Rows = append(disk.Rows, facts.Mount{Kind: "tablespace", Path: loc, Disk: facts.Disk{FSID: "b"}})
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{{Name: "sys_default", SizeBytes: i64(1 << 30)}, {Name: "sys_global"}, {Name: "custom", Location: &loc, SizeBytes: i64(2 << 30)}}}
	wal := facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{Bytes: 3 << 30}}}
	db := facts.InstDatabases{Status: facts.StatusOK}
	for _, cols := range []string{"120", "100", "60"} {
		t.Setenv("COLUMNS", cols)
		var b bytes.Buffer
		if err := Space(c, db, ts, wal, disk).WriteText(&b); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"lower bound", "lower bound: 1024 MB", "lower bound: 5120 MB", "partial", "missing sizes=1", "/数据", "/索引"} {
			if !strings.Contains(b.String(), want) {
				t.Fatal(want, b.String())
			}
		}
		if strings.Contains(b.String(), "row 1") || strings.Contains(b.String(), "space.tablespaces") {
			t.Fatal(b.String())
		}
	}
	wal.Rows = nil
	assertGolden(t, "space_missing_wal", Space(c, db, ts, wal, disk))
	assertGolden(t, "space_db", SpaceDatabases(c, facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{{Datname: "销售", SizeBytes: i64(1024)}, {Datname: "hidden"}}}, "", 1))
	assertGolden(t, "space_tablespace", SpaceTablespaces(c, ts, "", 0))
}

func TestSpaceDataDirectoryLocations(t *testing.T) {
	t.Setenv("COLUMNS", "")
	empty := ""
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{
		{Name: "sysaudit", SizeBytes: i64(24 << 10)},
		{Name: "pg_default", Location: &empty, SizeBytes: i64(32 << 10)},
		{Name: "pg_global", SizeBytes: i64(16 << 10)},
	}}
	disk := node1Disk("/data")
	wal := facts.SpaceWAL{Status: facts.StatusOK, Rows: []facts.WAL{{Bytes: 8 << 10}}}
	for _, known := range []bool{true, false} {
		if !known {
			disk.Rows[0].FSID = ""
		}
		var b bytes.Buffer
		if err := Space(facts.Context{}, facts.InstDatabases{Status: facts.StatusOK}, ts, wal, disk).WriteText(&b); err != nil {
			t.Fatal(err)
		}
		if known && (!strings.Contains(b.String(), "lower bound: 80 kB") || strings.Contains(b.String(), "partial") || strings.Contains(b.String(), "unmapped")) {
			t.Fatal(b.String())
		}
		if !known && !strings.Contains(b.String(), "unmapped tablespaces=3") {
			t.Fatal(b.String())
		}
	}
}

func TestSpacePreservesConsecutiveSpacesInIdentifiers(t *testing.T) {
	t.Setenv("COLUMNS", "")
	c := v02Context("primary", "system", "local")
	dbs := facts.InstDatabases{Status: facts.StatusOK, Rows: []facts.Database{
		{Datname: "sales  west", SizeBytes: i64(80 << 20)},
		{Datname: "sales west", SizeBytes: i64(10 << 20)},
	}}
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{
		{Name: "ts  double", SizeBytes: i64(20 << 20)},
		{Name: "ts double", SizeBytes: i64(5 << 20)},
	}}
	var b bytes.Buffer
	if err := Space(c, dbs, ts, facts.SpaceWAL{Status: facts.StatusOK}, node1Disk("/data")).WriteText(&b); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{"sales  west  ", "sales west   ", "ts  double  ", "ts double   "} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing distinct spaced identifier %q in:\n%s", want, got)
		}
	}
	// Verify nil/missing names render safely without panicking.
	r := SpaceDatabases(c, facts.InstDatabases{Status: facts.StatusOK}, "", 0)
	r.AddProbe(facts.InstDatabasesID, facts.StatusOK, "", facts.DatabaseColumns, [][]any{{nil, int64(1024)}}, 0)
	b.Reset()
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "1024 bytes") {
		t.Fatal(b.String())
	}
}
