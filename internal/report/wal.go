package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// walView is the wal / wal retention text layout (v2.5 constitution): the
// current position with its timeline, sys_wal usage and limits in one block,
// then what keeps WAL here (slots and pending archives, never summed).
type walView struct {
	p facts.WALPosition
	w facts.SpaceWAL
	s facts.SlotList
	a facts.ArchiveReady
}

func (r *Report) SetWAL(p facts.WALPosition, w facts.SpaceWAL, s facts.SlotList, a facts.ArchiveReady) {
	v := &walView{p: p, w: w, s: s, a: a}
	r.constitution = v.write
}

func (v *walView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	label := "wal"
	if r.Command == "wal.retention" {
		label = "wal retention"
	}
	if err := writeConstitutionHeader(w, r, label, width, r.missingProbes()); err != nil {
		return err
	}
	if err := v.writePosition(w); err != nil {
		return err
	}
	if err := v.writeSysWAL(w); err != nil {
		return err
	}
	commands, err := v.writeRetention(r, w)
	if err != nil {
		return err
	}
	return writeConstitutionNext(w, r, commands, width, 4)
}

func (v *walView) writePosition(w io.Writer) error {
	if v.p.Status != facts.StatusOK || len(v.p.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "POSITION"); err != nil {
		return err
	}
	p := v.p.Rows[0]
	lsnKey := "lsn"
	if p.InRecovery {
		lsnKey = "replayed" // a standby has no insert position
	}
	items := []viewKVItem{{Key: lsnKey, Value: fullCell(p.LSN)}}
	if p.WALFile != nil {
		value := fullCell(*p.WALFile)
		if tli, ok := parseWALFileTLI(*p.WALFile); ok {
			value += fmt.Sprintf("  current_tli=%d", tli)
		}
		items = append(items, viewKVItem{Key: "file", Value: value})
	}
	return writeViewKV(w, items)
}

func (v *walView) writeSysWAL(w io.Writer) error {
	if v.w.Status != facts.StatusOK || len(v.w.Rows) == 0 {
		return nil
	}
	if err := viewSection(w, "SYS_WAL"); err != nil {
		return err
	}
	x := v.w.Rows[0]
	items := []viewKVItem{{Key: "usage", Value: fmt.Sprintf("%s, %s", plural(int(x.Files), "file", "files"), size(float64(x.Bytes)))}}
	if x.MaxWALSizeBytes != nil {
		items = append(items, viewKVItem{Key: "max_wal_size", Value: size(float64(*x.MaxWALSizeBytes))})
	}
	if x.WALKeepBytes != nil {
		keep := size(float64(*x.WALKeepBytes))
		if x.WALSegmentBytes != nil && *x.WALSegmentBytes > 0 {
			keep += fmt.Sprintf("  (%d x %s)", *x.WALKeepBytes / *x.WALSegmentBytes, size(float64(*x.WALSegmentBytes)))
		}
		items = append(items, viewKVItem{Key: "wal_keep", Value: keep})
	}
	return writeViewKV(w, items)
}

// writeRetention renders the retention block and returns its NEXT commands.
func (v *walView) writeRetention(r *Report, w io.Writer) ([]string, error) {
	if v.s.Status != facts.StatusOK && (v.a.Status != facts.StatusOK || len(v.a.Rows) == 0) {
		return nil, nil
	}
	if err := viewSection(w, "RETENTION"); err != nil {
		return nil, err
	}
	if err := sessionLine(w, "  Slot spans and pending archives can overlap; do not sum them or add them to disk usage."); err != nil {
		return nil, err
	}
	var kv []viewKVItem
	var commands []string
	hasInactiveSlot := false
	if v.s.Status != facts.StatusOK {
		kv = append(kv, viewKVItem{Key: "slots", Value: "? (" + string(v.s.Status) + ")"})
	} else if len(v.s.Rows) == 0 {
		kv = append(kv, viewKVItem{Key: "slots", Value: "none"})
	} else {
		for _, s := range v.s.Rows {
			if !s.Active {
				hasInactiveSlot = true
				break
			}
		}
	}
	var readyWaiting int64
	if v.a.Status == facts.StatusOK && len(v.a.Rows) > 0 {
		readyWaiting = v.a.Rows[0].Ready
		line := fmt.Sprintf("%d .ready %s waiting, %d .done", readyWaiting, map[bool]string{true: "file", false: "files"}[readyWaiting == 1], v.a.Rows[0].Done)
		if readyWaiting > 0 && v.a.Rows[0].OldestReadyAgeS != nil {
			if *v.a.Rows[0].OldestReadyAgeS < 0 {
				line += "  (oldest clock skew)"
			} else {
				line += "  (oldest " + duration(*v.a.Rows[0].OldestReadyAgeS) + ")"
			}
		}
		kv = append(kv, viewKVItem{Key: "archiving", Value: line})
	} else if v.a.Status != facts.StatusOK {
		kv = append(kv, viewKVItem{Key: "archiving", Value: "? (" + string(v.a.Status) + ")"})
	}
	if err := writeViewKV(w, kv); err != nil {
		return nil, err
	}
	if v.s.Status == facts.StatusOK && len(v.s.Rows) > 0 {
		if err := sessionLine(w, fmt.Sprintf("  slots (%d):", len(v.s.Rows))); err != nil {
			return nil, err
		}
		var rows [][]string
		for _, s := range v.s.Rows {
			kept := "-"
			if s.RetainedWALBytes != nil {
				kept = size(max(0, float64(*s.RetainedWALBytes)))
			}
			state := "active"
			if !s.Active {
				state = "inactive"
			}
			rows = append(rows, []string{fullCell(s.Name), state, kept, fullCell(s.RestartLSN)})
		}
		if err := writeTableWithSublines(w, "    ", paletteFor(w),
			[]string{"SLOT", "STATE", "RETAINED", "RESTART_LSN"}, rows, nil,
			AlignLeft, AlignLeft, AlignRight, AlignLeft); err != nil {
			return nil, err
		}
	}
	if r.Command == "wal.retention" {
		var largest *facts.Slot
		for j := range v.s.Rows {
			s := &v.s.Rows[j]
			if s.RetainedWALBytes != nil && (largest == nil || *s.RetainedWALBytes > *largest.RetainedWALBytes) {
				largest = s
			}
		}
		if largest != nil {
			if err := sessionLine(w, "  largest slot span: "+fullCell(largest.Name)+" "+size(float64(max(0, *largest.RetainedWALBytes)))); err != nil {
				return nil, err
			}
			if largest.Name != "" && escapeControl(largest.Name) == largest.Name {
				commands = append(commands, "kbdiag ha slots "+shellQuote(largest.Name))
			}
		}
		if readyWaiting > 0 && v.a.Rows[0].OldestReadyAgeS != nil {
			oldest := ago(v.a.Rows[0].OldestReadyAgeS)
			if *v.a.Rows[0].OldestReadyAgeS < 0 {
				oldest = "clock skew"
			}
			if err := sessionLine(w, "  oldest .ready file: "+oldest); err != nil {
				return nil, err
			}
		}
	}
	if hasInactiveSlot {
		commands = append(commands, "kbdiag ha slots")
	}
	if readyWaiting > 0 {
		commands = append(commands, "kbdiag wal archive")
	}
	return commands, nil
}
