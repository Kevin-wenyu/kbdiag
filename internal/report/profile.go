package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// SetProfile attaches the minimalist aligned profile delta renderer.
func (r *Report) SetProfile(eval rule.ProfileEvaluation) {
	r.layout = func(r *Report, w io.Writer) error { return writeProfile(r, w, eval) }
}

func writeProfile(r *Report, w io.Writer, eval rule.ProfileEvaluation) error {
	pal := paletteFor(w)
	width := termWidth(w)

	if err := writeSection(w, pal, "WINDOW"); err != nil {
		return err
	}
	win := eval.Window
	durStr := fmt.Sprintf("%.1fs / %.1fs  (%d/%d samples, %s)",
		win.ElapsedS, win.RequestedDurationS, win.SamplesCompleted, win.SamplesRequested, win.Completion)
	if win.SamplesMissed > 0 {
		durStr = fmt.Sprintf("%.1fs / %.1fs  (%d/%d samples, %d missed, %s)",
			win.ElapsedS, win.RequestedDurationS, win.SamplesCompleted, win.SamplesRequested, win.SamplesMissed, win.Completion)
	}
	walStr := "unavailable"
	switch {
	case win.WALRole == "role_changed":
		walStr = "unavailable (role changed primary/standby mid-window)"
	case eval.WALErrorReason != "":
		walStr = fmt.Sprintf("unavailable (%s)", eval.WALErrorReason)
	case win.WALBytes != nil && win.WALBytesPerS != nil:
		kind := "generated"
		if win.WALRole == "standby" {
			kind = "replayed"
		}
		walStr = fmt.Sprintf("%s %s (%s/s, %s, instance-wide)", size(float64(*win.WALBytes)), kind, size(*win.WALBytesPerS), win.WALRole)
	case win.WALRole == "standby":
		walStr = "unavailable (standby replay LSN NULL or insufficient elapsed delta)"
	case win.WALRole == "primary":
		walStr = "unavailable (insufficient elapsed delta)"
	}
	setStr := fmt.Sprintf("track_activities=%s, track_counts=%s, track_io_timing=%s",
		orDashStr(win.TrackActivities), orDashStr(win.TrackCounts), orDashStr(win.TrackIOTiming))

	if err := writeKVBlock(w, "  ", []kvItem{
		{Key: "window", Value: durStr},
		{Key: "wal", Value: walStr},
		{Key: "settings", Value: setStr},
	}, width); err != nil {
		return err
	}

	// Database deltas (all databases, includes diagnostic sampling queries).
	if err := writeSection(w, pal, "DATABASE DELTA (all databases, includes diagnostic queries)"); err != nil {
		return err
	}
	if eval.DBStatus != facts.StatusOK {
		_ = writeKVBlock(w, "  ", []kvItem{{Key: "status", Value: string(eval.DBStatus)}, {Key: "reason", Value: eval.DBReason}}, width)
	} else if len(eval.DBDeltas) == 0 {
		fmt.Fprintln(w, "  No database counters observed")
	} else {
		cols := []TableCol{
			{Title: "database", Align: AlignLeft},
			{Title: "valid", Align: AlignLeft},
			{Title: "conn/pk", Align: AlignRight},
			{Title: "commit/s", Align: AlignRight},
			{Title: "rollbk", Align: AlignRight},
			{Title: "hit%", Align: AlignRight},
			{Title: "temp", Align: AlignRight},
			{Title: "deadlk", Align: AlignRight},
			{Title: "io_time", Align: AlignRight},
		}
		var rows [][]string
		for _, d := range eval.DBDeltas {
			valid := "yes"
			if !d.Valid {
				valid = "no"
				if d.InvalidReason != nil {
					valid += " (" + *d.InvalidReason + ")"
				}
			}
			connStr := fmt.Sprintf("%s/%s", optInt64(d.NumBackends), optInt64(d.PeakBackends))
			if !d.Valid {
				rows = append(rows, []string{d.Datname, valid, connStr, "-", "-", "-", "-", "-", "-"})
				continue
			}
			cps := "-"
			if win.ElapsedS > 0 && d.XactCommit != nil {
				cps = fmt.Sprintf("%.1f", float64(*d.XactCommit)/win.ElapsedS)
			}
			hit := "-"
			if d.HitRatio != nil {
				hit = fmt.Sprintf("%.1f%%", *d.HitRatio)
			}
			tempStr := "-"
			if d.TempBytes != nil {
				if *d.TempBytes == 0 {
					tempStr = "0"
				} else {
					tempStr = size(float64(*d.TempBytes))
				}
			}
			ioStr := "-"
			if d.BlkReadS != nil || d.BlkWriteS != nil {
				var tot float64
				if d.BlkReadS != nil {
					tot += *d.BlkReadS
				}
				if d.BlkWriteS != nil {
					tot += *d.BlkWriteS
				}
				ioStr = fmt.Sprintf("%.2fs", tot)
			}
			rows = append(rows, []string{
				d.Datname,
				valid,
				connStr,
				cps,
				optInt64(d.XactRollback),
				hit,
				tempStr,
				optInt64(d.Deadlocks),
				ioStr,
			})
		}
		if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
			return err
		}
	}

	// Wait samples (instance-wide, excluding self).
	if err := writeSection(w, pal, "WAIT SAMPLES (instance-wide, excl. self)"); err != nil {
		return err
	}
	if eval.WaitsStatus != facts.StatusOK {
		_ = writeKVBlock(w, "  ", []kvItem{{Key: "status", Value: string(eval.WaitsStatus)}, {Key: "reason", Value: eval.WaitsReason}}, width)
	} else {
		if len(eval.Waits) == 0 {
			if eval.MaskedWaitObs > 0 || eval.UntrackedWaitObs > 0 {
				fmt.Fprintln(w, "  No visible active/waiting observations (unknown sessions observed)")
			} else {
				fmt.Fprintln(w, "  No active or waiting session observations recorded")
			}
		} else {
			cols := []TableCol{
				{Title: "wait_event", Align: AlignLeft},
				{Title: "state", Align: AlignLeft},
				{Title: "observations", Align: AlignRight},
				{Title: "peak", Align: AlignRight},
				{Title: "max_age", Align: AlignRight},
			}
			var rows [][]string
			for _, g := range eval.Waits {
				evt := "(no wait event)"
				if g.WaitEventType != nil {
					evt = cell(g.WaitEventType) + ":" + cell(g.WaitEvent)
				}
				ageStr := "-"
				if g.MaxWaitAgeS != nil {
					ageStr = duration(*g.MaxWaitAgeS)
				}
				rows = append(rows, []string{
					evt,
					cell(g.State),
					fmt.Sprint(g.SampleObservations),
					fmt.Sprint(g.PeakSessions),
					ageStr,
				})
			}
			if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
				return err
			}
		}
		var obsParts []string
		if eval.IdleWaitObs > 0 {
			obsParts = append(obsParts, fmt.Sprintf("%d idle", eval.IdleWaitObs))
		}
		if eval.BackgroundWaitObs > 0 {
			obsParts = append(obsParts, fmt.Sprintf("%d background", eval.BackgroundWaitObs))
		}
		if eval.MaskedWaitObs > 0 {
			obsParts = append(obsParts, fmt.Sprintf("%d masked", eval.MaskedWaitObs))
		}
		if eval.UntrackedWaitObs > 0 {
			obsParts = append(obsParts, fmt.Sprintf("%d untracked", eval.UntrackedWaitObs))
		}
		if eval.FailedWaitSamples > 0 {
			obsParts = append(obsParts, fmt.Sprintf("%d failed samples", eval.FailedWaitSamples))
		}
		if len(obsParts) > 0 {
			_ = writeKVBlock(w, "  ", []kvItem{{Key: "counted_only", Value: strings.Join(obsParts, ", ")}}, width)
		}
	}

	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	var next []nextEntry
	for _, f := range r.Findings {
		for _, n := range f.Next {
			next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	if len(next) == 0 && len(eval.Waits) > 0 {
		next = append(next,
			nextEntry{Command: "kbdiag session", Note: "inspect live sessions"},
			nextEntry{Command: "kbdiag sql top", Note: "inspect cumulative SQL workload"},
		)
	}
	return writeNextSection(w, pal, r, next, width)
}

func optInt64(v *int64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(*v)
}

func orDashStr(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
