package scenario

import (
	"context"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// MaintSummarySources supplies one function per unique probe. Callers bind
// their existing probe functions and connection; nil sources remain skipped.
type MaintSummarySources struct {
	VacuumTables       func(context.Context) facts.VacuumTables
	Progress           func(context.Context) facts.VacuumProgress
	Settings           func(context.Context) facts.VacuumSettings
	Databases          func(context.Context) facts.FreezeDatabases
	Tables             func(context.Context) facts.FreezeTables
	Limits             func(context.Context) facts.FreezeLimits
	CheckpointStats    func(context.Context) facts.CheckpointStats
	CheckpointLast     func(context.Context) facts.CheckpointLast
	CheckpointSettings func(context.Context) facts.CheckpointSettings
}

func CollectMaintSummary(ctx context.Context, s MaintSummarySources) MaintSummaryData {
	const reason = "not collected: total budget exhausted, cancelled, or source unavailable"
	return MaintSummaryData{
		VacuumTables:       summaryCollect(ctx, s.VacuumTables, facts.VacuumTables{Status: facts.StatusSkipped, Reason: reason}),
		Progress:           summaryCollect(ctx, s.Progress, facts.VacuumProgress{Status: facts.StatusSkipped, Reason: reason}),
		Settings:           summaryCollect(ctx, s.Settings, facts.VacuumSettings{Status: facts.StatusSkipped, Reason: reason}),
		Databases:          summaryCollect(ctx, s.Databases, facts.FreezeDatabases{Status: facts.StatusSkipped, Reason: reason}),
		Tables:             summaryCollect(ctx, s.Tables, facts.FreezeTables{Status: facts.StatusSkipped, Reason: reason}),
		Limits:             summaryCollect(ctx, s.Limits, facts.FreezeLimits{Status: facts.StatusSkipped, Reason: reason}),
		CheckpointStats:    summaryCollect(ctx, s.CheckpointStats, facts.CheckpointStats{Status: facts.StatusSkipped, Reason: reason}),
		CheckpointLast:     summaryCollect(ctx, s.CheckpointLast, facts.CheckpointLast{Status: facts.StatusSkipped, Reason: reason}),
		CheckpointSettings: summaryCollect(ctx, s.CheckpointSettings, facts.CheckpointSettings{Status: facts.StatusSkipped, Reason: reason}),
	}
}
