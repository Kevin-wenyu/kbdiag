package scenario

import (
	"context"
	"sort"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// CheckData is the bounded whitelist. No database/table size scans or per-object SQL.
type CheckData struct {
	Info        facts.InstInfo
	License     facts.LicenseInfo
	Disk        facts.SpaceDisk
	WAL         facts.SpaceWAL
	Downstreams facts.InstDownstreams
	Upstream    facts.InstUpstream
	Sync        facts.ReplSync
	Replay      facts.ReplReplay
	Slots       facts.SlotList
	Archive     facts.ArchiveStatus
	Ready       facts.ArchiveReady
	Databases   facts.FreezeDatabases
	Limits      facts.FreezeLimits
	Locks       facts.LockList
	Activity    facts.SessionActivity
	Prepared    facts.TxnPrepared
	Indexes     facts.ObjIndexes
}

// CheckSources supplies one collection function per unique probe, in priority order.
// Nil functions are explicitly skipped; cancellation never starts another probe.
type CheckSources struct {
	Info        func(context.Context) facts.InstInfo
	License     func(context.Context) facts.LicenseInfo
	Disk        func(context.Context) facts.SpaceDisk
	WAL         func(context.Context) facts.SpaceWAL
	Downstreams func(context.Context) facts.InstDownstreams
	Upstream    func(context.Context) facts.InstUpstream
	Sync        func(context.Context) facts.ReplSync
	Replay      func(context.Context) facts.ReplReplay
	Slots       func(context.Context) facts.SlotList
	Archive     func(context.Context) facts.ArchiveStatus
	Ready       func(context.Context) facts.ArchiveReady
	Databases   func(context.Context) facts.FreezeDatabases
	Limits      func(context.Context) facts.FreezeLimits
	Locks       func(context.Context) facts.LockList
	Activity    func(context.Context) facts.SessionActivity
	Prepared    func(context.Context) facts.TxnPrepared
	Indexes     func(context.Context) facts.ObjIndexes
}

func CollectCheck(ctx context.Context, p CheckSources) CheckData {
	var d CheckData
	reason := "not collected: total budget exhausted, cancelled, or source unavailable"
	d.Info = facts.InstInfo{Status: facts.StatusSkipped, Reason: reason}
	d.License = facts.LicenseInfo{Status: facts.StatusSkipped, Reason: reason}
	d.Disk = facts.SpaceDisk{Status: facts.StatusSkipped, Reason: reason}
	d.WAL = facts.SpaceWAL{Status: facts.StatusSkipped, Reason: reason}
	d.Downstreams = facts.InstDownstreams{Status: facts.StatusSkipped, Reason: reason}
	d.Upstream = facts.InstUpstream{Status: facts.StatusSkipped, Reason: reason}
	d.Sync = facts.ReplSync{Status: facts.StatusSkipped, Reason: reason}
	d.Replay = facts.ReplReplay{Status: facts.StatusSkipped, Reason: reason}
	d.Slots = facts.SlotList{Status: facts.StatusSkipped, Reason: reason}
	d.Archive = facts.ArchiveStatus{Status: facts.StatusSkipped, Reason: reason}
	d.Ready = facts.ArchiveReady{Status: facts.StatusSkipped, Reason: reason}
	d.Databases = facts.FreezeDatabases{Status: facts.StatusSkipped, Reason: reason}
	d.Limits = facts.FreezeLimits{Status: facts.StatusSkipped, Reason: reason}
	d.Locks = facts.LockList{Status: facts.StatusSkipped, Reason: reason}
	d.Activity = facts.SessionActivity{Status: facts.StatusSkipped, Reason: reason}
	d.Prepared = facts.TxnPrepared{Status: facts.StatusSkipped, Reason: reason}
	if ctx.Err() == nil && p.Info != nil {
		d.Info = p.Info(ctx)
	}
	if ctx.Err() == nil && p.License != nil {
		d.License = p.License(ctx)
	}
	if ctx.Err() == nil && p.Disk != nil {
		d.Disk = p.Disk(ctx)
	}
	if ctx.Err() == nil && p.WAL != nil {
		d.WAL = p.WAL(ctx)
	}
	if ctx.Err() == nil && p.Downstreams != nil {
		d.Downstreams = p.Downstreams(ctx)
	}
	if ctx.Err() == nil && p.Upstream != nil {
		d.Upstream = p.Upstream(ctx)
	}
	if ctx.Err() == nil && p.Sync != nil {
		d.Sync = p.Sync(ctx)
	}
	if ctx.Err() == nil && p.Replay != nil {
		d.Replay = p.Replay(ctx)
	}
	if ctx.Err() == nil && p.Slots != nil {
		d.Slots = p.Slots(ctx)
	}
	if ctx.Err() == nil && p.Archive != nil {
		d.Archive = p.Archive(ctx)
	}
	if ctx.Err() == nil && p.Ready != nil {
		d.Ready = p.Ready(ctx)
	}
	if ctx.Err() == nil && p.Databases != nil {
		d.Databases = p.Databases(ctx)
	}
	if ctx.Err() == nil && p.Limits != nil {
		d.Limits = p.Limits(ctx)
	}
	if ctx.Err() == nil && p.Locks != nil {
		d.Locks = p.Locks(ctx)
	}
	if ctx.Err() == nil && p.Activity != nil {
		d.Activity = p.Activity(ctx)
	}
	if ctx.Err() == nil && p.Prepared != nil {
		d.Prepared = p.Prepared(ctx)
	}
	d.Indexes = facts.ObjIndexes{Status: facts.StatusSkipped, Reason: reason}
	if ctx.Err() == nil && p.Indexes != nil {
		d.Indexes = p.Indexes(ctx)
	}
	return d
}

// Check composes rule findings, never command exit codes. Report data retains every
// collected probe (including missing ones) and a machine-readable domain matrix.
func Check(c facts.Context, d CheckData, th rule.Thresholds) *report.Report {
	rep := report.New("check", c, rule.Result{Verdict: rule.VerdictOK})
	rep.AddProbe(facts.InstInfoID, d.Info.Status, d.Info.Reason, facts.InfoColumns, rows(d.Info.Rows), 0)
	rep.AddProbe(facts.LicenseInfoID, d.License.Status, d.License.Reason, facts.LicenseInfoColumns, rows(d.License.Rows), 0)
	rep.AddProbe(facts.SpaceDiskID, d.Disk.Status, d.Disk.Reason, facts.SpaceDiskColumns, rows(d.Disk.Rows), 0)
	rep.AddProbe(facts.SpaceWALID, d.WAL.Status, d.WAL.Reason, facts.WALColumns, rows(d.WAL.Rows), 0)
	rep.AddProbe(facts.InstDownstreamsID, d.Downstreams.Status, d.Downstreams.Reason, facts.DownstreamsColumns, rows(d.Downstreams.Rows), 0)
	rep.AddProbe(facts.InstUpstreamID, d.Upstream.Status, d.Upstream.Reason, facts.UpstreamColumns, rows(d.Upstream.Rows), 0)
	rep.AddProbe(facts.ReplSyncID, d.Sync.Status, d.Sync.Reason, facts.ReplSyncColumns, rows(d.Sync.Rows), 0)
	rep.AddProbe(facts.ReplReplayID, d.Replay.Status, d.Replay.Reason, facts.ReplReplayColumns, rows(d.Replay.Rows), 0)
	rep.AddProbe(facts.SlotListID, d.Slots.Status, d.Slots.Reason, facts.SlotColumns, rows(d.Slots.Rows), 0)
	rep.AddProbe(facts.ArchiveStatusID, d.Archive.Status, d.Archive.Reason, facts.ArchiveStatusColumns, rows(d.Archive.Rows), 0)
	rep.AddProbe(facts.ArchiveReadyID, d.Ready.Status, d.Ready.Reason, facts.ArchiveReadyColumns, rows(d.Ready.Rows), 0)
	rep.AddProbe(facts.FreezeDatabasesID, d.Databases.Status, d.Databases.Reason, facts.FreezeDatabaseColumns, rows(d.Databases.Rows), 0)
	rep.AddProbe(facts.FreezeLimitsID, d.Limits.Status, d.Limits.Reason, facts.FreezeLimitColumns, rows(d.Limits.Rows), 0)
	rep.AddProbe(facts.LockListID, d.Locks.Status, d.Locks.Reason, facts.LockColumns, rows(d.Locks.Rows), 0)
	rep.AddProbe(facts.SessionActivityID, d.Activity.Status, d.Activity.Reason, facts.SessionColumns, rows(d.Activity.Rows), 0)
	rep.AddProbe(facts.TxnPreparedID, d.Prepared.Status, d.Prepared.Reason, facts.PreparedColumns, rows(d.Prepared.Rows), 0)
	rep.AddRedacted(d.Downstreams.Redacted())
	rep.AddRedacted(d.Upstream.Redacted())
	rep.AddRedacted(d.Locks.Redacted())
	rep.AddRedacted(d.Activity.Redacted())
	// Repl's sync rule needs only these already-collected walsender fields.
	downstreams := facts.ReplDownstreams{Status: d.Downstreams.Status, Reason: d.Downstreams.Reason}
	for _, x := range d.Downstreams.Rows {
		downstreams.Rows = append(downstreams.Rows, facts.Replica{ApplicationName: x.ApplicationName, ClientAddr: x.ClientAddr, State: x.State, SyncState: x.SyncState})
	}
	replication := rule.Repl(downstreams, d.Sync, d.Upstream, d.Replay)
	// Evidence must name the probe that was actually executed.
	for i := range replication.Findings {
		for j := range replication.Findings[i].Evidence {
			if replication.Findings[i].Evidence[j].ProbeID == facts.ReplDownstreamsID {
				replication.Findings[i].Evidence[j].ProbeID = facts.InstDownstreamsID
			}
		}
	}
	na := facts.StatusNotApplicable
	type domain struct {
		name, drill string
		ids         []string
		result      rule.Result
	}
	rep.AddProbe(facts.ObjIndexesID, d.Indexes.Status, d.Indexes.Reason, facts.ObjIndexColumns, rows(d.Indexes.Rows), 0)
	domains := []domain{
		{"connections", "kbdiag session", []string{facts.InstInfoID}, rule.Status(d.Info, facts.InstDatabases{Status: na}, facts.InstDownstreams{Status: na}, facts.InstUpstream{Status: na})},
		{"license", "kbdiag server license", []string{facts.LicenseInfoID}, rule.License(d.License)},
		{"disk", "kbdiag space", []string{facts.SpaceDiskID, facts.SpaceWALID}, rule.Space(facts.InstDatabases{Status: na}, facts.SpaceTablespaces{Status: na}, d.WAL, d.Disk)},
		{"replication", "kbdiag ha repl", []string{facts.InstDownstreamsID, facts.InstUpstreamID, facts.ReplSyncID, facts.ReplReplayID}, replication},
		{"slots", "kbdiag ha slots", []string{facts.SlotListID}, rule.Slots(d.Slots)},
		{"archive", "kbdiag wal archive", []string{facts.ArchiveStatusID, facts.ArchiveReadyID}, rule.Archive(d.Archive, c.Role)},
		{"freeze", "kbdiag maint freeze", []string{facts.FreezeDatabasesID, facts.FreezeLimitsID}, rule.FreezeWithCaps(d.Databases, d.Limits, c.Role, c.Caps.Is64BitXID())},
		{"locks", "kbdiag lock", []string{facts.LockListID}, rule.Locks(d.Locks, th)},
		{"txn", "kbdiag txn", []string{facts.SessionActivityID, facts.TxnPreparedID}, rule.Merge(rule.Txn(d.Activity, d.Prepared, th), rule.Sessions(d.Activity, th))},
		{"indexes", "kbdiag object index --invalid --all-schemas", []string{facts.ObjIndexesID}, rule.ObjIndexes(d.Indexes)},
	}
	var results []rule.Result
	var matrix [][]any
	for _, dom := range domains {
		status := "ok"
		var missing []string
		redacted := false
		for _, id := range dom.ids {
			p := rep.Data[id]
			if p.Status != facts.StatusOK && p.Status != facts.StatusNotApplicable {
				missing = append(missing, id+"="+string(p.Status))
				if status != "error" {
					status = string(p.Status)
				}
			}
			for _, r := range rep.Redacted {
				if r.ProbeID == id {
					redacted = true
				}
			}
		}
		if dom.name == "disk" && d.Disk.Status == facts.StatusNotApplicable {
			status = "not_applicable"
			missing = append(missing, "space.disk=not_applicable (requires local Unix socket)")
		}
		// Singleton probes cannot establish coverage with a missing row or a
		// NULL segment size, even when the query itself completed successfully.
		if dom.name == "connections" && d.Info.Status == facts.StatusOK && len(d.Info.Rows) == 0 {
			missing = append(missing, "inst.info=no row")
			status = "error"
		}
		if dom.name == "disk" {
			if d.Disk.Status == facts.StatusOK && len(d.Disk.Rows) == 0 {
				missing = append(missing, "space.disk=no rows")
				status = "error"
			}
			if d.WAL.Status == facts.StatusOK && (len(d.WAL.Rows) == 0 || d.WAL.Rows[0].WALSegmentBytes == nil || *d.WAL.Rows[0].WALSegmentBytes <= 0) {
				missing = append(missing, "space.wal=unknown segment size")
				if status == "ok" {
					status = "redacted"
				}
			}
		}
		if redacted {
			missing = append(missing, "redacted fields")
			if status == "ok" {
				status = "redacted"
			}
		}
		if len(missing) > 0 {
			dom.result = rule.Merge(dom.result, rule.Result{Verdict: rule.VerdictUNKNOWN})
		}
		summary := "no WARN/FAIL findings"
		if len(dom.result.Findings) > 0 {
			summary = dom.result.Findings[0].Symptom
		}
		if len(missing) > 0 {
			summary += "; missing: " + strings.Join(missing, ", ")
		}
		if dom.result.Verdict == rule.VerdictUNKNOWN && len(missing) == 0 {
			status = "redacted"
			summary = "incomplete evidence: rule cannot judge all fields"
		}
		results = append(results, dom.result)
		matrix = append(matrix, []any{dom.name, status, string(dom.result.Verdict), summary, dom.drill})
	}
	result := rule.Merge(results...)
	sort.SliceStable(result.Findings, func(i, j int) bool {
		return result.Findings[i].Level == rule.LevelFAIL && result.Findings[j].Level != rule.LevelFAIL
	})
	out := report.New("check", c, result)
	out.Data, out.Redacted = rep.Data, rep.Redacted
	out.AddProbe(report.CheckDomainsID, facts.StatusOK, "", report.CheckDomainColumns, matrix, 0)
	out.SetCheck()
	return out
}
