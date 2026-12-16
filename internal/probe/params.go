package probe

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// paramsChangedSQL is params.changed: every parameter someone set. Left out:
// default; override (fixed at build or initdb: block_size, data_checksums);
// client and session (this connection's own: kbdiag sends application_name,
// lock_timeout and the like at startup, stage 0 shows ksql's
// application_name as client). A pending restart is listed whatever the
// source: a parameter at its default that ALTER SYSTEM changed stays
// source default until the restart (VM 2026-09-28, pending_restart.sh).
// Source: written for kbdiag against the KES V8R6 manual (help.kingbase.com.cn/v8,
// 系统视图 sys_settings). Stage 0 capture (params_*_nondefault): 509 rows
// for system, 482 for kbdiag_ro, which also gets sourcefile and sourceline
// as NULL.
const paramsBaseSQL = `
select name::text, setting, unit, source, sourcefile, sourceline, boot_val, reset_val, context, pending_restart
from sys_settings`
const paramsChangedSQL = paramsBaseSQL + `
where source not in ('default', 'override', 'client', 'session') or pending_restart
order by name`

const paramsCanReadAllSQL = `
select current_setting('is_superuser') = 'on'
    or exists (
         select 1
         from sys_roles
         where rolname in ('sys_read_all_settings', 'pg_read_all_settings')
           and pg_has_role(oid, 'USAGE')
       )`

func ParamsChanged(ctx context.Context, x *pgx.Conn) facts.ParamsChanged {
	return ParamsNamed(ctx, x, "")
}

func ParamsNamed(ctx context.Context, x *pgx.Conn, name string) facts.ParamsChanged {
	q, variant := paramsChangedSQL, "default"
	var args []any
	if name != "" {
		q, variant, args = paramsBaseSQL+" where name = $1", "named", []any{name}
	}
	st, reason, out := collectArgsMeta(ctx, x, facts.ParamsChangedID, variant, q, args, func(r pgx.CollectableRow) (facts.Param, error) {
		var p facts.Param
		err := r.Scan(&p.Name, &p.Setting, &p.Unit, &p.Source, &p.Sourcefile, &p.Sourceline, &p.BootVal, &p.ResetVal, &p.Context, &p.PendingRestart)
		return p, err
	})
	if st != facts.StatusOK {
		return facts.ParamsChanged{Status: st, Reason: reason}
	}
	if name != "" {
		if len(out) == 0 {
			return facts.ParamsChanged{Status: facts.StatusSkipped, Reason: "parameter unknown or not visible to this role"}
		}
		// Only the inventory needs to establish visibility of other settings.
		return facts.RedactParams(facts.ParamsChanged{Status: facts.StatusOK, Rows: out, Named: true})
	}
	vst, vreason, vis := collectMeta(ctx, x, facts.ParamsChangedID, "visibility", paramsCanReadAllSQL, pgx.RowTo[bool])
	if vst != facts.StatusOK || len(vis) != 1 {
		if vst == facts.StatusOK {
			vst, vreason = facts.StatusError, "params visibility check returned no rows"
		}
		return facts.ParamsChanged{Status: vst, Reason: vreason}
	}
	return facts.RedactParams(facts.ParamsChanged{Status: facts.StatusOK, Rows: out, Restricted: !vis[0]})
}
