package rule

import (
	"fmt"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// LicenseWarnDays is the server's own line: from 30 days before the license
// expires, KES warns at every ksql or manager login ("License file will
// expire in 30 days", V9 manual, License 管理). Not a flag: it is not ours.
const LicenseWarnDays = 30

// LicensePermanent is what get_license_validdays() returns for a license
// that never expires.
const LicensePermanent = -2

// License judges the days the license has left. KES checks the license
// only when the instance starts: an expired one keeps running and fails
// at its next start ("license file expired"), so expired is FAIL even
// though queries still run, and the last 30 days are WARN. Every node has
// its own license.dat, so a standby is judged too. -2 is permanent; any
// other negative value counts as expired (the FAQ gives -1; community notes
// report others).
func License(i facts.LicenseInfo) Result {
	// nothing seen is never OK: not even not_applicable, which the probe
	// does not produce today
	if i.Status != facts.StatusOK || len(i.Rows) == 0 {
		return Result{Verdict: VerdictUNKNOWN}
	}
	l := i.Rows[0]
	if l.ValidDays == nil {
		return Result{Verdict: VerdictUNKNOWN}
	}
	d := *l.ValidDays
	if d == LicensePermanent || d > LicenseWarnDays {
		return Result{Verdict: VerdictOK}
	}
	ev := []Evidence{{ProbeID: facts.LicenseInfoID, Fields: map[string]any{
		"valid_days": d, "file": l.File, "edition": l.Edition,
	}}}
	// sys_reload_license() loads a new license.dat into the running instance
	// (KES FAQ 4.5); it exists on V8R6C9 too (sys_proc, 2026-10-19). sys_ctl
	// spells it differently by version: V8R6C9's --help gives
	// "sys_ctl reload_license LICENSE_FILE", the V9 FAQ "sys_ctl -D <data>
	// reload_license -L <file>". kbdiag never runs either, and neither has
	// been run on the lab (its licenses are permanent): the note says so.
	const reload = "SELECT sys_reload_license('<new license.dat>')"
	const how = "or sys_ctl reload_license <file> (V8R6) / sys_ctl -D <data> reload_license -L <file> (V9); the KES FAQ says no restart is needed, not tried by kbdiag: check with the verify step"
	verify := Next{Kind: "verify", SQL: "SELECT get_license_validdays()", Note: "after the new license.dat is in place: -2 is permanent, else the days left"}
	if d < 0 {
		return Result{Verdict: VerdictFAIL, Findings: []Finding{{
			ID:       "license.expired",
			Level:    LevelFAIL,
			Symptom:  "the license has expired: the instance keeps running, but it will not start again after a restart",
			Evidence: ev,
			Next: []Next{
				{Kind: "fix", SQL: reload, Note: "do not restart this instance before the new license is loaded; the license itself comes from the vendor's sales; " + how},
				verify,
			},
		}}}
	}
	return Result{Verdict: VerdictWARN, Findings: []Finding{{
		ID:       "license.expiring",
		Level:    LevelWARN,
		Symptom:  "the license expires " + inDays(d) + ": the instance keeps running, but after that it will not start again",
		Evidence: ev,
		Next: []Next{
			{Kind: "fix", SQL: reload, Note: "ask the vendor's sales for a new license now, then load it; " + how},
			verify,
		},
	}}}
}

func inDays(d int64) string {
	switch d {
	case 0:
		return "today"
	case 1:
		return "in 1 day"
	}
	return fmt.Sprintf("in %d days", d)
}
