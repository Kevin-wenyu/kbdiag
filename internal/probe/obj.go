package probe

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const objSummarySQL = `
select n.nspname::text, c.relname::text, c.relkind::text, c.oid,
       coalesce(c.relpages::bigint, 0) * current_setting('block_size')::bigint,
       case when exists (select 1 from sys_inherits h where h.inhrelid = c.oid)
            then (select h.inhparent from sys_inherits h where h.inhrelid = c.oid limit 1)
            end
from sys_class c
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
%s
and c.relkind in ('r','p','i','I','S')
order by n.nspname, c.relkind, c.relname`

const objTablesSQL = `
select n.nspname::text, c.relname::text, c.relkind::text, c.oid,
       coalesce(c.relpages::bigint, 0) * current_setting('block_size')::bigint,
       coalesce(c.reltuples::bigint, 0),
       s.n_live_tup, s.n_dead_tup, s.seq_scan,
       s.idx_scan,
       (select h.inhparent from sys_inherits h where h.inhrelid = c.oid limit 1)
from sys_class c
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
left join sys_stat_user_tables s on s.relid = c.oid
%s
and c.relkind in ('r','p')
order by n.nspname, c.relkind, c.relname`

const objIndexesSQL = `
select n.nspname::text, c.relname::text, tn.nspname::text, t.relname::text,
       c.oid, coalesce(c.relpages::bigint, 0) * current_setting('block_size')::bigint,
       case when not sys_is_in_recovery() then s.idx_scan end,
       i.indisprimary, i.indisunique, i.indisvalid, i.indisready,
       case when c.relkind = 'I' then 'parent'
            when exists (select 1 from sys_inherits h where h.inhrelid = c.oid) then 'leaf'
            else 'none' end
from sys_index i
join sys_class c on c.oid = i.indexrelid
join sys_class t on t.oid = i.indrelid
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
join pg_catalog.pg_namespace tn on tn.oid = t.relnamespace
left join sys_stat_user_indexes s on s.indexrelid = c.oid
%s
and t.relkind <> 't'
order by n.nspname, c.relname`

func objBudget(n int) int {
	if n <= 0 {
		return 50
	}
	return n
}

// objScope builds a parameterized schema predicate. It never comma-splits
// schema names and keeps the default exclusion list explicit.
func objScope(schemas []string, all bool) (string, []any) {
	if all {
		return "", nil
	}
	if len(schemas) > 0 {
		return "where n.nspname = ANY($1::text[])", []any{schemas}
	}
	exact := append([]string(nil), facts.DefaultObjExcludedSchemas...)
	patterns := append([]string(nil), facts.DefaultObjExcludedSchemaPatterns...)
	return "where n.nspname <> ALL($1::text[]) and not (n.nspname like any($2::text[]))", []any{exact, patterns}
}

