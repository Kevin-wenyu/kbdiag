package probe

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// DefaultBlockerBudget caps how many distinct lock-waiting PIDs sessions will
// query via sys_blocking_pids() in one run, bounding lock-manager contention
// during lock storms while preserving all collected session rows.
const DefaultBlockerBudget = 50

// sessionActivitySQLBase is session.activity for servers without
// sys_stat_activity.queryid (e.g. KES V8R6).
// It does not call sys_blocking_pids() so txn and session <pid> never pay for
// instance-wide lock-edge lookups; sessions calls AttachSessionBlockers with a
// bounded PID budget only when Lock waits exist.
const sessionActivitySQLBase = `
select pid,
       usename::text,
       datname::text,
       application_name,
       host(client_addr),
       backend_type,
       state,
       backend_xid::text,
       backend_xmin::text,
       round(extract(epoch from now() - xact_start)::numeric, 1)::float8 as xact_age_s,
       round(extract(epoch from now() - query_start)::numeric, 1)::float8 as query_age_s,
       round(extract(epoch from now() - state_change)::numeric, 1)::float8 as state_age_s,
       wait_event_type,
       wait_event,
       query,
       client_port,
       round(extract(epoch from now() - backend_start)::numeric, 1)::float8 as backend_age_s,
       null::text as queryid
from sys_stat_activity
where pid <> sys_backend_pid()
order by xact_age_s desc nulls last, pid`

// sessionActivitySQLQueryID is session.activity for servers exposing
// sys_stat_activity.queryid (verified on KES V9R2C16).
const sessionActivitySQLQueryID = `
select pid,
       usename::text,
       datname::text,
       application_name,
       host(client_addr),
       backend_type,
       state,
       backend_xid::text,
       backend_xmin::text,
       round(extract(epoch from now() - xact_start)::numeric, 1)::float8 as xact_age_s,
       round(extract(epoch from now() - query_start)::numeric, 1)::float8 as query_age_s,
       round(extract(epoch from now() - state_change)::numeric, 1)::float8 as state_age_s,
       wait_event_type,
       wait_event,
       query,
       client_port,
       round(extract(epoch from now() - backend_start)::numeric, 1)::float8 as backend_age_s,
       queryid::text as queryid
from sys_stat_activity
where pid <> sys_backend_pid()
order by xact_age_s desc nulls last, pid`

// sessionBlockersSQL fetches direct blocking PIDs for a bounded list of
// lock-waiting PIDs in a single round-trip.
const sessionBlockersSQL = `
select p, sys_blocking_pids(p)
from unnest($1::int[]) as p`

// SessionActivity reads sys_stat_activity. With track_activities off, KES
// no longer records state and query, so the probe is skipped instead of
// returning rows that look idle.
func SessionActivity(ctx context.Context, x *pgx.Conn, c facts.Context) facts.SessionActivity {
	if st, reason := trackActivities(ctx, x); st != facts.StatusOK {
		return facts.SessionActivity{Status: st, Reason: reason}
	}
	q, variant := sessionActivitySQLBase, "v8-base"
	if c.Caps.HasActivityQueryID {
		q, variant = sessionActivitySQLQueryID, "v9-queryid"
	}
	st, reason, out := collectMeta(ctx, x, facts.SessionActivityID, variant, q, func(r pgx.CollectableRow) (facts.Session, error) {
		var s facts.Session
		var bxid, bxmin *string
		err := r.Scan(&s.PID, &s.Usename, &s.Datname, &s.ApplicationName, &s.ClientAddr, &s.BackendType,
			&s.State, &bxid, &bxmin, &s.XactAgeS, &s.QueryAgeS, &s.StateAgeS,
			&s.WaitEventType, &s.WaitEvent, &s.Query,
			&s.ClientPort, &s.BackendAgeS, &s.QueryID)
		if err != nil {
			return s, err
		}
		if s.BackendXID, err = parseXIDPtr(bxid); err != nil {
			return s, err
		}
		if s.BackendXmin, err = parseXIDPtr(bxmin); err != nil {
			return s, err
		}
		return s, nil
	})
	return facts.SessionActivity{Status: st, Reason: reason, Rows: out}
}

// AttachSessionBlockers populates BlockingPIDs on a collected SessionActivity
// using at most maxPIDs distinct lock-waiting PIDs.
// Visible sessions that are not waiting on a Lock get an explicit empty slice
// ([]int32{}); masked, untracked, or unprobed Lock waiters stay nil (unknown).
// If sys_blocking_pids fails (missing privilege, timeout, unsupported), all
// session rows are preserved and BlockersPartial/BlockersNote are set.
func AttachSessionBlockers(ctx context.Context, x *pgx.Conn, a *facts.SessionActivity, maxPIDs int) {
	if a.Status != facts.StatusOK {
		return
	}
	if maxPIDs <= 0 {
		maxPIDs = DefaultBlockerBudget
	}
	var lockPIDs []int32
	seen := map[int32]bool{}
	totalLock := 0
	for i := range a.Rows {
		s := &a.Rows[i]
		if s.Masked() || s.Untracked() {
			s.BlockingPIDs = nil // unknown
			continue
		}
		if s.WaitEventType != nil && *s.WaitEventType == "Lock" {
			if !seen[s.PID] {
				seen[s.PID] = true
				totalLock++
				if len(lockPIDs) < maxPIDs {
					lockPIDs = append(lockPIDs, s.PID)
				}
			}
			continue
		}
		s.BlockingPIDs = []int32{} // known not waiting on a lock
	}
	if len(lockPIDs) == 0 {
		return
	}
	if totalLock > maxPIDs {
		a.BlockersPartial = true
		a.BlockersNote = fmt.Sprintf("blocker lookup capped at %d of %d lock-waiting sessions", maxPIDs, totalLock)
	}
	type edge struct {
		pid      int32
		blockers []int32
	}
	st, reason, rows := collectArgsMeta(ctx, x, "session.blockers", "bounded-lock-pids", sessionBlockersSQL, []any{lockPIDs}, func(r pgx.CollectableRow) (edge, error) {
		var e edge
		err := r.Scan(&e.pid, &e.blockers)
		return e, err
	})
	if st != facts.StatusOK {
		a.BlockersPartial = true
		a.BlockersNote = "blocker lookup degraded: " + reason
		return
	}
	byPID := make(map[int32][]int32, len(rows))
	for _, e := range rows {
		if e.blockers == nil {
			byPID[e.pid] = []int32{}
		} else {
			byPID[e.pid] = e.blockers
		}
	}
	for i := range a.Rows {
		s := &a.Rows[i]
		if b, ok := byPID[s.PID]; ok {
			s.BlockingPIDs = b
		}
	}
}
