package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type InstSummaryData struct {
	Info    facts.InstInfo
	Params  facts.ParamsChanged
	License facts.LicenseInfo
}

// InstSummary uses Identify's full version and mode, without issuing another
// version/settings query. Only connection pressure, params and license are judged.
func InstSummary(c facts.Context, d InstSummaryData) *report.Report {
	na := facts.StatusNotApplicable
	info := report.New("inst", c, rule.Status(d.Info, facts.InstDatabases{Status: na}, facts.InstDownstreams{Status: na}, facts.InstUpstream{Status: na}))
	info.AddProbe(facts.InstInfoID, d.Info.Status, d.Info.Reason, facts.InfoColumns, rows(d.Info.Rows), 0)
	full := c.Caps.FullVersion
	if full == "" {
		full = c.Version
	}
	mode := c.Caps.DatabaseMode
	if mode == "" {
		mode = "unknown (not identified)"
	}
	info.AddProbe("inst.identity", facts.StatusOK, "", []string{"full_version", "server_version_num", "database_mode", "role"}, [][]any{{full, c.Caps.ServerVersionNum, mode, c.Role}}, 0)
	return mergeDomainSummary("inst.summary", c, info, Params(c, d.Params), License(c, d.License))
}
