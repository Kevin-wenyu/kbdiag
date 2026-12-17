package probe

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestSpaceDisk(t *testing.T) {
	dir := "/data"
	info := facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{DataDirectory: &dir}}}
	loc, empty := "/ts/one", ""
	ts := facts.SpaceTablespaces{Status: facts.StatusOK, Rows: []facts.Tablespace{
		{Name: "sys_default", Location: &empty}, {Name: "sys_global"}, {Name: "one", Location: &loc},
	}}
	orig, origDev := statfs, deviceOf
	defer func() { statfs, deviceOf = orig, origDev }()
	deviceOf = func(p string) (string, error) { return "dev " + p, nil }
	var statted []string
	var permFail, ioFail string
	statfs = func(p string) (facts.Disk, error) {
		statted = append(statted, p)
		if p == permFail {
			return facts.Disk{}, errors.New("statfs " + p + ": permission denied")
		}
		if p == ioFail {
			return facts.Disk{}, errors.New("statfs " + p + ": input/output error")
		}
		return facts.Disk{TotalBytes: 100, FSID: p}, nil
	}

	d := SpaceDisk(info, ts, true, false)
	if d.Status != facts.StatusOK || len(d.Rows) != 3 || strings.Join(statted, ",") != "/data,/data/sys_wal,/ts/one" {
		t.Fatalf("status=%s rows=%+v statted=%v", d.Status, d.Rows, statted)
	}
	if d.Rows[1].Kind != "wal" || d.Rows[2].Kind != "tablespace" || d.Rows[2].Path != loc {
		t.Errorf("rows = %+v", d.Rows)
	}

	// tablespaces not collected: data_directory and WAL are still checked
	statted = nil
	if d := SpaceDisk(info, facts.SpaceTablespaces{Status: facts.StatusSkipped}, true, false); d.Status != facts.StatusOK || len(d.Rows) != 2 {
		t.Errorf("status=%s rows=%d", d.Status, len(d.Rows))
	}

	// a tablespace that cannot be statted fails (or skips on permission denied)
	// while keeping the data and WAL rows
	ioFail = "/ts/one"
	if d := SpaceDisk(info, ts, true, false); d.Status != facts.StatusError || !strings.Contains(d.Reason, "/ts/one") || len(d.Rows) != 2 || d.Rows[1].Kind != "wal" {
		t.Errorf("status=%s reason=%q rows=%d", d.Status, d.Reason, len(d.Rows))
	}
	ioFail = ""

	// sys_wal permission denied is classified as skipped and preserves both
	// data_directory and remaining tablespace rows
	statted = nil
	permFail = "/data/sys_wal"
	if d := SpaceDisk(info, ts, true, false); d.Status != facts.StatusSkipped || !strings.Contains(d.Reason, facts.ReasonInsufficientPrivilege) || !strings.Contains(d.Reason, "sys_wal") || len(d.Rows) != 2 || d.Rows[0].Kind != "data_directory" || d.Rows[1].Path != "/ts/one" || strings.Join(statted, ",") != "/data,/data/sys_wal,/ts/one" {
		t.Errorf("status=%s reason=%q rows=%+v statted=%v", d.Status, d.Reason, d.Rows, statted)
	}
	permFail = ""

	// sys_wal I/O error keeps status=error while still preserving surviving rows
	ioFail = "/data/sys_wal"
	if d := SpaceDisk(info, ts, true, false); d.Status != facts.StatusError || !strings.Contains(d.Reason, "sys_wal") || len(d.Rows) != 2 || d.Rows[0].Kind != "data_directory" {
		t.Errorf("status=%s reason=%q rows=%+v", d.Status, d.Reason, d.Rows)
	}
	ioFail = ""

	// remote: same rules as inst.disk, nothing statted
	statted = nil
	if d := SpaceDisk(info, ts, false, false); d.Status != facts.StatusNotApplicable || len(statted) != 0 {
		t.Errorf("status=%s statted=%v", d.Status, statted)
	}
}

func TestMountPointBoundary(t *testing.T) {
	points, _ := mountPoints(strings.NewReader("1 2 3 / / rw\n2 3 4 / /data rw\n3 4 5 / /data/my\\040wal rw\n"))
	for path, want := range map[string]string{"/data/my wal/log": "/data/my wal", "/data2": "/", "/data": "/data"} {
		if got := mountFor(path, points); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func TestWALSymlinkDevice(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "sys_wal")); err != nil {
		t.Fatal(err)
	}
	m := SpaceDisk(facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{DataDirectory: &dir}}}, facts.SpaceTablespaces{Status: facts.StatusNotApplicable}, true, false)
	if m.Status != facts.StatusOK || len(m.Rows) != 2 || m.Rows[0].FSID == "" || m.Rows[0].FSID != m.Rows[1].FSID {
		t.Fatal(m)
	}
}

func TestBtrfsCapacityIdentity(t *testing.T) {
	_, pools := mountPoints(strings.NewReader(`30 1 0:27 /data /db rw - btrfs /dev/sda1 rw,subvol=/data
31 1 0:28 /wal /db/wal rw shared:6 - btrfs /dev/sda1 rw,subvol=/wal
32 1 0:29 /wal /other rw - btrfs /dev/sdb1 rw,subvol=/wal
33 1 8:12 / /ordinary rw - ext4 /dev/sdc1 rw
`))
	data := pools["30"].pool
	if data == "" || pools["31"].pool != data || pools["32"].pool == data || pools["32"].pool == "" || pools["33"].pool != "" {
		t.Fatalf("wrong capacity pools: %v", pools)
	}
}

func TestMissingBtrfsSource(t *testing.T) {
	orig, dev := statfs, deviceOf
	defer func() { statfs, deviceOf = orig, dev }()
	statfs = func(string) (facts.Disk, error) { return facts.Disk{Btrfs: true}, nil }
	deviceOf = func(p string) (string, error) { return "dev:" + p, nil }
	dir := "/missing-kbdiag-btrfs-test"
	got := SpaceDisk(facts.InstInfo{Status: facts.StatusOK, Rows: []facts.Info{{DataDirectory: &dir}}}, facts.SpaceTablespaces{}, true, false)
	if got.Status != facts.StatusSkipped || len(got.Rows) != 2 || got.Rows[0].FSID != "" || got.Rows[1].FSID != "" {
		t.Fatalf("guessed capacity: %+v", got)
	}
}

func TestCoveredBtrfsMount(t *testing.T) {
	points, pools := mountPoints(strings.NewReader(`30 1 0:27 /data /db rw - btrfs /dev/sda1 rw
31 1 0:28 /wal /storage/wal rw - btrfs /dev/sda1 rw
32 1 0:29 / /storage rw - btrfs /dev/sdb1 rw
`))
	if mountFor("/storage/wal", points) != "/storage/wal" {
		t.Fatal("missing covered mount fixture")
	}
	id := visibleMountID("pos:\t0\nmnt_id:\t32\nino:\t10\n")
	if pools[id].pool != "btrfs:/dev/sdb1" || pools[id].point != "/storage" || pools[visibleMountID("")].pool != "" {
		t.Fatal(pools, id)
	}
}
