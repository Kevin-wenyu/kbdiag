package probe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/jackc/pgx/v5"
)

// Parameter bindings never enter debug output. Matching is always by ID,
// database and user, never SQL text. No EXPLAIN is executed on this path.
const sqlShowSQL = sqlTopSQL + `
where s.queryid = $1::bigint
  and ($2::text is null or d.datname = $2::text)
  and ($3::text is null or pg_get_userbyid(s.userid)::text = $3::text)
order by s.dbid, s.userid`

const sqlShowActiveSQL = `
select a.datid, a.usesysid, a.queryid, a.pid,
       extract(epoch from now() - a.query_start)::float8,
       a.wait_event_type::text, a.wait_event::text
from sys_stat_activity a
where a.state = 'active' and a.pid <> pg_backend_pid()
  and a.queryid = $1::bigint
  and ($2::text is null or a.datname = $2::text)
  and ($3::text is null or a.usename = $3::text)
order by a.datid, a.usesysid, a.pid`

func optionalSQLShow(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// SQLShow collects a cumulative profile and independently reports activity coverage.
func SQLShow(ctx context.Context, x *pgx.Conn, c facts.Context, o facts.SQLShowOptions) facts.SQLShow {
	out := facts.SQLShow{ActiveStatus: facts.StatusSkipped, ActiveReason: "unavailable: sys_stat_activity.queryid capability is absent"}
	start := time.Now()
	var schema, track *string
	err := x.QueryRow(ctx, topCheckSQL).Scan(&schema, &track)
	st, reason := facts.StatusOK, ""
	if err != nil {
		st, reason = classify(err)
	}
	RecordDebug(ctx, facts.SQLShowID, "extension-check", topCheckSQL, 0, time.Since(start), st, err)
	if err == nil {
		st, reason = topCollecting(schema != nil, track, c.Database)
	}
	out.Status, out.Reason = st, reason
	args := []any{o.QueryID, optionalSQLShow(o.SQLDB), optionalSQLShow(o.SQLUser)}
	if st == facts.StatusOK {
		out.Track = *track
		view := pgx.Identifier{*schema, "sys_stat_statements"}.Sanitize()
		// Extend the select without changing the established top column order.
		sql := fmt.Sprintf(sqlShowSQL, view)
		sql = strings.Replace(sql, "s.temp_blks_written, s.query", "s.temp_blks_written, s.query, s.dbid, s.userid", 1)
		out.Status, out.Reason, out.Rows = collectArgsMeta(ctx, x, facts.SQLShowID, "cumulative-identity", sql, args, func(r pgx.CollectableRow) (facts.SQLProfile, error) {
			var p facts.SQLProfile
			s := &p.Statement
			err := r.Scan(&s.QueryID, &s.Username, &s.Datname, &s.Calls, &s.TotalExecS, &s.MeanExecS, &s.MaxExecS, &s.Rows, &s.SharedBlksHit, &s.SharedBlksRead, &s.TempBlksWritten, &s.Query, &p.DBID, &p.UserID)
			return p, err
		})
		if out.Status == facts.StatusOK && len(out.Rows) == 0 {
			out.Status, out.Reason = topEmpty(*track)
		}
	}
	if !c.Caps.HasActivityQueryID {
		RecordDebug(ctx, facts.SQLShowActiveID, "unavailable-no-queryid", "", 0, 0, out.ActiveStatus, nil)
		return out
	}
	out.ActiveStatus, out.ActiveReason = trackActivities(ctx, x)
	if out.ActiveStatus != facts.StatusOK {
		return out
	}
	out.ActiveStatus, out.ActiveReason, out.Active = collectArgsMeta(ctx, x, facts.SQLShowActiveID, "activity-queryid", sqlShowActiveSQL, args, func(r pgx.CollectableRow) (facts.SQLActive, error) {
		var a facts.SQLActive
		err := r.Scan(&a.DBID, &a.UserID, &a.QueryID, &a.PID, &a.QueryAgeS, &a.WaitEventType, &a.WaitEvent)
		return a, err
	})
	return out
}
