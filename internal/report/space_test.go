package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func TestCapacityOverlap(t *testing.T) {
	t.Setenv("COLUMNS", "")
	ok := Probe{Status: facts.StatusOK}
	failed := Probe{Status: facts.StatusError}
	for _, tc := range []struct {
		db, ts  Probe
		overlap bool
	}{{ok, ok, true}, {ok, failed, false}, {failed, ok, false}, {ok, Probe{}, false}, {Probe{}, ok, false}} {
		var b bytes.Buffer
		if err := writeCapacity(&b, tc.db, tc.ts, false, false); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.String(), "overlap") != tc.overlap {
			t.Error(b.String())
		}
	}
}

func TestCapacityMissingNames(t *testing.T) {
	t.Setenv("COLUMNS", "")
	db := Probe{Status: facts.StatusOK, Columns: facts.DatabaseColumns, Rows: [][]any{{nil, int64(42)}}}
	ts := Probe{Status: facts.StatusOK, Columns: facts.TablespaceColumns, Rows: [][]any{{nil, nil, int64(84)}}}
	var b bytes.Buffer
	if err := writeCapacity(&b, db, ts, false, false); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), "\n  - ") != 2 {
		t.Fatal(b.String())
	}
}

func TestSpaceDiskEscapedAlignment(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	disk := facts.SpaceDisk{Status: facts.StatusOK, Rows: []facts.Mount{
		{MountPoint: "/a\x1b", Kind: "data_directory", Path: "/数据\u202e", Disk: facts.Disk{FSID: "a", UsedBytes: 10, AvailBytes: 90, TotalBytes: 100}},
		{MountPoint: "/b", Kind: "wal", Path: "/wal", Disk: facts.Disk{FSID: "b", UsedBytes: 1, AvailBytes: 99, TotalBytes: 100}},
	}}
	var b bytes.Buffer
	if err := writeSpaceDisk(&b, disk, Probe{}, Probe{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `/a\x1b`) || !strings.Contains(b.String(), `/数据\u202e`) {
		t.Fatal(b.String())
	}
	var header string
	rows := 0
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.HasSuffix(line, "USE") {
			header = line
		}
		if !strings.HasSuffix(line, "%") {
			continue
		}
		rows++
		for _, col := range []string{"USED", "SIZE", "FREE", "USE"} {
			end := strings.LastIndex(header, col) + len(col)
			// The values after PATHS are ASCII. Compare offsets from the right edge.
			offset := len(line) - (len(header) - end)
			if displayWidth(line) != len(header) || offset <= 0 || line[offset-1] == ' ' || offset < len(line) && line[offset] != ' ' {
				t.Fatalf("%s misaligned:\n%s", col, b.String())
			}
		}
	}
	if rows != 2 {
		t.Fatal(b.String())
	}
}
