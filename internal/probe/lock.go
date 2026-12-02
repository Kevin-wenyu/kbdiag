package probe

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// lockListSQLBase is lock.list for servers without sys_locks.waitstart (V8R6):
// wait_s uses the waiter's state_change as an upper bound.
// Relation names are resolved only when l.database matches current_database()
// or is 0 (shared catalog); locks in other databases report "<db>.<oid>" so
// matching OIDs in another database are never mislabeled as local tables.
// The volatile blocking lookup is evaluated for at most 50 distinct waiting
// PIDs. All lock rows remain collected; this budget is independent of --limit.
// OFFSET 0 also prevents flattening the bounded subquery into the lock join.
const lockBlockingCTE = `
with blocking as (
    select pid, sys_blocking_pids(pid) as blocked_by
    from (select distinct pid from sys_locks
          where not granted and pid is not null and pid <> sys_backend_pid()
          order by pid limit 50) candidates
    offset 0
)
`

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
       (select px.gid::text from sys_prepared_xacts px where px.transaction = l.transactionid limit 1) as gid, l.transactionid::text
from sys_locks l
left join blocking b on b.pid = l.pid
left join sys_stat_activity a on a.pid = l.pid
left join sys_database d on d.oid = l.database
left join sys_class c on c.oid = l.relation
     and (l.database = 0 or l.database = (select oid from sys_database where datname = current_database()))
left join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where l.pid is distinct from sys_backend_pid()
order by l.pid nulls last, l.granted desc, l.locktype, l.mode, relation`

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
       (select px.gid::text from sys_prepared_xacts px where px.transaction = l.transactionid limit 1) as gid, l.transactionid::text
from sys_locks l
left join blocking b on b.pid = l.pid
left join sys_stat_activity a on a.pid = l.pid
left join sys_database d on d.oid = l.database
left join sys_class c on c.oid = l.relation
     and (l.database = 0 or l.database = (select oid from sys_database where datname = current_database()))
left join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where l.pid is distinct from sys_backend_pid()
order by l.pid nulls last, l.granted desc, l.locktype, l.mode, relation`

func LockList(ctx context.Context, x *pgx.Conn, c facts.Context) facts.LockList {
	q := lockListSQLBase
	variant := "state-change"
	if c.Caps.HasLockWaitStart {
		q = lockListSQLWaitStart
		variant = "waitstart"
	}
	st, reason, out := collectMeta(ctx, x, facts.LockListID, variant, q, func(r pgx.CollectableRow) (facts.Lock, error) {
		var l facts.Lock
		err := r.Scan(&l.PID, &l.Locktype, &l.Relation, &l.Mode, &l.Granted, &l.WaitS, &l.BlockedBy, &l.Masked, &l.User, &l.App, &l.Query, &l.GID, &l.XID)
		return l, err
	})
	return facts.LockList{Status: st, Reason: reason, Rows: out, WaitEstimated: !c.Caps.HasLockWaitStart}
}
