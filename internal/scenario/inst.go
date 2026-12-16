package scenario

import (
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

func Status(c facts.Context, i facts.InstInfo, d facts.InstDatabases, down facts.ReplDownstreams, u facts.InstUpstream, disk facts.InstDisk, license facts.LicenseInfo, replay facts.ReplReplay, waits facts.WaitSummary) *report.Report {
	n := facts.InstDownstreams{Status: down.Status, Reason: down.Reason}
	for _, row := range down.Rows {
		n.Rows = append(n.Rows, facts.Downstream{ApplicationName: row.ApplicationName, ClientAddr: row.ClientAddr, State: row.State, SyncState: row.SyncState})
	}
	na := facts.StatusNotApplicable
	rep := report.New("status", c, rule.Merge(rule.Status(i, d, n, u), rule.StatusDisk(disk), rule.License(license), rule.Waits(waits),
		rule.Repl(facts.ReplDownstreams{Status: na}, facts.ReplSync{Status: na}, facts.InstUpstream{Status: na}, replay)))
	rep.AddProbe(facts.InstInfoID, i.Status, i.Reason, facts.InfoColumns, rows(i.Rows), 0)
	rep.AddProbe(facts.InstDatabasesID, d.Status, d.Reason, facts.DatabaseColumns, rows(d.Rows), 0)
	rep.AddProbe(facts.InstDownstreamsID, n.Status, n.Reason, facts.DownstreamsColumns, rows(n.Rows), 0)
	rep.AddProbe(facts.InstUpstreamID, u.Status, u.Reason, facts.UpstreamColumns, rows(u.Rows), 0)
	rep.AddProbe(facts.InstDiskID, disk.Status, disk.Reason, facts.DiskColumns, rows(disk.Rows), 0)
	rep.AddProbe(facts.LicenseInfoID, license.Status, license.Reason, facts.LicenseInfoColumns, rows(license.Rows), 0)
	rep.AddProbe(facts.ReplReplayID, replay.Status, replay.Reason, facts.ReplReplayColumns, rows(replay.Rows), 0)
	rep.AddProbe(facts.WaitSummaryID, waits.Status, waits.Reason, facts.WaitColumns, rows(waits.Rows), 0)
	rep.AddProbe(facts.ReplDownstreamsID, down.Status, down.Reason, facts.ReplDownstreamColumns, rows(down.Rows), 0)
	rep.SetStatusActivity(waits.Rows)
	rep.AddRedacted(waits.Redacted())
	rep.AddRedacted(d.Redacted())
	rep.AddRedacted(n.Redacted())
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
