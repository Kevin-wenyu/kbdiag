package probe

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

const objSummarySQL = `
select n.nspname::text, c.relname::text, c.relkind::text, c.oid,
       coalesce(c.relpages::bigint, 0) * current_setting('block_size')::bigint,
       case when c.oid is not null and exists (select 1 from sys_inherits h where h.inhrelid = c.oid)
            then (select h.inhparent from sys_inherits h where h.inhrelid = c.oid limit 1)
            end
from pg_catalog.pg_namespace n
left join sys_class c on c.relnamespace = n.oid and c.relkind in ('r','p','i','I','S')
%s
order by n.nspname, c.relkind nulls first, c.relname nulls first`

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
       i.indisprimary, i.indisunique, i.indisvalid, i.indisready, i.indislive,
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
		return 20
	}
	return n
}

// objScope builds a parameterized schema predicate. It never comma-splits
// schema names and keeps the default exclusion list explicit.
func objScope(schemas []string, all bool) (string, []any) {
	return schemaScope("n.nspname", schemas, all)
}

func schemaScope(schemaCol string, schemas []string, all bool) (string, []any) {
	if all {
		return "where true", nil
	}
	if len(schemas) > 0 {
		return "where " + schemaCol + " = ANY($1::text[])", []any{schemas}
	}
	exact := append([]string(nil), facts.DefaultObjExcludedSchemas...)
	patterns := append([]string(nil), facts.DefaultObjExcludedSchemaPatterns...)
	return fmt.Sprintf("where %s <> ALL($1::text[]) and not exists (select 1 from unnest($2::text[]) p where %s like p escape '\\')", schemaCol, schemaCol), []any{exact, patterns}
}

func objTargetPredicate(target, schemaCol, nameCol string, nextParam int) (string, []any) {
	if target == "" {
		return "", nil
	}
	tSchema, tName, hasSchema, ok := facts.ParseSQLTarget(target)
	if !ok {
		return fmt.Sprintf(" and (%s = $%d or (%s || '.' || %s) = $%d)", nameCol, nextParam, schemaCol, nameCol, nextParam), []any{target}
	}
	if hasSchema {
		return fmt.Sprintf(" and %s = $%d and %s = $%d", schemaCol, nextParam, nameCol, nextParam+1), []any{tSchema, tName}
	}
	return fmt.Sprintf(" and %s = $%d", nameCol, nextParam), []any{tName}
}

type objSummaryScan struct {
	table  facts.ObjTable
	hasObj bool
}

