package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type StatusSignals struct {
	Disk    facts.SpaceDisk
	Sync    facts.ReplSync
	Slots   facts.SlotList
	Archive facts.ArchiveStatus
	Lock    facts.StatusLockWait
}

// SpaceDisk preserves completed mounts even if inspecting sys_wal fails.
func statusDisks(m facts.SpaceDisk) (facts.InstDisk, facts.InstDisk) {
	data := facts.InstDisk{Status: m.Status, Reason: m.Reason}
	wal := data
	if m.Status == facts.StatusNotApplicable {
		return data, wal
	}
	var other *facts.Disk
	for j := range m.Rows {
		mount := &m.Rows[j]
		switch mount.Kind {
		case "data_directory":
			data = facts.InstDisk{Status: facts.StatusOK, Rows: []facts.Disk{mount.Disk}}
		case "wal":
			other = &mount.Disk
		}
	}
	if other == nil || other.FSID == "" || len(data.Rows) == 0 || data.Rows[0].FSID == "" {
		if wal.Status == facts.StatusOK {
			wal.Status = facts.StatusSkipped
			wal.Reason = "filesystem identity unavailable"
		}
	} else if other.FSID == data.Rows[0].FSID {
		wal = facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "same filesystem as data_directory"}
	} else {
		wal = facts.InstDisk{Status: facts.StatusOK, Rows: []facts.Disk{*other}}
	}
	return data, wal
}

func (s StatusSignals) addTo(rep *report.Report, wal facts.InstDisk, down facts.ReplDownstreams, oldest facts.Wait) {
	rep.AddProbe(facts.StatusWALDiskID, wal.Status, wal.Reason, facts.DiskColumns, rows(wal.Rows), 0)
	rep.AddProbe(facts.ReplSyncID, s.Sync.Status, s.Sync.Reason, facts.ReplSyncColumns, rows(s.Sync.Rows), 0)
	if s.Sync.Status == facts.StatusOK && len(s.Sync.Rows) > 0 && s.Sync.Rows[0].StandbyNames != nil {
		if need, _, _, ok := rule.SyncNames(*s.Sync.Rows[0].StandbyNames); ok && need > 0 && down.Status == facts.StatusOK && len(down.Redacted()) == 0 {
			rep.SetProbeMeta(facts.ReplSyncID, map[string]any{"required": need, "available": len(rule.SyncStreaming(down))})
		}
	}
	rep.AddProbe(facts.SlotListID, s.Slots.Status, s.Slots.Reason, facts.SlotColumns, rows(s.Slots.Rows), 0)
	// Preserve archive.status column positions without publishing command text.
	var archive [][]any
	for _, a := range s.Archive.Rows {
		a.Command = nil
		archive = append(archive, a.Row())
	}
	rep.AddProbe(facts.ArchiveStatusID, s.Archive.Status, s.Archive.Reason, facts.ArchiveStatusColumns, archive, 0)
	if oldest.OldestXactS != nil {
		rep.SetProbeMeta(facts.WaitSummaryID, map[string]any{"oldest_xact_s": *oldest.OldestXactS, "oldest_xact_state": oldest.State})
	}
	l := s.Lock
	rep.AddProbe(facts.StatusLockWaitID, l.Status, l.Reason, []string{"max_wait_s", "covered", "total"}, [][]any{{l.MaxS, l.Covered, l.Total}}, 0)
}
