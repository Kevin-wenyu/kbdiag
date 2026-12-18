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
	r.constitution = func(r *Report, w io.Writer) error { return writeProfile(r, w, eval) }
}

func writeProfile(r *Report, w io.Writer, eval rule.ProfileEvaluation) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "status sample", width, r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, "WINDOW"); err != nil {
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

	if err := writeViewKV(w, []viewKVItem{
		{Key: "window", Value: durStr},
		{Key: "wal", Value: walStr},
		{Key: "settings", Value: setStr},
	}); err != nil {
		return err
	}

	// Database deltas (all databases, includes diagnostic sampling queries).
	if err := viewSection(w, "DATABASE DELTA"); err != nil {
		return err
	}
	if err := writeViewKV(w, []viewKVItem{{"scope", "all databases, includes diagnostic queries"}}); err != nil {
		return err
	}
	if eval.DBStatus != facts.StatusOK {
		if err := writeViewKV(w, []viewKVItem{{Key: "status", Value: string(eval.DBStatus)}}); err != nil {
			return err
		}
	} else if len(eval.DBDeltas) == 0 {
		if err := sessionLine(w, "  No database counters observed"); err != nil {
			return err
		}
	} else {
		var rows [][]string
		var subLines []string
		for _, d := range eval.DBDeltas {
			valid := "yes"
			if !d.Valid {
				valid = "no"
				if d.InvalidReason != nil {
					valid += " (" + escapeControl(*d.InvalidReason) + ")"
				}
			}
			connStr := fmt.Sprintf("%s/%s", optInt64(d.NumBackends), optInt64(d.PeakBackends))
			if !d.Valid {
				rows = append(rows, []string{escapeControl(d.Datname), valid, connStr, "-", "-", "-", "-", "-", "-"})
				subLines = append(subLines, "")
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
				tempStr = size(float64(*d.TempBytes))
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
				ioStr = execTime(tot)
			}
			rows = append(rows, []string{
				escapeControl(d.Datname),
				valid,
				connStr,
				cps,
				optInt64(d.XactRollback),
				hit,
				tempStr,
				optInt64(d.Deadlocks),
				ioStr,
			})
			subLines = append(subLines, fmt.Sprintf("    blks hit=%s read=%s  tup ret=%s fetch=%s ins=%s upd=%s del=%s  temp_files=%s  conflicts=%s",
				optInt64(d.BlksHit), optInt64(d.BlksRead),
				optInt64(d.TupReturned), optInt64(d.TupFetched),
				optInt64(d.TupInserted), optInt64(d.TupUpdated), optInt64(d.TupDeleted),
				optInt64(d.TempFiles), optInt64(d.Conflicts)))
		}
		if err := writeTableWithSublines(w, "  ", paletteFor(w),
			[]string{"DATABASE", "VALID", "CONN/PK", "COMMIT/S", "ROLLBK", "HIT%", "TEMP", "DEADLK", "IO_TIME"}, rows, subLines,
			AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
			return err
		}
	}

	// Wait samples (instance-wide, excluding self).
	if err := viewSection(w, "WAIT SAMPLES"); err != nil {
		return err
	}
	if err := writeViewKV(w, []viewKVItem{{"scope", "instance-wide, excl. self"}}); err != nil {
		return err
	}
	if eval.WaitsStatus != facts.StatusOK {
		if err := writeViewKV(w, []viewKVItem{{Key: "status", Value: string(eval.WaitsStatus)}}); err != nil {
			return err
		}
	} else {
		if len(eval.Waits) == 0 {
			if eval.MaskedWaitObs > 0 || eval.UntrackedWaitObs > 0 {
				if err := sessionLine(w, "  No visible active/waiting observations (unknown sessions observed)"); err != nil {
					return err
				}
			} else {
				if err := sessionLine(w, "  No active or waiting session observations recorded"); err != nil {
					return err
				}
			}
		} else {
			var rows [][]string
			for _, g := range eval.Waits {
				evt := "(no wait event)"
				if g.WaitEventType != nil {
					evt = identifierCell(g.WaitEventType) + ":" + identifierCell(g.WaitEvent)
				}
				ageStr := "-"
				if g.MaxWaitAgeS != nil {
					if *g.MaxWaitAgeS < 0 {
						ageStr = "clock skew"
					} else {
						ageStr = duration(*g.MaxWaitAgeS)
					}
				}
				rows = append(rows, []string{
					evt,
					identifierCell(g.State),
					fmt.Sprint(g.SampleObservations),
					fmt.Sprint(g.PeakSessions),
					ageStr,
				})
			}
			if err := writeTableWithSublines(w, "  ", paletteFor(w),
				[]string{"WAIT_EVENT", "STATE", "OBSERVATIONS", "PEAK", "MAX_AGE"}, rows, nil,
				AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight); err != nil {
				return err
			}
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
		if err := writeViewKV(w, []viewKVItem{{Key: "counted_only", Value: strings.Join(obsParts, ", ")}}); err != nil {
			return err
		}
	}

	var next []string
	if len(eval.Waits) > 0 {
		next = []string{"kbdiag session", "kbdiag sql top"}
	}
	return writeConstitutionNext(w, r, next, width, 4)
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
