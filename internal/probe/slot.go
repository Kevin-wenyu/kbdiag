package probe

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// slotListSQL is slot.list.
// Source: written for kbdiag against the sys_replication_slots columns and
// the WAL functions in the KES V8R6 manual (help.kingbase.com.cn/v8, 系统视图
// sys_replication_slots; 备份控制函数 sys_current_wal_lsn,
// sys_last_wal_replay_lsn, sys_wal_lsn_diff), checked 2026-09-24 on
// node1/node2. sys_current_wal_lsn() fails on a standby (recovery is in
// progress), so retained WAL is measured from the replay LSN there.
const slotListSQL = `
select slot_name::text,
       slot_type,
       active,
       active_pid,
       xmin::text,
       catalog_xmin::text,
       age(xmin)::bigint,
       restart_lsn::text,
       sys_wal_lsn_diff(case when sys_is_in_recovery() then sys_last_wal_replay_lsn()
                             else sys_current_wal_lsn() end, restart_lsn)::bigint
from sys_replication_slots
order by slot_name`

func SlotList(ctx context.Context, x *pgx.Conn) facts.SlotList {
	st, reason, out := collectMeta(ctx, x, facts.SlotListID, "default", slotListSQL, func(r pgx.CollectableRow) (facts.Slot, error) {
		var s facts.Slot
		var xmin, cxmin *string
		err := r.Scan(&s.Name, &s.Type, &s.Active, &s.ActivePID, &xmin, &cxmin, &s.XminAge, &s.RestartLSN, &s.RetainedWALBytes)
		if err != nil {
			return s, err
		}
		if s.Xmin, err = parseXIDPtr(xmin); err != nil {
			return s, err
		}
		if s.CatalogXmin, err = parseXIDPtr(cxmin); err != nil {
			return s, err
		}
		return s, nil
	})
	return facts.SlotList{Status: st, Reason: reason, Rows: out}
}

const slotWALStatusSQL = `select exists (select 1 from sys_attribute where attrelid = 'sys_replication_slots'::regclass and attname = 'wal_status' and not attisdropped)`

const slotDetailSQL = `
select slot_name::text, plugin::text, slot_type, database::text,
       temporary, active, active_pid, xmin::text, catalog_xmin::text,
       age(xmin)::bigint, restart_lsn::text, confirmed_flush_lsn::text,
       sys_wal_lsn_diff(case when sys_is_in_recovery() then sys_last_wal_replay_lsn()
                             else sys_current_wal_lsn() end, restart_lsn)::bigint,
       %s
from sys_replication_slots
where slot_name = $1`

// SlotDetail checks optional columns before querying the exact slot name.
func SlotDetail(ctx context.Context, x *pgx.Conn, target string) facts.SlotDetail {
	d := facts.SlotDetail{Target: target, Rows: []facts.SlotDetailRow{}}
	st, reason, caps := collectMeta(ctx, x, facts.SlotDetailID, "wal-status-capability", slotWALStatusSQL, func(r pgx.CollectableRow) (bool, error) {
		var has bool
		err := r.Scan(&has)
		return has, err
	})
	if st != facts.StatusOK {
		d.Status, d.Reason = st, reason
		return d
	}
	if len(caps) != 1 {
		d.Status, d.Reason = facts.StatusError, "wal_status capability result missing"
		return d
	}
	d.HasWALStatus = caps[0]
	col := "wal_status::text"
	if !d.HasWALStatus {
		col = "NULL::text"
		d.WALStatusNote = "wal_status column not present in this server version's sys_replication_slots"
	}
	d.Status, d.Reason, d.Rows = collectArgsMeta(ctx, x, facts.SlotDetailID, "detail", fmt.Sprintf(slotDetailSQL, col), []any{target}, scanSlotDetail)
	if d.Status == facts.StatusOK && d.Rows == nil {
		d.Rows = []facts.SlotDetailRow{}
	}
	return d
}

func scanSlotDetail(r pgx.CollectableRow) (facts.SlotDetailRow, error) {
	var s facts.SlotDetailRow
	var xmin, cxmin *string
	err := r.Scan(&s.Name, &s.Plugin, &s.Type, &s.Database, &s.Temporary, &s.Active, &s.ActivePID, &xmin, &cxmin, &s.XminAge, &s.RestartLSN, &s.ConfirmedFlushLSN, &s.RetainedWALBytes, &s.WALStatus)
	if err != nil {
		return s, err
	}
	if s.Xmin, err = parseXIDPtr(xmin); err != nil {
		return s, err
	}
	s.CatalogXmin, err = parseXIDPtr(cxmin)
	return s, err
}
