package scenario

import (
	"context"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// HASummaryData is a fixed catalog/statistics whitelist, with no size scans or
// per-node connections. Downstreams is collected once and reused by Cluster.
type HASummaryData struct {
	Nodes       facts.ClusterNodes
	Events      facts.ClusterEvents
	ClusterSync facts.ClusterSyncs
	Downstreams facts.ReplDownstreams
	Sync        facts.ReplSync
	Upstream    facts.InstUpstream
	Replay      facts.ReplReplay
	Slots       facts.SlotList
	Position    facts.WALPosition
	WAL         facts.SpaceWAL
	Archive     facts.ArchiveStatus
	Ready       facts.ArchiveReady
}

func HASummary(c facts.Context, d HASummaryData) *report.Report {
	// Cluster needs the same sender fields as Repl; do not query inst.downstreams.
	ds := facts.InstDownstreams{Status: d.Downstreams.Status, Reason: d.Downstreams.Reason}
	for _, x := range d.Downstreams.Rows {
		ds.Rows = append(ds.Rows, facts.Downstream{ApplicationName: x.ApplicationName, ClientAddr: x.ClientAddr, State: x.State, SyncState: x.SyncState})
	}
	cluster := Cluster(c, d.Nodes, d.Events, ds, d.ClusterSync)
	delete(cluster.Data, facts.InstDownstreamsID)
	for i := range cluster.Findings {
		for j := range cluster.Findings[i].Evidence {
			if cluster.Findings[i].Evidence[j].ProbeID == facts.InstDownstreamsID {
				cluster.Findings[i].Evidence[j].ProbeID = facts.ReplDownstreamsID
			}
		}
	}
	out := mergeDomainSummary("ha.summary", c, cluster,
		Repl(c, d.Downstreams, d.Sync, d.Upstream, d.Replay), Slots(c, d.Slots),
		WAL(c, d.Position, d.WAL, d.Slots, d.Ready), Archive(c, d.Archive, d.Ready))
	out.SetHASummary()
	return out
}

// mergeDomainSummary reuses judgments and evidence verbatim. It never recreates
// thresholds or calls SQL; shared probe IDs occupy a single output entry.
func mergeDomainSummary(command string, c facts.Context, parts ...*report.Report) *report.Report {
	out := report.New(command, c, rule.Result{Verdict: rule.VerdictOK})
	var verdicts []rule.Result
	seen := map[report.Redacted]bool{}
	for _, part := range parts {
		result := rule.Result{Verdict: part.Verdict}
		for _, f := range part.Findings {
			result.Findings = append(result.Findings, rule.Finding{Level: f.Level})
		}
		verdicts = append(verdicts, result)
		out.Findings = append(out.Findings, part.Findings...)
		for id, p := range part.Data {
			if p.Status == "" {
				p.Status = facts.StatusSkipped
				reason := "source unavailable"
				p.Reason = &reason
			}
			out.Data[id] = p
		}
		for _, r := range part.Redacted {
			if !seen[r] {
				out.Redacted = append(out.Redacted, r)
				seen[r] = true
			}
		}
	}
	out.Verdict = rule.Merge(verdicts...).Verdict
	// Bounded text must surface failures before metadata warnings.
	sort.SliceStable(out.Findings, func(i, j int) bool {
		return out.Findings[i].Level == rule.LevelFAIL && out.Findings[j].Level != rule.LevelFAIL
	})
	for _, p := range out.Data {
		if p.Status != facts.StatusOK && p.Status != facts.StatusNotApplicable && out.Verdict == rule.VerdictOK {
			out.Verdict = rule.VerdictUNKNOWN
		}
	}
	// A successful singleton query without its row cannot establish health.
	// Lists such as slots, events, senders and the standby receiver may be empty.
	for _, id := range []string{facts.InstInfoID, facts.LicenseInfoID, facts.ReplSyncID, facts.ReplReplayID, facts.WALPositionID, facts.SpaceWALID, facts.ArchiveStatusID, facts.ArchiveReadyID, facts.VacuumSettingsID, facts.FreezeLimitsID, facts.CheckpointStatsID, facts.CheckpointLastID, facts.CheckpointSettingsID} {
		if p, exists := out.Data[id]; exists && p.Status == facts.StatusOK && len(p.Rows) == 0 && out.Verdict == rule.VerdictOK {
			out.Verdict = rule.VerdictUNKNOWN
		}
	}
	return out
}

// summaryCollect calls each source at most once, respecting the caller's total
// context budget. There is no hidden goroutine, retry, or additional connection.
func summaryCollect[T any](ctx context.Context, source func(context.Context) T, skipped T) T {
	if ctx.Err() != nil || source == nil {
		return skipped
	}
	return source(ctx)
}