func ObjSummary(ctx context.Context, x *pgx.Conn, o facts.ObjSummaryOptions) facts.ObjSummary {
	predicate, args := objScope(o.Schemas, o.AllSchemas)
	sql := fmt.Sprintf(objSummarySQL, predicate)
	st, reason, scanned := collectArgsMeta(ctx, x, facts.ObjSummaryID, "catalog-estimate", sql, args,
		func(r pgx.CollectableRow) (objSummaryScan, error) {
			var s objSummaryScan
			var relname, relkind *string
			var oid, parent *uint32
			if err := r.Scan(&s.table.Schema, &relname, &relkind, &oid, &s.table.EstimatedBytes, &parent); err != nil {
				return s, err
			}
			if oid == nil || relname == nil || relkind == nil {
				return s, nil
			}
			s.hasObj = true
			o := &s.table
			o.Name = *relname
			o.Relkind = *relkind
			o.OID = *oid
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
			o.SubtreeBytes = o.EstimatedBytes
			return s, nil
		})
	out := facts.ObjSummary{Status: st, Reason: reason, Exact: o.Exact, ExactBudget: objBudget(o.ExactBudget)}

	if st != facts.StatusOK {
		return out
	}

	objects := make([]facts.ObjTable, 0, len(scanned))
	emptySeen := map[string]bool{}
	nonEmpty := map[string]bool{}
	for _, it := range scanned {
		if !it.hasObj {
			emptySeen[it.table.Schema] = true
			continue
		}
		nonEmpty[it.table.Schema] = true
		objects = append(objects, it.table)
	}
	for schema := range emptySeen {
		if !nonEmpty[schema] {
			out.EmptySchemas = append(out.EmptySchemas, schema)
		}
	}
	slices.Sort(out.EmptySchemas)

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
	slices.SortFunc(rows, func(a, b facts.ObjSummaryRow) int {
		if c := strings.Compare(a.Schema, b.Schema); c != 0 {
			return c
		}
		if c := strings.Compare(a.ObjectType, b.ObjectType); c != 0 {
			return c
		}
		return strings.Compare(a.PartitionRole, b.PartitionRole)
	})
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
	tPred, tArgs := objTargetPredicate(o.Target, "n.nspname::text", "c.relname::text", len(args)+1)
	predicate += tPred
	args = append(args, tArgs...)
	sql := fmt.Sprintf(objIndexesSQL, predicate)

	variant := "catalog-estimate"
	if o.Target != "" {
		variant = "target-lookup"
	}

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

	st, reason, rows := collectArgsMeta(ctx, x, facts.ObjIndexesID, variant, sql, args,
		func(r pgx.CollectableRow) (facts.ObjIndex, error) {
			var v facts.ObjIndex
			err := r.Scan(&v.Schema, &v.Name, &v.TableSchema, &v.TableName, &v.OID, &v.EstimatedBytes,
				&v.IdxScan, &v.IsPrimary, &v.IsUnique, &v.IsValid, &v.IsReady, &v.IsLive, &v.PartitionRole)
			return v, err
		})
	out := facts.ObjIndexes{Status: st, Reason: reason, Rows: rows, Standby: standby, Exact: o.Exact, ExactBudget: objBudget(o.ExactBudget)}
	if st != facts.StatusOK {
		return out
	}
	if o.Target != "" {
		filtered := out.Rows[:0]
		for _, row := range out.Rows {
			if facts.MatchSQLTarget(row.Schema, row.Name, o.Target) {
				filtered = append(filtered, row)
			}
		}
		out.Rows = filtered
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

const objIndexDetailSQL = `
select c.oid, n.nspname::text, c.relname::text, tn.nspname::text, t.relname::text,
       t.oid, am.amname::text, ts.spcname::text,
       coalesce(c.relpages::bigint, 0) * current_setting('block_size')::bigint,
       coalesce(c.reltuples::bigint, 0),
       case when not sys_is_in_recovery() then s.idx_scan end,
       case when not sys_is_in_recovery() then s.idx_tup_read end,
       case when not sys_is_in_recovery() then s.idx_tup_fetch end,
       case when not sys_is_in_recovery() then st.seq_scan end,
       case when not sys_is_in_recovery() then st.idx_scan end,
       i.indisprimary, i.indisunique, i.indisvalid, i.indisready, i.indislive,
       sd.stats_reset::text, sys_is_in_recovery()
from sys_index i
join sys_class c on c.oid = i.indexrelid
join sys_class t on t.oid = i.indrelid
join pg_catalog.pg_namespace n on n.oid = c.relnamespace
join pg_catalog.pg_namespace tn on tn.oid = t.relnamespace
join sys_am am on am.oid = c.relam
join sys_database d on d.datname = current_database()
left join sys_tablespace ts on ts.oid = case when c.reltablespace = 0 then d.dattablespace else c.reltablespace end
left join sys_stat_all_indexes s on s.indexrelid = c.oid
left join sys_stat_all_tables st on st.relid = t.oid
left join sys_stat_database sd on sd.datid = d.oid
where c.oid = $1::oid`

// ObjIndexDetailByOID measures only the resolved target. Optional queries cannot
// discard the catalog profile when a lock timeout or privilege check fails.
func ObjIndexDetailByOID(ctx context.Context, x *pgx.Conn, oid uint32, exact bool) facts.ObjIndexDetail {
	var standby bool
	st, reason, rows := collectArgsMeta(ctx, x, facts.ObjIndexDetailID, "catalog-profile", objIndexDetailSQL, []any{oid},
		func(r pgx.CollectableRow) (facts.ObjIndexDetailRow, error) {
			var v facts.ObjIndexDetailRow
			err := r.Scan(&v.OID, &v.Schema, &v.Name, &v.TableSchema, &v.TableName, &v.TableOID,
				&v.AccessMethod, &v.Tablespace, &v.EstimatedBytes, &v.EstimatedRows,
				&v.IdxScan, &v.IdxTupRead, &v.IdxTupFetch, &v.TableSeqScan, &v.TableIdxScan,
				&v.IsPrimary, &v.IsUnique, &v.IsValid, &v.IsReady, &v.IsLive, &v.StatsReset, &standby)
			if standby {
				v.IdxScan, v.IdxTupRead, v.IdxTupFetch, v.TableSeqScan, v.TableIdxScan = nil, nil, nil, nil, nil
			}
			return v, err
		})
	out := facts.ObjIndexDetail{Status: st, Reason: reason, Rows: rows, Standby: standby, Exact: exact}
	if st != facts.StatusOK || len(rows) == 0 {
		if st == facts.StatusOK {
			out.Rows = []facts.ObjIndexDetailRow{}
		}
		return out
	}
	out.StatsReset = rows[0].StatsReset
	if exact {
		est, why, sizes := collectArgsMeta(ctx, x, facts.ObjIndexDetailID, "exact-target",
			"select pg_relation_size(c.oid) from sys_class c where c.oid = $1::oid", []any{oid},
			func(r pgx.CollectableRow) (*int64, error) {
				var n *int64
				err := r.Scan(&n)
				return n, err
			})
		if est == facts.StatusOK && len(sizes) == 1 && sizes[0] != nil {
			out.Rows[0].ExactBytes = sizes[0]
		} else {
			out.ExactPartial, out.ExactError = true, why
			if why == "" {
				out.ExactError = "exact size unavailable for resolved index"
			}
		}
	}
	dst, why, defs := collectArgsMeta(ctx, x, facts.ObjIndexDetailID, "index-definition",
		"select pg_get_indexdef(c.oid) from sys_class c where c.oid = $1::oid", []any{oid},
		func(r pgx.CollectableRow) (*string, error) {
			var def *string
			err := r.Scan(&def)
			return def, err
		})
	if dst == facts.StatusOK && len(defs) == 1 && defs[0] != nil {
		out.Rows[0].IndexDef = defs[0]
	} else {
		out.DefError = why
		if why == "" {
			out.DefError = "definition unavailable for resolved index"
		}
	}
	return out
}
