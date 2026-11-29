// Package scenario declares, per command, which facts it reads and which
// rules it runs, and assembles the Report. It never touches the database.
package scenario

import (
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type SessionsOptions struct {
	All          bool // list every session, not only client sessions that are not idle
	Wide         bool // show client:port, backend age, and queryid columns
	Limit        int
	Sort         string // "", "xact", "query"
	SessionUser  string
	SessionDB    string
	App          string
	State        string
	WaitType     string
	MinXactAgeS  float64
	SQLLen       int
	SQLUnlimited bool
	Thresholds   rule.Thresholds
}

// Sessions builds the sessions report. The rules and the text summary see
// every row; --limit trims the text list and the JSON rows, and display
// filters (--all, --wide, --sort, --session-user, --session-db, --app,
// --state, --wait-type, --min-xact-age) only change the text list so global
// findings are never hidden.
func Sessions(c facts.Context, a facts.SessionActivity, o SessionsOptions) *report.Report {
	rep := report.New("sessions", c, rule.Sessions(a, o.Thresholds))
	rows := make([][]any, len(a.Rows))
	for i, s := range a.Rows {
		rows[i] = s.Row()
	}
	rep.AddProbe(facts.SessionActivityID, a.Status, a.Reason, facts.SessionColumns, rows, o.Limit)
	rep.AddRedacted(a.Redacted())
	rep.SetSessions(a.Rows, report.SessionsViewOptions{
		All:             o.All,
		Wide:            o.Wide,
		Limit:           o.Limit,
		Sort:            o.Sort,
		SessionUser:     o.SessionUser,
		SessionDB:       o.SessionDB,
		App:             o.App,
		State:           o.State,
		WaitType:        o.WaitType,
		MinXactAgeS:     o.MinXactAgeS,
		SQLLen:          o.SQLLen,
		Unlimited:       o.SQLUnlimited,
		BlockersPartial: a.BlockersPartial,
		BlockersNote:    a.BlockersNote,
	})
	return rep
}
