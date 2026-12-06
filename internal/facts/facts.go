// Package facts holds what the probes collected. It is the input of rule and
// report, and carries no judgment of its own.
package facts

import "time"

// Status is the per-probe collection status (PRD §5 data.status).
type Status string

const (
	StatusOK            Status = "ok"
	StatusSkipped       Status = "skipped"
	StatusError         Status = "error"
	StatusNotApplicable Status = "not_applicable"
)

// Capabilities records server features probed at Identify time so probes and
// rules can pick the right SQL variant or threshold behavior without guessing
// from version strings alone.
type Capabilities struct {
	FullVersion        string
	ServerVersionNum   int
	DatabaseMode       string
	XIDBytes           int  // 4 on V8R6, 8 on V9R2C16; 0 treated as 4
	HasLockWaitStart   bool // sys_locks.waitstart exists
	HasActivityQueryID bool // sys_stat_activity.queryid exists
}

// Is64BitXID reports whether the server uses 8-byte transaction IDs.
func (c Capabilities) Is64BitXID() bool {
	return c.XIDBytes >= 8
}

// Context describes the instance the facts were collected from.
type Context struct {
	Version     string
	Role        string // primary | standby
	Location    string // local | remote
	User        string
	Database    string // current_database(): the scope of per-database probes
	Endpoint    string // credential-free transport target
	Host        string // connection host, used only to make follow-up commands reproducible
	Port        int
	SSLMode     string
	CollectedAt time.Time
	Caps        Capabilities
}

// Redaction is one column that KES did not report for some rows: masked for
// lack of privilege, or not tracked because track_activities was off there.
type Redaction struct {
	ProbeID      string
	Field        string
	Reason       string
	RowsAffected int
}

const (
	ReasonInsufficientPrivilege = "insufficient_privilege"
	ReasonTrackActivitiesOff    = "track_activities_off"
)
