package report

import (
	"fmt"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// walView is the wal text layout (plan 2026-09-27 appendix B.14): where
// WAL is, how much sys_wal holds, then everything that keeps it here.
type walView struct {
	p facts.WALPosition
	w facts.SpaceWAL
	s facts.SlotList
	a facts.ArchiveReady
}

func (r *Report) SetWAL(p facts.WALPosition, w facts.SpaceWAL, s facts.SlotList, a facts.ArchiveReady) {
	v := &walView{p: p, w: w, s: s, a: a}
	r.layout = func(r *Report, w io.Writer) error { return v.write(r, w) }
}

func (v *walView) write(r *Report, w io.Writer) error {
	if v.p.Status != facts.StatusOK || len(v.p.Rows) == 0 {
		writeNotOKAs(w, "position", v.p.Status, v.p.Reason)
	} else {
		p := v.p.Rows[0]
		lsn := "lsn"
		if p.InRecovery {
			lsn = "replayed" // a standby has no insert position
		}
		kv := [][2]string{{lsn, cell(p.LSN)}}
		if p.WALFile != nil {
			kv = append(kv, [2]string{"file", escapeControl(*p.WALFile)})
		}
		fmt.Fprintln(w, "\nposition")
		writeKV(w, 0, kv)
	}
	if v.w.Status != facts.StatusOK || len(v.w.Rows) == 0 {
		writeNotOKAs(w, "sys_wal", v.w.Status, v.w.Reason)
	} else {
		x := v.w.Rows[0]
		fmt.Fprintln(w, "\nsys_wal")
		writeKV(w, 0, [][2]string{{"usage", fmt.Sprintf("%s, %s", plural(int(x.Files), "file", "files"), size(float64(x.Bytes)))}})
	}
	var kv [][2]string
	if v.w.Status == facts.StatusOK && len(v.w.Rows) > 0 {
		x := v.w.Rows[0]
		if x.MaxWALSizeBytes != nil {
			kv = append(kv, [2]string{"max_wal_size", size(float64(*x.MaxWALSizeBytes))})
		}
		if x.WALKeepBytes != nil {
			keep := size(float64(*x.WALKeepBytes))
			if x.WALSegmentBytes != nil && *x.WALSegmentBytes > 0 {
				keep += fmt.Sprintf("  (%d x %s)", *x.WALKeepBytes / *x.WALSegmentBytes, size(float64(*x.WALSegmentBytes)))
			}
			kv = append(kv, [2]string{"wal_keep_segments", keep})
		}
	}
	var hasSlots bool
	var hasInactiveSlot bool
	if v.s.Status != facts.StatusOK {
		kv = append(kv, [2]string{"slots", "? (" + string(v.s.Status) + ")"})
	} else if len(v.s.Rows) == 0 {
		kv = append(kv, [2]string{"slots", "none"})
	} else {
		hasSlots = true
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
		line := fmt.Sprintf("%d .ready %s waiting", readyWaiting, map[bool]string{true: "file", false: "files"}[readyWaiting == 1])
		kv = append(kv, [2]string{"archiving", line})
	} else {
		kv = append(kv, [2]string{"archiving", "? (" + string(v.a.Status) + ")"})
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
			kv = append(kv, [2]string{"largest slot span", escapeControl(largest.Name) + " " + size(float64(max(0, *largest.RetainedWALBytes)))})
		}
		if readyWaiting > 0 && v.a.Rows[0].OldestReadyAgeS != nil {
			kv = append(kv, [2]string{"oldest ready", ago(v.a.Rows[0].OldestReadyAgeS)})
		}
	}
	fmt.Fprintln(w, "\nwhat keeps WAL here\n  Slot ranges and pending archives can overlap. Do not sum them or add them to disk usage.")
	writeKV(w, 0, kv)
	if hasSlots {
		fmt.Fprintf(w, "  slots (%d):\n", len(v.s.Rows))
		for _, s := range v.s.Rows {
			kept := "-"
			if s.RetainedWALBytes != nil {
				kept = size(max(0, float64(*s.RetainedWALBytes)))
			}
			state := "active"
			if !s.Active {
				state = "inactive"
			}
			fmt.Fprintf(w, "    %s: %s (%s), restart LSN %s\n", escapeControl(s.Name), kept, state, cell(s.RestartLSN))
		}
	}
	var nextLines [][2]string
	if hasInactiveSlot {
		nextLines = append(nextLines, [2]string{"kbdiag ha slots", "inspect inactive replication slot retaining WAL"})
	}
	if readyWaiting > 0 {
		nextLines = append(nextLines, [2]string{"kbdiag wal archive", "inspect pending .ready WAL archive files"})
	}
	if len(nextLines) > 0 {
		cmd, _ := r.formatNextCommand(nextLines[0][0])
		if cmd == "" {
			fmt.Fprintln(w, "next: # target database name contains unsupported characters; inspect raw identifiers with --json")
		} else {
			fmt.Fprintf(w, "next: %s  # %s\n", cmd, nextLines[0][1])
		}
		for _, n := range nextLines[1:] {
			cmd, _ := r.formatNextCommand(n[0])
			if cmd == "" {
				fmt.Fprintln(w, "  # target database name contains unsupported characters; inspect raw identifiers with --json")
			} else {
				fmt.Fprintf(w, "  %s  # %s\n", cmd, n[1])
			}
		}
	}
	return nil
}
