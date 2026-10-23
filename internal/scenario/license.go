package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func License(c facts.Context, i facts.LicenseInfo) *report.Report {
	rep := report.New("license", c, rule.License(i))
	rep.AddProbe(facts.LicenseInfoID, i.Status, i.Reason, facts.LicenseInfoColumns, rows(i.Rows), 0)
	rep.SetLicense(i)
	return rep
}
