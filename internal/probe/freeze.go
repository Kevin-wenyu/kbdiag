package probe

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// freezeDatabasesSQL is freeze.databases.
// Source: written for kbdiag against the KES V8R6 manual (help.kingbase.com.cn/v8,
// 系统表 sys_database; age, mxid_age). Stage 0 capture (freeze_*_db): kbdiag_ro
// sees every row; a standby reports the same ages as the primary (the
// catalog is replicated, age() counts from the replayed next xid).
// Not run on a VM yet.
const freezeDatabasesSQL = `
select datname::text, datfrozenxid::text, age(datfrozenxid)::bigint, datminmxid::text, mxid_age(datminmxid)::bigint, datallowconn
from sys_database
order by greatest(age(datfrozenxid)::bigint, mxid_age(datminmxid)::bigint) desc, age(datfrozenxid) desc, datname`

// freezeTablesSQL is freeze.tables: every relation of the current database
// that carries a frozen xid. relfrozenxid 0 (InvalidTransactionId) is left
// out: the stage 0 capture (freeze_*_rel) has _kingbase_loginfo and its
// TOAST table with relfrozenxid 0, and age(0) reads 2147483647, which would
// look past every limit. The xid is compared as text: xid has no <> with
// integers in a PG12 kernel. Names are qualified so the reader can VACUUM
// them. The size is relpages × block_size, not pg_total_relation_size: that
// one takes AccessShareLock on every relation, and a single VACUUM FULL or
// TRUNCATE (common while fighting wraparound) would fail the whole probe on
// lock_timeout. The schema comes from pg_namespace: KES's sys_namespace hides
// pg_toast% and pg_temp%, which would drop TOAST and temporary tables, and
// temporary tables are the ones autovacuum cannot freeze (VM 2026-09-28).
const freezeTablesSQL = `
select n.nspname::text || '.' || c.relname::text, c.relkind::text,
       c.relfrozenxid::text, age(c.relfrozenxid)::bigint, c.relminmxid::text, mxid_age(c.relminmxid)::bigint,
       c.relpages::bigint * current_setting('block_size')::bigint
from sys_class c join pg_catalog.pg_namespace n on n.oid = c.relnamespace
where c.relkind in ('r', 'm', 't') and c.relfrozenxid::text <> '0'
order by greatest(age(c.relfrozenxid)::bigint, mxid_age(c.relminmxid)::bigint) desc, age(c.relfrozenxid) desc, 1`

// freezeLimitsSQL is freeze.limits (stage 0 capture freeze_*_settings).
const freezeLimitsSQL = `
select current_setting('autovacuum_freeze_max_age')::bigint,
       current_setting('autovacuum_multixact_freeze_max_age')::bigint,
       current_setting('vacuum_freeze_table_age')::bigint`

func FreezeDatabases(ctx context.Context, x *pgx.Conn) facts.FreezeDatabases {
	st, reason, out := collectMeta(ctx, x, facts.FreezeDatabasesID, "default", freezeDatabasesSQL, func(r pgx.CollectableRow) (facts.FrozenDatabase, error) {
		var d facts.FrozenDatabase
		var fxid, mxid string
		if err := r.Scan(&d.Datname, &fxid, &d.XIDAge, &mxid, &d.MXIDAge, &d.AllowConn); err != nil {
			return d, err
		}
		var err error
		if d.DatFrozenXID, err = parseXID(fxid); err != nil {
			return d, err
		}
		if d.DatMinMXID, err = parseXID(mxid); err != nil {
			return d, err
		}
		return d, nil
	})
	return facts.FreezeDatabases{Status: st, Reason: reason, Rows: out}
}

func FreezeTables(ctx context.Context, x *pgx.Conn) facts.FreezeTables {
	return FreezeTablesInSchemas(ctx, x, nil, true)
}

// FreezeTablesInSchemas narrows table evidence by the catalog's actual schema
// name, including quoted identifiers containing dots. DB-level freeze must still
// use FreezeDatabases without a schema filter. Empty schemas includes all
// schemas in the current database so pg_temp/pg_toast/pg_catalog freeze
// blockers are never hidden by default.
func FreezeTablesInSchemas(ctx context.Context, x *pgx.Conn, schemas []string, allSchemas bool) facts.FreezeTables {
	sql := freezeTablesSQL
	var args []any
	if !allSchemas && len(schemas) > 0 {
		sql = strings.Replace(sql, "order by greatest", "and n.nspname::text = any($1::text[])\norder by greatest", 1)
		args = []any{schemas}
	}
	st, reason, out := collectArgs(ctx, x, sql, args, func(r pgx.CollectableRow) (facts.FrozenTable, error) {
		var t facts.FrozenTable
		var fxid, mxid string
		if err := r.Scan(&t.Relation, &t.Relkind, &fxid, &t.XIDAge, &mxid, &t.MXIDAge, &t.HeapBytesEst); err != nil {
			return t, err
		}
		var err error
		if t.RelFrozenXID, err = parseXID(fxid); err != nil {
			return t, err
		}
		if t.RelMinMXID, err = parseXID(mxid); err != nil {
			return t, err
		}
		return t, nil
	})
	return facts.FreezeTables{Status: st, Reason: reason, Rows: out}
}

func FreezeLimits(ctx context.Context, x *pgx.Conn) facts.FreezeLimits {
	st, reason, out := collectMeta(ctx, x, facts.FreezeLimitsID, "default", freezeLimitsSQL, func(r pgx.CollectableRow) (facts.FreezeLimit, error) {
		var l facts.FreezeLimit
		err := r.Scan(&l.FreezeMaxAge, &l.MultiFreezeMaxAge, &l.FreezeTableAge)
		return l, err
	})
	return facts.FreezeLimits{Status: st, Reason: reason, Rows: out}
}
