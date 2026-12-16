package report

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// spaceView is the space text layout (plan 2026-09-27 appendix B.1): the
// disks first (is one filling up), then WAL (the usual culprit), databases
// and tablespaces. Directories on one filesystem share a line.
type spaceView struct{ disk facts.SpaceDisk }

func (r *Report) SetSpace(d facts.SpaceDisk) {
	v := &spaceView{disk: d}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (v *spaceView) write(r *Report, w io.Writer) error {
	if err := v.writeDisk(w); err != nil {
		return err
	}
	fmt.Fprintln(w, "\ncapacity scope\n  Databases and tablespaces overlap. Do not add these totals.")
	for _, id := range []string{facts.SpaceWALID, facts.InstDatabasesID, facts.SpaceTablespacesID} {
		p := r.Data[id]
		if p.Status != facts.StatusOK {
			writeNotOK(w, strings.TrimPrefix(strings.TrimPrefix(id, "space."), "inst."), p)
			continue
		}
		var err error
		switch id {
		case facts.SpaceWALID:
			writeWAL(w, p)
		case facts.InstDatabasesID:
			err = writeDatabases(w, p, "databases")
		case facts.SpaceTablespacesID:
			err = writeTablespaces(w, p)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (v *spaceView) writeDisk(w io.Writer) error {
	if len(v.disk.Rows) == 0 {
		if v.disk.Status != facts.StatusOK {
			writeNotOKAs(w, "disk", v.disk.Status, v.disk.Reason)
		} else {
			fmt.Fprintln(w, "\ndisk: 0 filesystems")
		}
		return nil
	}
	type fs struct {
		holds []string
		d     facts.Disk
	}
	var order []string
	byID := map[string]*fs{}
	for _, m := range v.disk.Rows {
		id := m.FSID
		if id == "" { // no id: never merge
			id = "path:" + m.Path
		}
		f, ok := byID[id]
		if !ok {
			f = &fs{d: m.Disk}
			byID[id] = f
			order = append(order, id)
		}
		what := m.Kind
		if m.Path != "" {
			what += " " + escapeControl(m.Path)
		}
		if m.MountPoint != "" {
			what += " (mount " + escapeControl(m.MountPoint) + ")"
		} else {
			what += " (mount unknown)"
		}
		f.holds = append(f.holds, what)
	}
	fmt.Fprintln(w, "\ndisk")
	var kv [][2]string
	kv = append(kv, [2]string{"filesystems", fmt.Sprint(len(order))})
	if v.disk.Status != facts.StatusOK {
		status := string(v.disk.Status)
		if v.disk.Reason != "" {
			status += " (" + escapeControl(v.disk.Reason) + ")"
		}
		kv = append(kv, [2]string{"partial", status})
	}
	writeKV(w, 0, kv)
	var rows [][]string
	for _, id := range order {
		f := byID[id]
		use := "-"
		if f.d.UsedBytes+f.d.AvailBytes > 0 { // as df: of what non-root users can fill
			use = fmt.Sprintf("%.0f%%", math.Round(float64(f.d.UsedBytes)*100/float64(f.d.UsedBytes+f.d.AvailBytes)))
		}
		rows = append(rows, []string{
			domainASCII(strings.Join(f.holds, ", ")),
			domainASCII(size(float64(f.d.UsedBytes))),
			domainASCII(size(float64(f.d.TotalBytes))),
			domainASCII(size(float64(f.d.AvailBytes))),
			domainASCII(use),
		})
	}
	cols := []TableCol{
		{Title: "holds", Align: AlignLeft},
		{Title: "used", Align: AlignRight},
		{Title: "size", Align: AlignRight},
		{Title: "free", Align: AlignRight},
		{Title: "use", Align: AlignRight},
	}
	return writeAlignedTable(w, "  ", cols, rows, layoutWidth(w))
}

// writeWAL gives the settings WAL is measured against, and points at who
// else keeps it once it is past their sum: max_wal_size is soft, so only
// well beyond it is a hint worth giving.
func writeWAL(w io.Writer, p Probe) {
	for _, row := range p.rows() {
		files, _ := number(row["files"])
		bytes, _ := number(row["bytes"])
		fmt.Fprintln(w, "\nwal")
		kv := [][2]string{
			{"files", plural(int(files), "file", "files")},
			{"total_size", size(bytes)},
		}
		limit := 0.0
		hasMax, hasKeep := false, false
		if v, ok := number(row["max_wal_size_bytes"]); ok {
			kv = append(kv, [2]string{"max_wal_size", size(v)})
			limit += v
			hasMax = true
		}
		if v, ok := number(row["wal_keep_bytes"]); ok {
			keep := size(v)
			if seg, ok := number(row["wal_segment_bytes"]); ok && seg > 0 {
				keep += fmt.Sprintf("  (%.0f x %s)", v/seg, size(seg))
			}
			kv = append(kv, [2]string{"wal_keep", keep})
			limit += v
			hasKeep = true
		}
		writeKV(w, 0, kv)
		if hasMax && hasKeep && bytes > limit {
			fmt.Fprintln(w, "  note: exceeds max_wal_size + wal_keep; check kbdiag ha slots or kbdiag wal archive")
		}
	}
}

func writeTablespaces(w io.Writer, p Probe) error {
	fmt.Fprintln(w, "\ntablespaces")
	writeKV(w, 0, [][2]string{{"count", fmt.Sprint(len(p.Rows))}})
	if len(p.Rows) == 0 {
		return nil
	}
	var rows [][]string
	for _, row := range p.rows() {
		loc := "(in data_directory)"
		if !isNil(row["location"]) && cell(row["location"]) != "" {
			loc = escapeControl(*row["location"].(*string)) // a path: never cut
		}
		sz := "-"
		if v, ok := number(row["size_bytes"]); ok {
			sz = size(v)
		}
		rows = append(rows, []string{domainASCII(cell(row["spcname"])), domainASCII(loc), domainASCII(sz)})
	}
	cols := []TableCol{
		{Title: "name", Align: AlignLeft},
		{Title: "location", Align: AlignLeft},
		{Title: "size", Align: AlignRight},
	}
	return writeAlignedTable(w, "  ", cols, rows, layoutWidth(w))
}

func (r *Report) SetSpaceList(id string) {
	r.layout = func(r *Report, w io.Writer) error {
		p := r.Data[id]
		if p.Status != facts.StatusOK {
			writeNotOK(w, id, p)
			return nil
		}
		fmt.Fprintln(w, "\ncapacity scope\n  Databases and tablespaces overlap. Do not add these totals.")
		if p.Truncated > 0 {
			fmt.Fprintf(w, "  Shown rows only, %d omitted.\n", p.Truncated)
		}
		if id == facts.InstDatabasesID {
			return writeDatabases(w, p, "databases")
		}
		return writeTablespaces(w, p)
	}
}
