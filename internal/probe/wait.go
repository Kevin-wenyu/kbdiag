package probe

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// waitSummarySQL is wait.summary: sys_stat_activity grouped by wait event
// and state, our own backend excluded.
// Source: written for kbdiag against the sys_stat_activity columns in the
// KES V8R6 manual (help.kingbase.com.cn/v8, 动态性能视图 4.1
// sys_stat_activity), checked 2026-09-24 on node1/node2. Masked rows
// (query '<insufficient privilege>') have wait_event*, state NULL and fall
// into one group; masked counts them. background (checked 2026-09-26 on
// node1/node2: FILTER works, backend_type names ksh writer etc.) is for the
// text only.
const waitSummarySQL = `
select wait_event_type,
       wait_event,
       state,
       count(*)::int as sessions,
       array_agg(pid order by pid) as pids,
       count(*) filter (where query = '<insufficient privilege>')::int as masked,
       array_agg(pid order by pid) filter (where backend_type not in ('client backend', 'parallel worker')
                                            and query is distinct from '<insufficient privilege>') as background,
       array_agg(pid order by pid) filter (where backend_type = 'walsender'
                                            and query is distinct from '<insufficient privilege>') as walsenders,
       count(*) filter (where backend_type = 'client backend' and query is distinct from '<insufficient privilege>')::int,
       count(*) filter (where backend_type <> 'client backend' and query is distinct from '<insufficient privilege>')::int,
       max(extract(epoch from now() - xact_start)) filter (
           where backend_type = 'client backend' and query is distinct from '<insufficient privilege>'
             and state <> 'disabled' and xact_start is not null)::float8 as oldest_xact_s,
       array_agg(pid) filter (
           where backend_type = 'client backend' and query is distinct from '<insufficient privilege>'
             and state = 'active' and wait_event_type = 'Lock') as lock_client_pids
from sys_stat_activity
where pid <> sys_backend_pid()
group by wait_event_type, wait_event, state
order by sessions desc, wait_event_type nulls last, wait_event nulls last, state nulls last`

func WaitSummary(ctx context.Context, x *pgx.Conn) facts.WaitSummary {
	if st, reason := trackActivities(ctx, x); st != facts.StatusOK {
		return facts.WaitSummary{Status: st, Reason: reason}
	}
	st, reason, out := collectMeta(ctx, x, facts.WaitSummaryID, "default", waitSummarySQL, func(r pgx.CollectableRow) (facts.Wait, error) {
		var w facts.Wait
		err := r.Scan(&w.WaitEventType, &w.WaitEvent, &w.State, &w.Sessions, &w.PIDs, &w.Masked, &w.Background, &w.Walsenders, &w.Clients, &w.OtherBackends, &w.OldestXactS, &w.LockClientPIDs)
		return w, err
	})
	return facts.WaitSummary{Status: st, Reason: reason, Rows: out}
}

// Unlike lock.list, status reports only durations measured from sys_locks.waitstart.
const statusLockWaitSQL = `
select count(distinct pid)::int, max(extract(epoch from now() - waitstart))::float8
from sys_locks
where not granted and waitstart is not null and pid = any($1::int4[])`

func StatusLockWait(ctx context.Context, x *pgx.Conn, info facts.Context, w facts.WaitSummary) facts.StatusLockWait {
	if w.Status != facts.StatusOK {
		return facts.StatusLockWait{Status: w.Status, Reason: w.Reason}
	}
	var pids []int32
	for _, group := range w.Rows {
		pids = append(pids, group.LockClientPIDs...)
	}
	if len(pids) == 0 {
		return facts.StatusLockWait{Status: facts.StatusNotApplicable, Reason: "no active client lock waits"}
	}
	if !info.Caps.HasLockWaitStart {
		return facts.StatusLockWait{Status: facts.StatusNotApplicable, Reason: "sys_locks.waitstart unavailable", Total: len(pids)}
	}
	st, reason, rows := collectArgsMeta(ctx, x, facts.StatusLockWaitID, "waitstart", statusLockWaitSQL, []any{pids}, func(r pgx.CollectableRow) (facts.StatusLockWait, error) {
		var v facts.StatusLockWait
		err := r.Scan(&v.Covered, &v.MaxS)
		return v, err
	})
	out := facts.StatusLockWait{Status: st, Reason: reason, Total: len(pids)}
	if len(rows) > 0 {
		out.Covered, out.MaxS = rows[0].Covered, rows[0].MaxS
	}
	return out
}
