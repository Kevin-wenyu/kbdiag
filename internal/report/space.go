package report

import (
	"fmt"
	"io"
	"math"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

func (r *Report) SetSpace(d facts.SpaceDisk) {
	r.constitution = func(r *Report, w io.Writer) error {
		if err := writeConstitutionHeader(w, r, "space", termWidth(w), r.missingProbes()); err != nil {
			return err
		}
		wal, ts := r.Data[facts.SpaceWALID], r.Data[facts.SpaceTablespacesID]
		if err := writeSpaceDisk(w, d, ts, wal); err != nil {
			return err
		}
		if wal.Status == facts.StatusOK && len(wal.Rows) > 0 {
			if err := writeWAL(w, wal.rows()[0]); err != nil {
				return err
			}
		}
		if err := writeCapacity(w, r.Data[facts.InstDatabasesID], ts,
			r.hasRedactedField(facts.InstDatabasesID, "size_bytes"),
			r.hasRedactedField(facts.SpaceTablespacesID, "size_bytes")); err != nil {
			return err
		}
		return writeConstitutionNext(w, r, []string{"kbdiag object table" + r.viewDBArg()}, termWidth(w), 4)
	}
}

func (r *Report) viewDBArg() string {
	if r.targetContext().Endpoint != "" {
		return ""
	}
	return dbScopeArg(r.Context.Database)
}

func (r *Report) SetSpaceList(id string) {
	r.SetSpaceListTarget(id, "")
}

func (r *Report) SetSpaceListTarget(id, target string) {
	r.constitution = func(r *Report, w io.Writer) error {
		cmd := "space tablespace"
		if id == facts.InstDatabasesID {
			cmd = "space db"
		}
		if err := writeConstitutionHeader(w, r, cmd, termWidth(w), r.missingProbes()); err != nil {
			return err
		}
		db := r.Data[facts.InstDatabasesID]
		if err := writeCapacity(w, db, r.Data[facts.SpaceTablespacesID],
			r.hasRedactedField(facts.InstDatabasesID, "size_bytes"),
			r.hasRedactedField(facts.SpaceTablespacesID, "size_bytes")); err != nil {
			return err
		}
		var next []string
		if id == facts.InstDatabasesID && target != "" && db.Status == facts.StatusOK && len(db.Rows) > 0 && escapeControl(target) == target {
			if row := db.firstRow(); row != nil && !isNil(row["size_bytes"]) {
				next = append(next, "kbdiag -d "+shellQuote(target)+" object table")
			}
		}
		next = append(next, "kbdiag space"+r.viewDBArg())
		return writeConstitutionNext(w, r, next, termWidth(w), 2)
	}
}

func (r *Report) hasRedactedField(probeID, field string) bool {
	for _, red := range r.Redacted {
		if red.ProbeID == probeID && red.Field == field {
			return true
		}
	}
	return false
}

func writeCapacity(w io.Writer, db, ts Probe, dbSizeRedacted, tsSizeRedacted bool) error {
	if db.Status == facts.StatusOK {
		if err := writeDatabases(w, db, dbSizeRedacted); err != nil {
			return err
		}
	}
	if ts.Status == facts.StatusOK {
		if err := viewSection(w, fmt.Sprintf("TABLESPACES  count=%d", len(ts.Rows))); err != nil {
			return err
		}
		var rows [][]string
		for _, row := range ts.rows() {
			loc := "(in data_directory)"
			if path, _ := row["location"].(*string); path != nil && *path != "" {
				loc = escapeControl(*path)
			}
			sz := bytesCell(row["size_bytes"])
			if isNil(row["size_bytes"]) && tsSizeRedacted {
				sz = "?"
			}
			rows = append(rows, []string{identifierCell(row["spcname"]), loc, sz})
		}
		if len(rows) > 0 {
			if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"NAME", "LOCATION", "SIZE"}, rows, nil,
				AlignLeft, AlignLeft, AlignRight); err != nil {
				return err
			}
		}
	}
	if n := db.Truncated + ts.Truncated; n > 0 {
		if err := sessionLine(w, fmt.Sprintf("  Shown rows only, %d omitted.", n)); err != nil {
			return err
		}
	}
	if db.Status == facts.StatusOK && ts.Status == facts.StatusOK {
		return sessionLine(w, "  Databases and tablespaces overlap. Do not add totals.")
	}
	return nil
}

