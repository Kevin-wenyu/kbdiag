package scenario

import (
	"context"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// HASummarySources supplies one function per unique probe. Callers bind
// their existing probe functions and connection; nil sources remain skipped.
type HASummarySources struct {
	Nodes       func(context.Context) facts.ClusterNodes
	Events      func(context.Context) facts.ClusterEvents
	ClusterSync func(context.Context, facts.ClusterNodes) facts.ClusterSyncs
	Downstreams func(context.Context) facts.ReplDownstreams
	Sync        func(context.Context) facts.ReplSync
	Upstream    func(context.Context) facts.InstUpstream
	Replay      func(context.Context) facts.ReplReplay
	Slots       func(context.Context) facts.SlotList
	Position    func(context.Context) facts.WALPosition
	WAL         func(context.Context) facts.SpaceWAL
	Archive     func(context.Context) facts.ArchiveStatus
	Ready       func(context.Context) facts.ArchiveReady
}

func CollectHASummary(ctx context.Context, s HASummarySources) HASummaryData {
	const reason = "not collected: total budget exhausted, cancelled, or source unavailable"
	nodes := summaryCollect(ctx, s.Nodes, facts.ClusterNodes{Status: facts.StatusSkipped, Reason: reason})
	var syncSource func(context.Context) facts.ClusterSyncs
	if s.ClusterSync != nil {
		syncSource = func(ctx context.Context) facts.ClusterSyncs { return s.ClusterSync(ctx, nodes) }
	}
	return HASummaryData{
		Nodes:       nodes,
		Events:      summaryCollect(ctx, s.Events, facts.ClusterEvents{Status: facts.StatusSkipped, Reason: reason}),
		ClusterSync: summaryCollect(ctx, syncSource, facts.ClusterSyncs{Status: facts.StatusSkipped, Reason: reason}),
		Downstreams: summaryCollect(ctx, s.Downstreams, facts.ReplDownstreams{Status: facts.StatusSkipped, Reason: reason}),
		Sync:        summaryCollect(ctx, s.Sync, facts.ReplSync{Status: facts.StatusSkipped, Reason: reason}),
		Upstream:    summaryCollect(ctx, s.Upstream, facts.InstUpstream{Status: facts.StatusSkipped, Reason: reason}),
		Replay:      summaryCollect(ctx, s.Replay, facts.ReplReplay{Status: facts.StatusSkipped, Reason: reason}),
		Slots:       summaryCollect(ctx, s.Slots, facts.SlotList{Status: facts.StatusSkipped, Reason: reason}),
		Position:    summaryCollect(ctx, s.Position, facts.WALPosition{Status: facts.StatusSkipped, Reason: reason}),
		WAL:         summaryCollect(ctx, s.WAL, facts.SpaceWAL{Status: facts.StatusSkipped, Reason: reason}),
		Archive:     summaryCollect(ctx, s.Archive, facts.ArchiveStatus{Status: facts.StatusSkipped, Reason: reason}),
		Ready:       summaryCollect(ctx, s.Ready, facts.ArchiveReady{Status: facts.StatusSkipped, Reason: reason}),
	}
}
