package probe

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// objectTablesEstSQL estimates table, index and TOAST sizes from catalog
// relpages * block_size without taking AccessShareLock on every relation.
// Safe on large databases and during VACUUM FULL / TRUNCATE / disk-full triage.
const objectTablesEstSQL = `
with bs as (select current_setting('block_size')::bigint as b),
idx as (
  select i.indrelid, coalesce(sum(ic.relpages::bigint), 0) as pages
  from sys_index i
  join sys_class ic on ic.oid = i.indexrelid
  group by i.indrelid
)
select n.nspname::text,
       c.relname::text,
       c.relkind::text,
       (c.relpages::bigint + coalesce(idx.pages, 0) + coalesce(tc.relpages::bigint, 0) + coalesce(tidx.pages, 0)) * bs.b as total,
       c.relpages::bigint * bs.b as heap,
       coalesce(idx.pages, 0) * bs.b as idx_bytes,
       case when c.reltoastrelid <> 0 then (coalesce(tc.relpages::bigint, 0) + coalesce(tidx.pages, 0)) * bs.b end as toast_bytes,
       c.reltuples::bigint
from sys_class c
cross join bs
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
left join idx on idx.indrelid = c.oid
left join sys_class tc on tc.oid = c.reltoastrelid
left join idx tidx on tidx.indrelid = c.reltoastrelid
where c.relkind in ('r', 'p', 'm')
order by 4 desc, 1, 2`

// objectIndexesEstSQL estimates index sizes from relpages * block_size without
// taking per-index AccessShareLock.
const objectIndexesEstSQL = `
select n.nspname::text, c.relname::text, t.relname::text,
       c.relpages::bigint * current_setting('block_size')::bigint as bytes
from sys_index i
join sys_class c on c.oid = i.indexrelid
join sys_class t on t.oid = i.indrelid
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where t.relkind <> 't'
order by 4 desc, 1, 2`

// objectTablesExactSQL uses pg_total_relation_size (opt-in via --exact).
// Takes AccessShareLock on each relation; may skip at lock_timeout if a table
// holds AccessExclusiveLock.
const objectTablesExactSQL = `
select * from (
  select n.nspname::text, c.relname::text, c.relkind::text,
         pg_total_relation_size(c.oid) as total,
         pg_table_size(c.oid) - coalesce(case when c.reltoastrelid <> 0 then pg_total_relation_size(c.reltoastrelid) end, 0) as heap,
         pg_indexes_size(c.oid) as idx,
         case when c.reltoastrelid <> 0 then pg_total_relation_size(c.reltoastrelid) end,
         c.reltuples::bigint
  from sys_class c join pg_catalog.pg_namespace n on n.oid = c.relnamespace
  where c.relkind in ('r', 'p', 'm')) x
where total is not null and heap is not null and idx is not null
order by 4 desc, 1, 2`

// objectIndexesExactSQL uses pg_relation_size (opt-in via --exact).
const objectIndexesExactSQL = `
select * from (
  select n.nspname::text, c.relname::text, t.relname::text, pg_relation_size(c.oid) as bytes
  from sys_index i
  join sys_class c on c.oid = i.indexrelid
  join sys_class t on t.oid = i.indrelid
  join pg_catalog.pg_namespace n on n.oid = c.relnamespace
  where t.relkind <> 't') x
where bytes is not null
order by 4 desc, 1, 2`

func ObjectTables(ctx context.Context, x *pgx.Conn, exact bool) facts.ObjectTables {
	q := objectTablesEstSQL
	if exact {
		q = objectTablesExactSQL
	}
	st, reason, out := collect(ctx, x, q, func(r pgx.CollectableRow) (facts.ObjectTable, error) {
		var t facts.ObjectTable
		err := r.Scan(&t.Schemaname, &t.Relname, &t.Relkind, &t.TotalBytes, &t.TableBytes, &t.IndexBytes, &t.ToastBytes, &t.Reltuples)
		return t, err
	})
	return facts.ObjectTables{Status: st, Reason: reason, Rows: out}
}

func ObjectIndexes(ctx context.Context, x *pgx.Conn, exact bool) facts.ObjectIndexes {
	q := objectIndexesEstSQL
	if exact {
		q = objectIndexesExactSQL
	}
	st, reason, out := collect(ctx, x, q, func(r pgx.CollectableRow) (facts.ObjectIndex, error) {
		var i facts.ObjectIndex
		err := r.Scan(&i.Schemaname, &i.Relname, &i.TableName, &i.Bytes)
		return i, err
	})
	return facts.ObjectIndexes{Status: st, Reason: reason, Rows: out}
}
