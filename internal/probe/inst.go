package probe

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// instInfoSQL is inst.info.
// Source: written for kbdiag against the KES V8R6 manual
// (help.kingbase.com.cn/v8: 系统信息函数 sys_postmaster_start_time;
// 动态性能视图 sys_stat_database; 系统视图 sys_settings), checked
// 2026-09-24 on node1/node2. KES notes:
//   - connections is sum(numbackends): backends connected to a database,
//     visible to any user (sys_stat_activity masks backend_type)
//   - data_directory goes through sys_settings, not current_setting(),
//     so a user without the right sees NULL instead of an error
//   - version() is the full text; InstInfo keeps only the version number
const instInfoSQL = `
select version(),
       sys_postmaster_start_time(),
       round(extract(epoch from now() - sys_postmaster_start_time())::numeric, 1)::float8,
       (select coalesce(sum(numbackends), 0) from sys_stat_database)::int,
       current_setting('max_connections')::int,
       current_setting('superuser_reserved_connections')::int,
       (select setting from sys_settings where name = 'data_directory'),
       current_setting('port')::int`

// instDatabasesSQL is inst.databases. pg_database_size needs CONNECT on the
// database (size functions only have the pg_ prefix in KES).
const instDatabasesSQL = `
select datname::text,
       case when has_database_privilege(oid, 'CONNECT') then pg_database_size(oid) end
from sys_database
where not datistemplate
order by datname`

// instDownstreamsSQL is inst.downstreams: one row per walsender feeding a
// downstream, whatever its state.
// Source: written for kbdiag against the KES V8R6 manual (help.kingbase.com.cn/v8,
// 动态性能视图 sys_stat_replication), columns read 2026-09-26 on node1.
// KES notes:
//   - sync_state is kept raw: with repmgr the lab reports quorum, not sync/async
//   - host() drops the /32 that inet::text would add
//   - unlike PG, a user without sys_monitor sees every column (kbdiag_ro,
//     2026-09-26); NULL state/sync_state is still handled as masked
const instDownstreamsSQL = `
select application_name::text, host(client_addr), state::text, sync_state::text
from sys_stat_replication
order by application_name, pid`

// instUpstreamSQL is inst.upstream: the WAL receiver of a standby, no row
// when there is none.
// Source: written for kbdiag against the KES V8R6 manual (help.kingbase.com.cn/v8,
// 动态性能视图 sys_stat_wal_receiver), columns read 2026-09-26 on node2.
// KES notes:
//   - pg_is_wal_receiver_up() does not exist; the status column is the answer
//   - the view names no repmgr node, only sender_host:sender_port
//   - unlike PG, a user without sys_monitor sees every column (kbdiag_ro,
//     2026-09-26); a row of NULLs is still handled as masked
//
// wal_receiver_timeout is read from sys_settings and converted by its own
// unit (ms in PG12), like checkpoint.settings; 0 means disabled. received_tli
// comes from sys_stat_wal_receiver (PG12+/KES V8R6+); it is appended last so
// the six original columns keep their order. Not yet run on a VM (plan
// stage 13).
const instUpstreamSQL = `
select status::text, sender_host::text, sender_port, slot_name::text,
       round(extract(epoch from now() - last_msg_receipt_time)::numeric, 1)::float8,
       (select setting::numeric * case unit when 'ms' then 0.001 when 's' then 1 when 'min' then 60 else 1 end
        from sys_settings where name = 'wal_receiver_timeout')::float8,
       received_tli
from sys_stat_wal_receiver`

func InstInfo(ctx context.Context, x *pgx.Conn) facts.InstInfo {
	st, reason, out := collectMeta(ctx, x, facts.InstInfoID, "default", instInfoSQL, func(r pgx.CollectableRow) (facts.Info, error) {
		var i facts.Info
		err := r.Scan(&i.Version, &i.StartTime, &i.UptimeS, &i.Connections, &i.MaxConnections, &i.SuperuserReserved, &i.DataDirectory, &i.Port)
		i.Version = versionNumber(i.Version)
		return i, err
	})
	return facts.InstInfo{Status: st, Reason: reason, Rows: out}
}