func ObjSummary(ctx context.Context, x *pgx.Conn, o facts.ObjSummaryOptions) facts.ObjSummary {
	predicate, args := objScope(o.Schemas, o.AllSchemas)
	sql := fmt.Sprintf(objSummarySQL, predicate)
	st, reason, objects := collectArgsMeta(ctx, x, facts.ObjSummaryID, "catalog-estimate", sql, args,
		func(r pgx.CollectableRow) (facts.ObjTable, error) {
			var o facts.ObjTable
			var parent *uint32
			err := r.Scan(&o.Schema, &o.Name, &o.Relkind, &o.OID, &o.EstimatedBytes, &parent)
			o.ParentOID = parent
			switch o.Relkind {
			case "p":
				o.PartitionRole = "parent"
			case "r":
				if parent != nil {
					o.PartitionRole = "leaf"
				} else {
					o.PartitionRole = "none"
				}
			case "I":
				o.PartitionRole = "parent"
			case "i":
				if parent != nil {
					o.PartitionRole = "leaf"
				} else {
					o.PartitionRole = "none"
				}
			default:
				o.PartitionRole = "none"
			}
			o.EstimatedBytes *= 1
			o.SubtreeBytes = o.EstimatedBytes
			return o, err
		})
	out := facts.ObjSummary{Status: st, Reason: reason, Exact: o.Exact, ExactBudget: objBudget(o.ExactBudget)}

	if st != facts.StatusOK {
		return out
	}
	// Compute partitioned-table subtree values from direct parent links.
	self := map[uint32]int64{}
	children := map[uint32][]uint32{}
	for _, v := range objects {
		self[v.OID] = v.EstimatedBytes
		if v.ParentOID != nil {
			children[*v.ParentOID] = append(children[*v.ParentOID], v.OID)
		}
	}
	var subtree func(uint32) int64
	subtree = func(id uint32) int64 {
		n := self[id]
		for _, child := range children[id] {
			n += subtree(child)
		}
		return n
	}

	group := map[string]*facts.ObjSummaryRow{}
	for _, v := range objects {
		typ := "table"
		switch v.Relkind {
		case "p":
			typ = "partitioned_table"
		case "i", "I":
			typ = "index"
		case "S":
			typ = "sequence"
		}
		key := v.Schema + "\x00" + typ + "\x00" + v.PartitionRole
		row := group[key]
		if row == nil {
			row = &facts.ObjSummaryRow{Schema: v.Schema, ObjectType: typ, PartitionRole: v.PartitionRole}
			group[key] = row
		}
		row.Objects++
		switch v.Relkind {
		case "p":
			row.EstimatedBytes += 0 // parent size is represented by leaf rows only
		case "S":
			row.EstimatedBytes = 0
		default:
			row.EstimatedBytes += v.EstimatedBytes
		}
	}
	for _, row := range group {
		out.Rows = append(out.Rows, *row)
	}
	sortObjSummary(out.Rows)

	if o.Exact {
		eligible := 0
		for _, v := range objects {
			if v.Relkind != "p" && v.Relkind != "S" {
				eligible++
			}
		}
		attempted := 0
		for _, v := range objects {
			if v.Relkind == "p" || v.Relkind == "S" {
				continue
			}
			if out.ExactComputed >= out.ExactBudget {
				markExactBudgetOverrun(&out.Partial, &out.SkippedCount, &out.SkippedReason, eligible, attempted)
				break
			}
			attempted++
			q := "select pg_relation_size($1::oid)"
			if v.Relkind == "r" {
				q = "select pg_table_size($1::oid)"
			}
			st, _, exact := collectArgsMeta(ctx, x, facts.ObjSummaryID, "exact-budget", q, []any{v.OID},
				func(r pgx.CollectableRow) (int64, error) {
					var n int64
					err := r.Scan(&n)
					return n, err
				})
			out.ExactComputed++
			if st == facts.StatusOK && len(exact) == 1 {
				n := exact[0]
				for i := range out.Rows {
					if out.Rows[i].Schema == v.Schema && out.Rows[i].ObjectType == objType(v.Relkind) && out.Rows[i].PartitionRole == v.PartitionRole {
						if out.Rows[i].ExactBytes == nil {
							out.Rows[i].ExactBytes = &n
						} else {
							*out.Rows[i].ExactBytes += n
						}
					}
				}
			} else {
				out.Partial = true
				out.SkippedCount++
				out.SkippedReason = "exact size budget could not collect every object"
			}
		}
	}
	return out
}

func objType(relkind string) string {
	switch relkind {
	case "p":
		return "partitioned_table"
	case "i", "I":
		return "index"
	case "S":
		return "sequence"
	default:
		return "table"
	}
}

