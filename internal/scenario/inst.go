package scenario

import (
	"cmp"
	"slices"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func Waits(c facts.Context, w facts.WaitSummary) *report.Report {
	rep := report.New("waits", c, rule.Waits(w))
	rep.AddProbe(facts.WaitSummaryID, w.Status, w.Reason, facts.WaitColumns, rows(w.Rows), 0)
	rep.AddRedacted(w.Redacted())
	rep.SetWaits(w)
	return rep
}

func Status(c facts.Context, i facts.InstInfo, d facts.InstDatabases, down facts.ReplDownstreams, u facts.InstUpstream, signals StatusSignals, license facts.LicenseInfo, replay facts.ReplReplay, waits facts.WaitSummary) *report.Report {
	n := facts.InstDownstreams{Status: down.Status, Reason: down.Reason}
	for _, row := range down.Rows {
		n.Rows = append(n.Rows, facts.Downstream{ApplicationName: row.ApplicationName, ClientAddr: row.ClientAddr, State: row.State, SyncState: row.SyncState})
	}
	disk, wal := statusDisks(signals.Disk)
	oldest, xact := rule.OldestXact(waits)
	l := signals.Lock
	na := facts.StatusNotApplicable
	rep := report.New("status", c, rule.Merge(
		rule.Display(len(d.Redacted())+len(n.Redacted()) > 0),
		rule.Status(i, d, n, u), rule.StatusDisk(disk), rule.License(license), rule.Waits(waits),
		rule.StatusWALDisk(wal), rule.Repl(down, signals.Sync, facts.InstUpstream{Status: na}, replay),
		xact, rule.Slots(signals.Slots), rule.Archive(signals.Archive, c.Role),
		rule.Display(l.Status == facts.StatusOK && (l.MaxS == nil || l.Covered < l.Total), l.Status)))
	rep.AddProbe(facts.InstInfoID, i.Status, i.Reason, facts.InfoColumns, rows(i.Rows), 0)
	rep.AddProbe(facts.InstDatabasesID, d.Status, d.Reason, facts.DatabaseColumns, rows(d.Rows), 0)
	rep.AddProbe(facts.InstDownstreamsID, n.Status, n.Reason, facts.DownstreamsColumns, rows(n.Rows), 0)
	rep.AddProbe(facts.InstUpstreamID, u.Status, u.Reason, facts.UpstreamColumns, rows(u.Rows), 0)
	rep.AddProbe(facts.InstDiskID, disk.Status, disk.Reason, facts.DiskColumns, rows(disk.Rows), 0)
	rep.AddProbe(facts.LicenseInfoID, license.Status, license.Reason, facts.LicenseInfoColumns, rows(license.Rows), 0)
	rep.AddProbe(facts.ReplReplayID, replay.Status, replay.Reason, facts.ReplReplayColumns, rows(replay.Rows), 0)
	rep.AddProbe(facts.WaitSummaryID, waits.Status, waits.Reason, facts.WaitColumns, rows(waits.Rows), 0)
	rep.AddProbe(facts.ReplDownstreamsID, down.Status, down.Reason, facts.ReplDownstreamColumns, rows(down.Rows), 0)
	signals.addTo(rep, wal, down, oldest)
	rep.SetStatusActivity(waits.Rows)
	rep.AddRedacted(waits.Redacted())
	rep.AddRedacted(d.Redacted())
	rep.AddRedacted(n.Redacted())
	rep.AddRedacted(down.Redacted())
	rep.AddRedacted(u.Redacted())
	return rep
}

func Slots(c facts.Context, l facts.SlotList) *report.Report {
	rep := report.New("slots", c, rule.Slots(l))
	rep.AddProbe(facts.SlotListID, l.Status, l.Reason, facts.SlotColumns, rows(l.Rows), 0)
	rep.SetSlots(l)
	return rep
}

func Space(c facts.Context, d facts.InstDatabases, t facts.SpaceTablespaces, w facts.SpaceWAL, disk facts.SpaceDisk) *report.Report {
	rep := report.New("space", c, rule.Space(d, t, w, disk))
	rep.AddProbe(facts.SpaceDiskID, disk.Status, disk.Reason, facts.SpaceDiskColumns, rows(disk.Rows), 0)
	rep.AddProbe(facts.SpaceWALID, w.Status, w.Reason, facts.WALColumns, rows(w.Rows), 0)
	rep.AddProbe(facts.InstDatabasesID, d.Status, d.Reason, facts.DatabaseColumns, rows(d.Rows), 0)
	rep.AddProbe(facts.SpaceTablespacesID, t.Status, t.Reason, facts.TablespaceColumns, rows(t.Rows), 0)
	rep.AddRedacted(d.Redacted())
	rep.AddRedacted(t.Redacted())
	rep.SetSpace(disk)
	return rep
}

func sizeOrder(a, b *int64) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	return cmp.Compare(*b, *a)
}
func SpaceDatabases(c facts.Context, d facts.InstDatabases, name string, limit int) *report.Report {
	d.Rows = slices.Clone(d.Rows)
	slices.SortStableFunc(d.Rows, func(a, b facts.Database) int { return sizeOrder(a.SizeBytes, b.SizeBytes) })
	if name != "" {
		d.Rows = slices.DeleteFunc(d.Rows, func(v facts.Database) bool { return v.Datname != name })
	}
	return spaceList(c, "space.db", facts.InstDatabasesID, d.Status, d.Reason, facts.DatabaseColumns, rows(d.Rows), d.Redacted(), name, limit)
}
func SpaceTablespaces(c facts.Context, t facts.SpaceTablespaces, name string, limit int) *report.Report {
	t.Rows = slices.Clone(t.Rows)
	slices.SortStableFunc(t.Rows, func(a, b facts.Tablespace) int { return sizeOrder(a.SizeBytes, b.SizeBytes) })
	if name != "" {
		t.Rows = slices.DeleteFunc(t.Rows, func(v facts.Tablespace) bool { return v.Name != name })
	}
	return spaceList(c, "space.tablespace", facts.SpaceTablespacesID, t.Status, t.Reason, facts.TablespaceColumns, rows(t.Rows), t.Redacted(), name, limit)
}
func spaceList(c facts.Context, cmd, id string, st facts.Status, reason string, cols []string, data [][]any, hidden []facts.Redaction, name string, limit int) *report.Report {
	if st == facts.StatusOK && name != "" && len(data) == 0 {
		st = facts.StatusSkipped
		reason = "target absent or not visible"
	}
	r := report.New(cmd, c, rule.Display(len(hidden) > 0, st))
	r.AddProbe(id, st, reason, cols, data, limit)
	r.AddRedacted(hidden)
	r.SetSpaceListTarget(id, name)
	return r
}
