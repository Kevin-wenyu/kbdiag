package facts

import "strconv"

const SQLShowID = "sql.show"
const SQLShowActiveID = "sql.show.active"

// SQLShowOptions selects a signed query ID, optionally narrowed by database/user.
type SQLShowOptions struct {
	QueryID int64
	SQLDB   string
	SQLUser string
}

var SQLShowColumns = append(append([]string{}, TopColumns...), "dbid", "userid", "queryid_str")
var SQLShowActiveColumns = []string{"dbid", "userid", "queryid", "queryid_str", "pid", "query_age_s", "wait_event_type", "wait_event"}

// SQLProfile preserves the full identity; equal query IDs are never aggregated.
type SQLProfile struct {
	Statement
	DBID   uint32
	UserID uint32
}

func (s SQLProfile) Row() []any {
	var id *string
	if s.QueryID != nil {
		v := strconv.FormatInt(*s.QueryID, 10)
		id = &v
	}
	return append(s.Statement.Row(), s.DBID, s.UserID, id)
}

type SQLActive struct {
	DBID, UserID             uint32
	QueryID                  int64
	PID                      int32
	QueryAgeS                *float64
	WaitEventType, WaitEvent *string
}

func (s SQLActive) Row() []any {
	return []any{s.DBID, s.UserID, s.QueryID, strconv.FormatInt(s.QueryID, 10), s.PID, s.QueryAgeS, s.WaitEventType, s.WaitEvent}
}

type SQLShow struct {
	Status         Status
	Reason         string
	Rows           []SQLProfile
	Track          string
	MaskedProfiles int
	ActiveStatus   Status
	ActiveReason   string
	Active         []SQLActive
	MaskedActive   int
}