func sortObjSummary(rows []facts.ObjSummaryRow) {
	// Stable, small sorting helper without importing sort in the facts package.
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			a, b := rows[i].Schema+"\x00"+rows[i].ObjectType+"\x00"+rows[i].PartitionRole, rows[j].Schema+"\x00"+rows[j].ObjectType+"\x00"+rows[j].PartitionRole
			if b < a {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
}

func ObjTables(ctx context.Context, x *pgx.Conn, o facts.ObjTablesOptions) facts.ObjTables {
	predicate, args := objScope(o.Schemas, o.AllSchemas)
	sql := fmt.Sprintf(objTablesSQL, predicate)
	st, reason, rows := collectArgsMeta(ctx, x, facts.ObjTablesID, "catalog-estimate", sql, args,
		func(r pgx.CollectableRow) (facts.ObjTable, error) {
			var v facts.ObjTable
			var parent *uint32
			err := r.Scan(&v.Schema, &v.Name, &v.Relkind, &v.OID, &v.EstimatedBytes, &v.EstimatedRows,
				&v.LiveTuples, &v.DeadTuples, &v.SeqScan, &v.IdxScan, &parent)
			v.ParentOID = parent
			v.SubtreeBytes = v.EstimatedBytes
			if v.Relkind == "p" {
				v.PartitionRole = "parent"
			} else if parent != nil {
				v.PartitionRole = "leaf"
			} else {
				v.PartitionRole = "none"
			}
			return v, err
		})
	out := facts.ObjTables{Status: st, Reason: reason, Rows: rows, Exact: o.Exact, ExactBudget: objBudget(o.ExactBudget)}
	if st != facts.StatusOK {
		return out
	}

	setObjTableSubtrees(out.Rows)

	if o.Exact {
		eligible := 0
		for _, row := range out.Rows {
			if row.Relkind != "p" {
				eligible++
			}
		}
		attempted := 0
		for i := range out.Rows {
			if out.Rows[i].Relkind == "p" {
				continue
			}
			if out.ExactComputed >= out.ExactBudget {
				markExactBudgetOverrun(&out.Partial, &out.SkippedCount, &out.SkippedReason, eligible, attempted)
				break
			}
			attempted++
			est, _, exact := collectArgsMeta(ctx, x, facts.ObjTablesID, "exact-budget",
				"select pg_table_size($1::oid)", []any{out.Rows[i].OID},
				func(r pgx.CollectableRow) (int64, error) {
					var n int64
					err := r.Scan(&n)
					return n, err
				})
			out.ExactComputed++
			if est == facts.StatusOK && len(exact) == 1 {
				n := exact[0]
				out.Rows[i].ExactBytes = &n
			} else {
				out.Partial = true
				out.SkippedCount++
				out.SkippedReason = "some exact table sizes were skipped"
			}
		}
	}
	return out
}

// Partition parents have no local heap. V8/V9 ANALYZE can populate their
// relpages with descendant statistics; counting those pages as local storage
// and then adding the leaves doubles the estimate (at every partition level).
func setObjTableSubtrees(rows []facts.ObjTable) {
	parents := map[uint32][]facts.ObjTable{}
	self := map[uint32]int64{}
	for i := range rows {
		if rows[i].Relkind == "p" {
			rows[i].EstimatedBytes = 0
		}
		v := rows[i]
		self[v.OID] = v.EstimatedBytes
	}
	for _, v := range rows {
		if v.ParentOID != nil {
			parents[*v.ParentOID] = append(parents[*v.ParentOID], v)
		}
	}
	var subtree func(uint32) int64
	subtree = func(id uint32) int64 {
		n := self[id]
		for _, child := range parents[id] {
			n += subtree(child.OID)
		}
		return n
	}
	for i := range rows {
		rows[i].SubtreeBytes = subtree(rows[i].OID)
	}
}

func ObjIndexes(ctx context.Context, x *pgx.Conn, o facts.ObjIndexesOptions) facts.ObjIndexes {
	predicate, args := objScope(o.Schemas, o.AllSchemas)
	sql := fmt.Sprintf(objIndexesSQL, predicate)

	var standby bool
	sst, _, isRecovery := collectMeta(ctx, x, "obj.context", "recovery-role",
		"select sys_is_in_recovery()", func(r pgx.CollectableRow) (bool, error) {
			var v bool
			err := r.Scan(&v)
			return v, err
		})
	if sst == facts.StatusOK && len(isRecovery) == 1 {
		standby = isRecovery[0]
	}

	st, reason, rows := collectArgsMeta(ctx, x, facts.ObjIndexesID, "catalog-estimate", sql, args,
		func(r pgx.CollectableRow) (facts.ObjIndex, error) {
			var v facts.ObjIndex
			err := r.Scan(&v.Schema, &v.Name, &v.TableSchema, &v.TableName, &v.OID, &v.EstimatedBytes,
				&v.IdxScan, &v.IsPrimary, &v.IsUnique, &v.IsValid, &v.IsReady, &v.PartitionRole)
			v.IsLive = v.IsValid && v.IsReady
			return v, err
		})
	out := facts.ObjIndexes{Status: st, Reason: reason, Rows: rows, Standby: standby, Exact: o.Exact, ExactBudget: objBudget(o.ExactBudget)}
	if st != facts.StatusOK {
		return out
	}
	if o.Exact {
		attempted := 0
		for i := range out.Rows {
			if out.ExactComputed >= out.ExactBudget {
				markExactBudgetOverrun(&out.Partial, &out.SkippedCount, &out.SkippedReason, len(out.Rows), attempted)
				break
			}
			attempted++
			est, _, exact := collectArgsMeta(ctx, x, facts.ObjIndexesID, "exact-budget",
				"select pg_relation_size($1::oid)", []any{out.Rows[i].OID},
				func(r pgx.CollectableRow) (int64, error) {
					var n int64
					err := r.Scan(&n)
					return n, err
				})
			out.ExactComputed++
			if est == facts.StatusOK && len(exact) == 1 {
				n := exact[0]
				out.Rows[i].ExactBytes = &n
			} else {
				out.Partial = true
				out.SkippedCount++
				out.SkippedReason = "some exact index sizes were skipped"
			}
		}
	}
	return out
}

func markExactBudgetOverrun(partial *bool, skippedCount *int, skippedReason *string, eligible, attempted int) {
	*partial = true
	if unattempted := eligible - attempted; unattempted > 0 {
		*skippedCount += unattempted
	}
	if *skippedReason == "" {
		*skippedReason = "exact size budget exceeded"
	}
}
