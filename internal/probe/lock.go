package probe

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// lockListSQLBase is lock.list for servers without sys_locks.waitstart (V8R6):
// wait_s uses the waiter's state_change as an upper bound.
// Relation names are resolved only when l.database matches current_database()
// or is 0 (shared catalog); locks in other databases report "<db>.<oid>" so
// matching OIDs in another database are never mislabeled as local tables.
// Collection budgets are independent of display --limit. The sentinel row
// detects incomplete coverage without retaining the full lock inventory.
const lockRowBudget = 5000
const lockWaiterBudget = 50

const lockBlockingCTE = `
with target_locks as materialized (
    select * from sys_locks where $1 <> 0 and pid = $1
), related_waiters as materialized (
    select distinct v.pid from sys_locks v join target_locks t
      on row(t.locktype, t.database, t.relation, t.page, t.tuple,
             t.virtualxid, t.transactionid, t.classid, t.objid, t.objsubid)
         is not distinct from
         row(v.locktype, v.database, v.relation, v.page, v.tuple,
             v.virtualxid, v.transactionid, v.classid, v.objid, v.objsubid)
    where not v.granted
), candidates as materialized (
    select w.pid,
    case when w.pid = $1 then 0
         when w.pid in (select pid from related_waiters) then 1
         else 2 end as priority
    from (select distinct pid from sys_locks
          where not granted and pid is not null and pid <> sys_backend_pid()) w
    order by priority, w.pid
    limit 51
), blocking as materialized (
    select pid, sys_blocking_pids(pid) as blocked_by
    from (select pid from candidates order by priority, pid limit 50) bounded
), selected_locks as materialized (
    select l.* from sys_locks l left join blocking b on b.pid = l.pid
    where l.pid is distinct from sys_backend_pid()
    order by case when $1 <> 0 and l.pid = $1 then 0
                  when $1 <> 0 and ($1 = any(b.blocked_by)
                    or l.pid = any(select unnest(blocked_by) from blocking where pid = $1)) then 1
                  else 2 end, l.pid nulls last, l.granted, l.locktype, l.mode
    limit 5001
)
`

const lockActivityColumns = `
       a.state::text,
       case when a.query is distinct from '<insufficient privilege>' and a.xact_start is not null
            then extract(epoch from now() - a.xact_start)::float8 end as xact_age_s,
       a.wait_event_type::text, a.wait_event::text, a.client_addr::text, a.backend_type::text,`

const lockListSQLBase = lockBlockingCTE + `
select l.pid,
       l.locktype,
       case when l.relation is null then null
            when c.oid is not null then n.nspname::text || '.' || c.relname::text
            when l.database is not null and l.database <> 0 and d.datname is not null then d.datname::text || '.' || l.relation::text
            else l.relation::text end as relation,
       l.mode,
       l.granted,
       case when not l.granted
            then round(extract(epoch from now() - a.state_change)::numeric, 1)::float8 end as wait_s,
       case when l.granted then '{}'::int[]
            when b.pid is not null then coalesce(b.blocked_by, '{}'::int[])
            else null end as blocked_by,
       coalesce(a.query = '<insufficient privilege>', false) as masked,
       a.usename::text, a.application_name::text, left(a.query, 240),
       (select px.gid::text from sys_prepared_xacts px where px.transaction = l.transactionid limit 1) as gid, l.transactionid::text,` + lockActivityColumns + `
       false as wait_exact,
       (select count(*) > 50 from candidates) as edges_partial
from selected_locks l
left join blocking b on b.pid = l.pid
left join sys_stat_activity a on a.pid = l.pid
left join sys_database d on d.oid = l.database
left join sys_class c on c.oid = l.relation
     and (l.database = 0 or l.database = (select oid from sys_database where datname = current_database()))
left join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where l.pid is distinct from sys_backend_pid()
order by case when $1 <> 0 and l.pid = $1 then 0
              when $1 <> 0 and ($1 = any(b.blocked_by)
                or l.pid = any(select unnest(blocked_by) from blocking where pid = $1)) then 1
              else 2 end, l.pid nulls last, l.granted desc, l.locktype, l.mode, relation`

