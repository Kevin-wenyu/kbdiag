package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func SlotDetail(c facts.Context, target string, list facts.SlotList, detail facts.SlotDetail) *report.Report {
	detail.Target = target
	rep := report.New("slots", c, rule.SlotDrill(target, list, detail))
	rep.AddProbe(facts.SlotListID, list.Status, list.Reason, facts.SlotColumns, rows(list.Rows), 0)
	rep.AddProbe(facts.SlotDetailID, detail.Status, detail.Reason, facts.SlotDetailColumns, rows(detail.Rows), 0)
	rep.SetSlotDetail(detail)
	return rep
}
