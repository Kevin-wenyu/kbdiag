package scenario

import (
	"context"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// InstSummarySources supplies one function per unique probe. Callers bind
// their existing probe functions and connection; nil sources remain skipped.
type InstSummarySources struct {
	Info    func(context.Context) facts.InstInfo
	Params  func(context.Context) facts.ParamsChanged
	License func(context.Context) facts.LicenseInfo
}

func CollectInstSummary(ctx context.Context, s InstSummarySources) InstSummaryData {
	const reason = "not collected: total budget exhausted, cancelled, or source unavailable"
	return InstSummaryData{
		Info:    summaryCollect(ctx, s.Info, facts.InstInfo{Status: facts.StatusSkipped, Reason: reason}),
		Params:  summaryCollect(ctx, s.Params, facts.ParamsChanged{Status: facts.StatusSkipped, Reason: reason}),
		License: summaryCollect(ctx, s.License, facts.LicenseInfo{Status: facts.StatusSkipped, Reason: reason}),
	}
}
