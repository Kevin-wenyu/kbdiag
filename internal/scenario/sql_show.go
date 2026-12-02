package scenario

import (
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type SQLShowOptions = facts.SQLShowOptions

// SQLShow retains each (dbid, userid, queryid) profile separately.
func SQLShow(c facts.Context, s facts.SQLShow, o SQLShowOptions) *report.Report {
	profiles := make([]facts.SQLProfile, 0, len(s.Rows))
	for _, p := range s.Rows {
		if p.QueryID == nil || *p.QueryID != o.QueryID {
			continue
		}
		if o.SQLDB != "" && orEmpty(p.Datname) != o.SQLDB {
			continue
		}
		if o.SQLUser != "" && orEmpty(p.Username) != o.SQLUser {
			continue
		}
		profiles = append(profiles, p)
	}
	sort.SliceStable(profiles, func(i, j int) bool {
		if profiles[i].DBID != profiles[j].DBID {
			return profiles[i].DBID < profiles[j].DBID
		}
		return profiles[i].UserID < profiles[j].UserID
	})
	s.Rows = profiles
	active := make([]facts.SQLActive, 0, len(s.Active))
	for _, a := range s.Active {
		if a.QueryID == o.QueryID {
			active = append(active, a)
		}
	}
	s.Active = active
	sort.SliceStable(s.Active, func(i, j int) bool {
		a, b := s.Active[i], s.Active[j]
		if a.DBID != b.DBID {
			return a.DBID < b.DBID
		}
		if a.UserID != b.UserID {
			return a.UserID < b.UserID
		}
		return a.PID < b.PID
	})
	if !c.Caps.HasActivityQueryID {
		s.ActiveStatus, s.ActiveReason = facts.StatusSkipped, "unavailable: sys_stat_activity.queryid capability is absent"
		s.Active = nil
	}
	maskedCount := 0
	for _, p := range profiles {
		if p.Masked() {
			maskedCount++
		}
	}
	if s.MaskedProfiles > maskedCount {
		maskedCount = s.MaskedProfiles
	}
	var reds []facts.Redaction
	if maskedCount > 0 {
		reds = append(reds,
			facts.Redaction{ProbeID: facts.SQLShowID, Field: "query", Reason: facts.ReasonInsufficientPrivilege, RowsAffected: maskedCount},
			facts.Redaction{ProbeID: facts.SQLShowID, Field: "queryid", Reason: facts.ReasonInsufficientPrivilege, RowsAffected: maskedCount},
		)
	}
	if s.MaskedActive > 0 {
		reds = append(reds,
			facts.Redaction{ProbeID: facts.SQLShowActiveID, Field: "query", Reason: facts.ReasonInsufficientPrivilege, RowsAffected: s.MaskedActive},
			facts.Redaction{ProbeID: facts.SQLShowActiveID, Field: "queryid", Reason: facts.ReasonInsufficientPrivilege, RowsAffected: s.MaskedActive},
		)
	}
	rep := report.New("sql.show", c, rule.Display(len(reds) > 0, s.Status, s.ActiveStatus))
	rep.AddProbe(facts.SQLShowID, s.Status, s.Reason, facts.SQLShowColumns, rows(s.Rows), 0)
	rep.AddProbe(facts.SQLShowActiveID, s.ActiveStatus, s.ActiveReason, facts.SQLShowActiveColumns, rows(s.Active), 0)
	rep.AddRedacted(reds)
	rep.SetSQLShow(s, o)
	return rep
}
