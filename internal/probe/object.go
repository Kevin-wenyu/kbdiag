package probe

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const topObjectsExactBudget = 50

// Parent relpages may include descendants, but parents have no local heap.
const localHeapPages = "case when c.relkind = 'p' then 0 else c.relpages::bigint end"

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
       (` + localHeapPages + ` + coalesce(idx.pages, 0) + coalesce(tc.relpages::bigint, 0) + coalesce(tidx.pages, 0)) * bs.b as total,
       ` + localHeapPages + ` * bs.b as heap,
       coalesce(idx.pages, 0) * bs.b as idx_bytes,
       case when c.reltoastrelid <> 0 then (coalesce(tc.relpages::bigint, 0) + coalesce(tidx.pages, 0)) * bs.b end as toast_bytes,
       c.reltuples::bigint, c.reltoastrelid <> 0 as has_toast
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

// objectTablesExactSQL sizes only the highest estimated candidates. The LIMIT
// is applied before size functions, which take AccessShareLock on relations.
const objectTablesExactSQL = `
with idx as (
  select i.indrelid, coalesce(sum(ic.relpages::bigint), 0) as pages
  from sys_index i
  join sys_class ic on ic.oid = i.indexrelid
  group by i.indrelid
), candidates as (
  select n.nspname::text as schemaname, c.relname::text as relname,
         c.relkind::text as relkind, c.oid, c.reltoastrelid, c.reltuples::bigint as reltuples
  from sys_class c
  join pg_catalog.pg_namespace n on n.oid = c.relnamespace
  left join idx on idx.indrelid = c.oid
  left join sys_class tc on tc.oid = c.reltoastrelid
  left join idx tidx on tidx.indrelid = c.reltoastrelid
  where c.relkind in ('r', 'p', 'm')
  order by (` + localHeapPages + ` + coalesce(idx.pages, 0) + coalesce(tc.relpages::bigint, 0) + coalesce(tidx.pages, 0)) desc, 1, 2
  limit $1
), sized as (
  select schemaname, relname, relkind,
         pg_total_relation_size(oid) as total,
         pg_table_size(oid) - coalesce(case when reltoastrelid <> 0 then pg_total_relation_size(reltoastrelid) end, 0) as heap,
         pg_indexes_size(oid) as idx,
         case when reltoastrelid <> 0 then pg_total_relation_size(reltoastrelid) end as toast,
         reltuples, reltoastrelid <> 0 as has_toast
  from candidates
)
select schemaname, relname, relkind, total, heap, idx, toast, reltuples, has_toast
from sized
order by 4 desc nulls last, 1, 2`

// objectIndexesExactSQL sizes only the highest estimated candidates.
const objectIndexesExactSQL = `
with candidates as (
  select n.nspname::text as schemaname, c.relname::text as relname,
         t.relname::text as table_name, c.oid, c.relpages
  from sys_index i
  join sys_class c on c.oid = i.indexrelid
  join sys_class t on t.oid = i.indrelid
  join pg_catalog.pg_namespace n on n.oid = c.relnamespace
  where t.relkind <> 't'
  order by c.relpages desc, 1, 2
  limit $1
), sized as (
  select schemaname, relname, table_name, pg_relation_size(oid) as bytes
  from candidates
)
select schemaname, relname, table_name, bytes
from sized
order by 4 desc nulls last, 1, 2`

func ObjectTables(ctx context.Context, x *pgx.Conn, exact bool) facts.ObjectTables {
	q := objectTablesEstSQL
	var args []any
	if exact {
		q = objectTablesExactSQL
		args = []any{topObjectsExactBudget}
	}
	var missing []int
	pos := -1
	st, reason, out := collectArgs(ctx, x, q, args, func(r pgx.CollectableRow) (facts.ObjectTable, error) {
		pos++
		var t facts.ObjectTable
		var total, heap, idx *int64
		var hasToast bool
		err := r.Scan(&t.Schemaname, &t.Relname, &t.Relkind, &total, &heap, &idx, &t.ToastBytes, &t.Reltuples, &hasToast)
		if err != nil {
			return t, err
		}
		if total == nil || heap == nil || idx == nil || (hasToast && t.ToastBytes == nil) {
			missing = append(missing, pos)
		} else {
			t.TotalBytes, t.TableBytes, t.IndexBytes = *total, *heap, *idx
		}
		return t, nil
	})
	if st != facts.StatusOK {
		missing = nil
	}
	out = withoutMissing(out, missing)
	return facts.ObjectTables{Status: st, Reason: reason, Rows: out, Exact: exact, Missing: len(missing)}
}

func ObjectIndexes(ctx context.Context, x *pgx.Conn, exact bool) facts.ObjectIndexes {
	q := objectIndexesEstSQL
	var args []any
	if exact {
		q = objectIndexesExactSQL
		args = []any{topObjectsExactBudget}
	}
	var missing []int
	pos := -1
	st, reason, out := collectArgs(ctx, x, q, args, func(r pgx.CollectableRow) (facts.ObjectIndex, error) {
		pos++
		var i facts.ObjectIndex
		var size *int64
		err := r.Scan(&i.Schemaname, &i.Relname, &i.TableName, &size)
		if err != nil {
			return i, err
		}
		if size == nil {
			missing = append(missing, pos)
		} else {
			i.Bytes = *size
		}
		return i, nil
	})
	if st != facts.StatusOK {
		missing = nil
	}
	out = withoutMissing(out, missing)
	return facts.ObjectIndexes{Status: st, Reason: reason, Rows: out, Exact: exact, Missing: len(missing)}
}

// Retain measured candidates, including genuine zeroes, before display truncation.
func withoutMissing[T any](rows []T, missing []int) []T {
	if len(missing) == 0 {
		return rows
	}
	out := rows[:0]
	for i, row := range rows {
		if len(missing) > 0 && i == missing[0] {
			missing = missing[1:]
			continue
		}
		out = append(out, row)
	}
	return out
}
