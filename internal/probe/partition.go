package probe

import (
	"context"
	"fmt"
	"sort"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
)

// Keep both ends of every edge. Filtering nspname here would create false roots.
const partitionsSQL = `
select c.oid, coalesce(h.inhparent,0::oid), n.nspname::text, c.relname::text, c.relkind::text,
       case pt.partstrat when 'r' then 'RANGE' when 'l' then 'LIST' when 'h' then 'HASH' else '-' end,
       coalesce(pt.partdefid,0::oid),
       array(select coalesce(quote_ident(a.attname::text),'<expression>')
             from unnest(pt.partattrs::smallint[]) with ordinality k(num,ord)
             left join sys_attribute a on a.attrelid=c.oid and a.attnum=k.num and a.attnum>0 and not a.attisdropped
             order by k.ord),
       case when c.relkind='r' and c.relpages>=0 then c.relpages::bigint*current_setting('block_size')::bigint else -1 end,
       not coalesce(has_schema_privilege(n.oid,'USAGE'),false), c.relispartition
from sys_class c
join sys_namespace n on n.oid=c.relnamespace
left join sys_inherits h on h.inhrelid=c.oid and c.relispartition
left join sys_partitioned_table pt on pt.partrelid=c.oid
where c.relkind='p' or (c.relispartition and c.relkind in ('r','f'))
order by n.nspname,c.relname,c.oid`

func Partitions(ctx context.Context, x *pgx.Conn) facts.Partitions {
	st, reason, rows := collectMeta(ctx, x, facts.PartitionSummaryID, "catalog", partitionsSQL, func(r pgx.CollectableRow) (facts.Partition, error) {
		var p facts.Partition
		var attached bool
		err := r.Scan(&p.OID, &p.Parent, &p.Schema, &p.Name, &p.Kind, &p.Strategy, &p.DefaultOID, &p.Keys, &p.Bytes, &p.Hidden, &attached)
		if attached && p.Parent == 0 {
			return p, fmt.Errorf("partition parent edge unavailable")
		}
		return p, err
	})
	return facts.Partitions{Status: st, Reason: reason, Rows: rows}
}

// Partition bounds contain constants, not table Vars. Passing the table OID
// to pg_get_expr takes a relation lock on both V8 and V9. Never retry with it.
const partitionBoundsSQL = `
select c.oid, h.inhparent, pg_get_expr(c.relpartbound, 0::oid)
from sys_class c
join sys_inherits h on h.inhrelid = c.oid
where c.oid = any($1::oid[]) and c.relispartition and has_schema_privilege(c.relnamespace, 'USAGE')`

const partitionBoundOneSQL = `
select h.inhparent, pg_get_expr(c.relpartbound, 0::oid)
from sys_class c
join sys_inherits h on h.inhrelid = c.oid
where c.oid = $1::oid and c.relispartition and has_schema_privilege(c.relnamespace, 'USAGE')`

func PartitionBounds(ctx context.Context, x *pgx.Conn, parents map[uint32]uint32) facts.PartitionBounds {
	ids := make([]uint32, 0, len(parents))
	for id := range parents {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	type bound struct {
		id, parent uint32
		text       *string
	}
	st, reason, rows := collectArgsMeta(ctx, x, facts.PartitionBoundsID, "catalog-zero-oid", partitionBoundsSQL, []any{ids}, func(r pgx.CollectableRow) (bound, error) {
		var b bound
		err := r.Scan(&b.id, &b.parent, &b.text)
		return b, err
	})
	out := facts.PartitionBounds{Status: st, Reason: reason, Values: map[uint32]string{}}
	if st == facts.StatusOK {
		for _, b := range rows {
			if b.text != nil && parents[b.id] == b.parent {
				out.Values[b.id] = *b.text
			}
		}
		if len(out.Values) != len(ids) {
			out.Status = facts.StatusSkipped
			out.Reason = "partition bounds changed or unavailable"
		}
		return out
	}
	// If the batch expression decode failed (for example, one partition has an
	// expression that cannot be decoded with 0::oid), degrade per-row without
	// dropping the rest of the table.
	if st == facts.StatusError && len(ids) > 1 && ctx.Err() == nil {
		var failed int
		for _, id := range ids {
			if ctx.Err() != nil {
				break
			}
			var parent uint32
			var text *string
			if err := x.QueryRow(ctx, partitionBoundOneSQL, id).Scan(&parent, &text); err != nil {
				failed++
				continue
			}
			if text != nil && parents[id] == parent {
				out.Values[id] = *text
			} else {
				failed++
			}
		}
		if len(out.Values) > 0 {
			out.Status = facts.StatusSkipped
			out.Reason = fmt.Sprintf("%d of %d partition bounds unavailable via catalog-only decode", failed, len(ids))
		}
	}
	return out
}
