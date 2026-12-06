package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func Profile(c facts.Context, cap facts.ProfileCapture) *report.Report {
	eval := rule.Profile(cap)
	rep := report.New("profile", c, eval.Result)
	rep.AddProbe(facts.ProfileWindowID, facts.StatusOK, "", facts.ProfileWindowColumns, [][]any{eval.Window.Row()}, 0)
	rep.AddProbe(facts.ProfileDBDeltaID, eval.DBStatus, eval.DBReason, facts.ProfileDBDeltaColumns, rows(eval.DBDeltas), 0)
	rep.AddProbe(facts.ProfileWaitsID, eval.WaitsStatus, eval.WaitsReason, facts.ProfileWaitColumns, rows(eval.Waits), 0)
	if eval.MaskedWaitObs > 0 {
		rep.AddRedacted([]facts.Redaction{{
			ProbeID:      facts.ProfileWaitsID,
			Field:        "wait_event,state,max_wait_age_s",
			Reason:       "insufficient_privilege",
			RowsAffected: eval.MaskedWaitObs,
		}})
	}
	rep.SetProfile(eval)
	return rep
}