func writeSpaceDisk(w io.Writer, d facts.SpaceDisk, ts, wal Probe) error {
	if err := viewSection(w, "DISK"); err != nil {
		return err
	}
	if d.Status == facts.StatusNotApplicable {
		if err := sessionLine(w, fmt.Sprintf("  incomplete: %s (%s)", d.Status, d.Reason)); err != nil {
			return err
		}
	}
	if len(d.Rows) == 0 {
		return sessionLine(w, "  Instance lower bound unavailable (0 filesystems).")
	}
	type filesystem struct {
		mounts            []facts.Mount
		bytes             float64
		measured, missing int
	}
	var groups []*filesystem
	byID := map[string]*filesystem{}
	paths := map[string]*filesystem{}
	var data, log *filesystem
	for _, m := range d.Rows {
		f := byID[m.FSID]
		if f == nil {
			f = &filesystem{}
			groups = append(groups, f)
			if m.FSID != "" {
				byID[m.FSID] = f
			}
		}
		f.mounts = append(f.mounts, m)
		// Unknown identities never establish ownership, even for identical paths.
		if m.FSID == "" {
			continue
		}
		switch m.Kind {
		case "data_directory":
			data = f
		case "wal":
			log = f
		case "tablespace":
			paths[m.Path] = f
		}
	}
	unmapped := 0
	if ts.Status == facts.StatusOK {
		for _, row := range ts.rows() {
			f := data
			if path, _ := row["location"].(*string); path != nil && *path != "" {
				f = paths[*path]
			}
			if f == nil {
				unmapped++
				continue
			}
			if n, ok := number(row["size_bytes"]); ok {
				f.bytes += n
				f.measured++
			} else {
				f.missing++
			}
		}
	}
	walKnown := false
	if log != nil && wal.Status == facts.StatusOK && len(wal.Rows) > 0 {
		if n, ok := number(wal.rows()[0]["bytes"]); ok {
			log.bytes += n
			log.measured++
			walKnown = true
		}
	}
	var rows [][]string
	var notes []string
	for _, f := range groups {
		for j, m := range f.mounts {
			mount := m.MountPoint
			if mount == "" {
				mount = "?"
			}
			row := []string{escapeControl(mount), escapeControl(m.Kind + " " + m.Path), "", "", "", ""}
			if j == 0 {
				row[2], row[3], row[4] = size(float64(m.UsedBytes)), size(float64(m.TotalBytes)), size(float64(m.AvailBytes))
				row[5] = "-"
				if total := m.UsedBytes + m.AvailBytes; total > 0 {
					row[5] = fmt.Sprintf("%.0f%%", math.Round(100*float64(m.UsedBytes)/float64(total)))
				}
			}
			rows = append(rows, row)
			notes = append(notes, "")
		}
		value := "-"
		if f.measured > 0 {
			value = size(f.bytes)
		}
		note := "    Instance lower bound: " + value
		if f.missing > 0 || d.Status != facts.StatusOK || ts.Status != facts.StatusOK || !walKnown || unmapped > 0 || f.mounts[0].FSID == "" {
			note += "  partial"
			if f.missing > 0 {
				note += fmt.Sprintf(", missing sizes=%d", f.missing)
			}
			if f.mounts[0].FSID == "" {
				note += ", FSID unavailable"
			}
		}
		notes[len(notes)-1] = note
	}
	if err := writeTableWithSublines(w, "  ", paletteFor(w), []string{"MOUNT", "PATHS", "USED", "SIZE", "FREE", "USE"}, rows, notes,
		AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
		return err
	}
	if !walKnown || unmapped > 0 || ts.Status != facts.StatusOK {
		return sessionLine(w, fmt.Sprintf("  Incomplete mapping: unmapped tablespaces=%d, WAL included=%t", unmapped, walKnown))
	}
	return nil
}

func writeWAL(w io.Writer, row map[string]any) error {
	if err := viewSection(w, "WAL"); err != nil {
		return err
	}
	keep := bytesCell(row["wal_keep_bytes"])
	k, hasKeep := number(row["wal_keep_bytes"])
	if seg, ok := number(row["wal_segment_bytes"]); ok && seg > 0 && hasKeep {
		keep += fmt.Sprintf(" (%.0f x %s)", k/seg, size(seg))
	}
	files, _ := number(row["files"])
	if err := writeViewKV(w, []viewKVItem{
		{"sys_wal", fmt.Sprintf("%s  (%s)", bytesCell(row["bytes"]), plural(int(files), "file", "files"))},
		{"limits", "max_wal_size=" + bytesCell(row["max_wal_size_bytes"]) + "  wal_keep=" + keep},
	}); err != nil {
		return err
	}
	n, _ := number(row["bytes"])
	if m, ok := number(row["max_wal_size_bytes"]); ok && hasKeep && n > m+k {
		return sessionLine(w, "  Exceeds max_wal_size + wal_keep. Check kbdiag ha slots or kbdiag wal archive.")
	}
	return nil
}