// lockListSQLWaitStart uses sys_locks.waitstart (available on KES V9) for
// exact lock wait duration, falling back to a.state_change if waitstart is NULL.
const lockListSQLWaitStart = lockBlockingCTE + `
select l.pid,
       l.locktype,
       case when l.relation is null then null
            when c.oid is not null then n.nspname::text || '.' || c.relname::text
            when l.database is not null and l.database <> 0 and d.datname is not null then d.datname::text || '.' || l.relation::text
            else l.relation::text end as relation,
       l.mode,
       l.granted,
       case when not l.granted
            then round(extract(epoch from now() - coalesce(l.waitstart, a.state_change))::numeric, 1)::float8 end as wait_s,
       case when l.granted then '{}'::int[]
            when b.pid is not null then coalesce(b.blocked_by, '{}'::int[])
            else null end as blocked_by,
       coalesce(a.query = '<insufficient privilege>', false) as masked,
       a.usename::text, a.application_name::text, left(a.query, 240),
       (select px.gid::text from sys_prepared_xacts px where px.transaction = l.transactionid limit 1) as gid, l.transactionid::text,` + lockActivityColumns + `
       l.waitstart is not null as wait_exact,
       (select count(*) > 50 from candidates) as edges_partial
from selected_locks l
left join blocking b on b.pid = l.pid
left join sys_stat_activity a on a.pid = l.pid
left join sys_database d on d.oid = l.database
left join sys_class c on c.oid = l.relation
     and (l.database = 0 or l.database = (select oid from sys_database where datname = current_database()))
left join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where l.pid is distinct from sys_backend_pid()
order by case when $1 <> 0 and l.pid = $1 then 0
              when $1 <> 0 and ($1 = any(b.blocked_by)
                or l.pid = any(select unnest(blocked_by) from blocking where pid = $1)) then 1
              else 2 end, l.pid nulls last, l.granted desc, l.locktype, l.mode, relation`

func LockList(ctx context.Context, x *pgx.Conn, c facts.Context, targetPID ...int32) facts.LockList {
	q := lockListSQLBase
	variant := "state-change"
	if c.Caps.HasLockWaitStart {
		q = lockListSQLWaitStart
		variant = "waitstart"
	}
	var target int32
	if len(targetPID) > 0 {
		target = targetPID[0]
	}
	edgesPartial := false
	st, reason, out := collectArgsMeta(ctx, x, facts.LockListID, variant, q, []any{target}, func(r pgx.CollectableRow) (facts.Lock, error) {
		var l facts.Lock
		err := r.Scan(&l.PID, &l.Locktype, &l.Relation, &l.Mode, &l.Granted, &l.WaitS, &l.BlockedBy, &l.Masked,
			&l.User, &l.App, &l.Query, &l.GID, &l.XID,
			&l.State, &l.XactAgeS, &l.WaitEventType, &l.WaitEvent, &l.ClientAddr, &l.BackendType, &l.WaitExact, &edgesPartial)
		return l, err
	})
	result := facts.LockList{Status: st, Reason: reason, Rows: out, WaitEstimated: !c.Caps.HasLockWaitStart}
	return boundLockList(result, edgesPartial)
}

func boundLockList(l facts.LockList, edgesPartial bool) facts.LockList {
	if l.Status != facts.StatusOK {
		return l
	}
	rowOverflow := len(l.Rows) > lockRowBudget
	if rowOverflow {
		l.Rows = l.Rows[:lockRowBudget]
	}
	for _, row := range l.Rows {
		if !row.Granted && row.BlockedBy == nil {
			edgesPartial = true
		}
	}
	if rowOverflow {
		l.Status = facts.StatusSkipped
		l.Reason = fmt.Sprintf("partial lock coverage: truncated=%t (collection budget %d rows); blocker coverage incomplete=%t (budget %d waiting PIDs); retained rows are a partial snapshot", rowOverflow, lockRowBudget, edgesPartial, lockWaiterBudget)
	} else if edgesPartial {
		l.EdgesPartial = true
		l.Reason = fmt.Sprintf("partial lock coverage: blocker lookup limited by collection budget (%d waiting PIDs)", lockWaiterBudget)
	}
	return l
}