func InstDatabases(ctx context.Context, x *pgx.Conn) facts.InstDatabases {
	st, reason, out := collectMeta(ctx, x, facts.InstDatabasesID, "default", instDatabasesSQL, func(r pgx.CollectableRow) (facts.Database, error) {
		var d facts.Database
		err := r.Scan(&d.Datname, &d.SizeBytes)
		return d, err
	})
	return facts.InstDatabases{Status: st, Reason: reason, Rows: out}
}

func InstDownstreams(ctx context.Context, x *pgx.Conn) facts.InstDownstreams {
	st, reason, out := collectMeta(ctx, x, facts.InstDownstreamsID, "default", instDownstreamsSQL, func(r pgx.CollectableRow) (facts.Downstream, error) {
		var d facts.Downstream
		err := r.Scan(&d.ApplicationName, &d.ClientAddr, &d.State, &d.SyncState)
		return d, err
	})
	return facts.InstDownstreams{Status: st, Reason: reason, Rows: out}
}

// InstUpstream reads the WAL receiver. A primary has none to read.
func InstUpstream(ctx context.Context, x *pgx.Conn, c facts.Context) facts.InstUpstream {
	if c.Role != "standby" {
		return facts.InstUpstream{Status: facts.StatusNotApplicable, Reason: "primary"}
	}
	st, reason, out := collectMeta(ctx, x, facts.InstUpstreamID, "default", instUpstreamSQL, func(r pgx.CollectableRow) (facts.Upstream, error) {
		var u facts.Upstream
		err := r.Scan(&u.Status, &u.SenderHost, &u.SenderPort, &u.SlotName, &u.LastMsgAgeS, &u.WALReceiverTimeoutS, &u.ReceivedTLI)
		return u, err
	})
	return facts.InstUpstream{Status: st, Reason: reason, Rows: out}
}

// statfs is swapped out in tests.
var statfs = statfsOS

// InstDisk reads the filesystem holding data_directory. It is the one probe
// that is not SQL: KES has no function for free disk space, so it only works
// when kbdiag runs on the database host over a local Unix socket. A TCP
// loopback connection may be port-forwarded to another machine with the same
// data_directory path, so loopback is treated as not_applicable rather than
// risking a false local disk reading.
// InstDisk reads the filesystem holding data_directory. It is the one probe
// that touches files directly; everywhere else only SQL runs. On localhost
// over TCP it is not_applicable, never trusted as the server host.
func InstDisk(i facts.InstInfo, socket, loopback bool) facts.InstDisk {
	return InstDiskContext(context.Background(), i, socket, loopback)
}

// InstDiskContext bounds local statfs work with ctx so stalled filesystems
// cannot escape --total-timeout or signal cancellation.
func InstDiskContext(ctx context.Context, i facts.InstInfo, socket, loopback bool) facts.InstDisk {
	if !socket {
		if loopback {
			return facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "TCP loopback may be port-forwarded to another host; connect via local Unix socket to inspect host disks"}
		}
		return facts.InstDisk{Status: facts.StatusNotApplicable, Reason: "remote connection"}
	}
	if i.Status != facts.StatusOK || len(i.Rows) == 0 {
		return facts.InstDisk{Status: facts.StatusSkipped, Reason: "inst.info was not collected, so data_directory is unknown"}
	}
	dir := i.Rows[0].DataDirectory
	if dir == nil {
		return facts.InstDisk{Status: facts.StatusSkipped, Reason: "insufficient_privilege: data_directory is not visible"}
	}
	d, err := runLocalIO(ctx, func() (facts.Disk, error) { return statfs(*dir) })
	if err != nil {
		st, reason := classifyLocalIOErr(err)
		return facts.InstDisk{Status: st, Reason: reason}
	}
	return facts.InstDisk{Status: facts.StatusOK, Rows: []facts.Disk{d}}
}

// versionNumber keeps "V008R006C009B0014" from "KingbaseES V008R006C009B0014
// on ...". Anything else is kept whole rather than guessed at.
func versionNumber(v string) string {
	f := strings.Fields(v)
	if len(f) < 2 || f[0] != "KingbaseES" {
		return v
	}
	return f[1]
}
