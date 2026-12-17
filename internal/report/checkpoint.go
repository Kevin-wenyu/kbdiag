package report

import (
	"fmt"
	"io"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// checkpointView is the wal checkpoint text layout (v2.5 constitution): the
// last checkpoint/restartpoint record with its redo position and timeline,
// aligned statistics, then the settings that shape them.
type checkpointView struct {
	s   facts.CheckpointStats
	l   facts.CheckpointLast
	set facts.CheckpointSettings
}

func (r *Report) SetCheckpoint(s facts.CheckpointStats, l facts.CheckpointLast, set facts.CheckpointSettings) {
	v := &checkpointView{s: s, l: l, set: set}
	r.constitution = v.write
}

func (v *checkpointView) write(r *Report, w io.Writer) error {
	width := termWidth(w)
	if err := writeConstitutionHeader(w, r, "wal checkpoint", width, r.missingProbes()); err != nil {
		return err
	}
	standby := r.Context.Role == "standby"
	if err := v.writeLast(w, standby); err != nil {
		return err
	}
	var commands []string
	requested, err := v.writeStatistics(w, standby)
	if err != nil {
		return err
	}
	if requested {
		commands = append(commands, "kbdiag wal")
	}
	if err := v.writeSettings(w); err != nil {
		return err
	}
	return writeConstitutionNext(w, r, commands, width, 4)
}

// writeLast renders LAST CHECKPOINT, or LAST RESTARTPOINT on a standby (the
// control-file record is still written by the primary).
func (v *checkpointView) writeLast(w io.Writer, standby bool) error {
	title := "LAST CHECKPOINT"
	if standby {
		title = "LAST RESTARTPOINT"
	}
	if err := viewSection(w, title); err != nil {
		return err
	}
	if v.l.Status != facts.StatusOK || len(v.l.Rows) == 0 {
		what := "checkpoint"
		if standby {
			what = "restartpoint"
		}
		return sessionLine(w, "  "+what+": "+statusReasonLine(v.l.Status, v.l.Reason))
	}
	l := v.l.Rows[0]
	items := []viewKVItem{}
	if standby {
		items = append(items, viewKVItem{Key: "origin", Value: "written by the primary"})
	}
	at := "-"
	if l.Time != nil {
		at = l.Time.Format(time.RFC3339)
		if l.AgeS != nil {
			if *l.AgeS < 0 {
				at += "  (clock skew: ahead of node clock)"
			} else {
				at += "  (" + duration(*l.AgeS) + " ago)"
			}
		}
	}
	items = append(items, viewKVItem{Key: "time", Value: at})
	redo := fullCell(l.RedoLSN)
	if l.RedoWALFile != nil {
		redo += "  (" + fullCell(*l.RedoWALFile) + ")"
		if tli, ok := parseWALFileTLI(*l.RedoWALFile); ok {
			redo += fmt.Sprintf("  checkpoint_tli=%d", tli)
		}
	}
	items = append(items, viewKVItem{Key: "redo", Value: redo})
	return writeViewKV(w, items)
}

// writeStatistics renders the counter window as aligned KV rows and reports
// whether the requested>timed / backend_fsyncs condition for a NEXT hint held.
func (v *checkpointView) writeStatistics(w io.Writer, standby bool) (bool, error) {
	if err := viewSection(w, "STATISTICS"); err != nil {
		return false, err
	}
	if v.s.Status != facts.StatusOK || len(v.s.Rows) == 0 {
		if err := sessionLine(w, "  statistics: "+statusReasonLine(v.s.Status, v.s.Reason)); err != nil {
			return false, err
		}
		return false, nil
	}
	b := v.s.Rows[0]
	since := "stats_reset unknown; rates unavailable"
	if b.StatsReset != nil {
		since = "stats_reset=" + b.StatsReset.Format(time.RFC3339)
		if b.StatsResetAgeS != nil {
			if *b.StatsResetAgeS < 0 {
				since += " (clock skew)"
			} else {
				since += " (" + duration(*b.StatsResetAgeS) + " ago)"
			}
		}
	}
	total := b.CheckpointsTimed + b.CheckpointsReq
	written := b.BuffersCheckpoint + b.BuffersClean + b.BuffersBackend
	// requested: WAL volume, CHECKPOINT, base backups, promotion,
	// CREATE/DROP DATABASE. A standby counts every restartpoint attempt,
	// one every 15s while no new checkpoint record has arrived, so its
	// counts are not restartpoints and have no meaningful share.
	checkpoints := fmt.Sprintf("%d: %d timed, %d requested (%s; requested covers WAL volume, CHECKPOINT, base backups, promotion)", total, b.CheckpointsTimed, b.CheckpointsReq, pct(b.CheckpointsReq, total))
	if standby {
		checkpoints = fmt.Sprintf("%d timed, %d requested restartpoint attempts", b.CheckpointsTimed, b.CheckpointsReq)
	}
	items := []viewKVItem{
		{Key: "window", Value: since},
		{Key: "checkpoints", Value: checkpoints},
		{Key: "write/sync", Value: execTime(b.CheckpointWriteS) + ", " + execTime(b.CheckpointSyncS)},
		// the third share includes relation extension, VACUUM and COPY
		// ring buffers and a standby's startup: large on an idle node too
		{Key: "buffers_written", Value: fmt.Sprintf("%d: checkpointer %d (%s), bgwriter %d (%s), backends and others %d (%s)", written,
			b.BuffersCheckpoint, pct(b.BuffersCheckpoint, written), b.BuffersClean, pct(b.BuffersClean, written), b.BuffersBackend, pct(b.BuffersBackend, written))},
		{Key: "buffers_alloc", Value: fmt.Sprint(b.BuffersAlloc)},
		{Key: "backend_fsyncs", Value: fmt.Sprint(b.BuffersBackendFsync)},
		{Key: "bgwriter_stops", Value: fmt.Sprintf("%d times at bgwriter_lru_maxpages", b.MaxwrittenClean)},
	}
	ratesValid := b.StatsReset != nil && b.StatsResetAgeS != nil && *b.StatsResetAgeS > 0 &&
		b.CheckpointsTimed >= 0 && b.CheckpointsReq >= 0 &&
		b.BuffersCheckpoint >= 0 && b.BuffersClean >= 0 && b.BuffersBackend >= 0 && b.BuffersAlloc >= 0
	if ratesValid {
		seconds := *b.StatsResetAgeS
		rateUnit := "checkpoints/s"
		if standby {
			rateUnit = "restartpoint attempts/s"
		}
		items = append(items,
			viewKVItem{Key: "avg_rates", Value: fmt.Sprintf("%.3f %s; %.3f timed/s; %.3f requested/s", float64(total)/seconds, rateUnit, float64(b.CheckpointsTimed)/seconds, float64(b.CheckpointsReq)/seconds)},
			viewKVItem{Key: "buffer_rates", Value: fmt.Sprintf("%.2f blocks/s written (checkpoint %.2f, bgwriter %.2f, backend %.2f); %.2f blocks/s allocated", float64(written)/seconds, float64(b.BuffersCheckpoint)/seconds, float64(b.BuffersClean)/seconds, float64(b.BuffersBackend)/seconds, float64(b.BuffersAlloc)/seconds)},
		)
	}
	if err := writeViewKV(w, items); err != nil {
		return false, err
	}
	if standby {
		if err := sessionLine(w, "  note: a standby counts every 15s restartpoint attempt while idle; counts are not restarts"); err != nil {
			return false, err
		}
	}
	if !ratesValid {
		if err := sessionLine(w, "  rates unavailable: statistics reset window unknown, non-positive, or negative counters"); err != nil {
			return false, err
		}
	}
	return b.CheckpointsReq > b.CheckpointsTimed || b.BuffersBackendFsync > 0, nil
}

func (v *checkpointView) writeSettings(w io.Writer) error {
	if err := viewSection(w, "SETTINGS"); err != nil {
		return err
	}
	if v.set.Status != facts.StatusOK || len(v.set.Rows) == 0 {
		return sessionLine(w, "  checkpoint.settings: "+statusReasonLine(v.set.Status, v.set.Reason))
	}
	s := v.set.Rows[0]
	return writeViewKV(w, []viewKVItem{
		{Key: "checkpoint_timeout", Value: duration(float64(s.TimeoutS))},
		{Key: "max_wal_size", Value: size(float64(s.MaxWALSizeBytes))},
		{Key: "checkpoint_completion_target", Value: fmt.Sprint(s.CompletionTarget)},
		{Key: "checkpoint_warning", Value: duration(float64(s.WarningS))},
		{Key: "log_checkpoints", Value: fullCell(s.LogCheckpoints)},
	})
}
