package facts

const SlotDetailID = "slot.detail"

var SlotDetailColumns = []string{"slot_name", "plugin", "slot_type", "database", "temporary", "active", "active_pid", "xmin", "catalog_xmin", "xmin_age", "restart_lsn", "confirmed_flush_lsn", "retained_wal_bytes", "wal_status"}

type SlotDetailRow struct {
	Name              string
	Plugin            *string
	Type              string
	Database          *string
	Temporary         bool
	Active            bool
	ActivePID         *int32
	Xmin              *uint64
	CatalogXmin       *uint64
	XminAge           *int64
	RestartLSN        *string
	ConfirmedFlushLSN *string
	RetainedWALBytes  *int64
	WALStatus         *string
}

func (s SlotDetailRow) Row() []any {
	return []any{s.Name, s.Plugin, s.Type, s.Database, s.Temporary, s.Active, s.ActivePID, s.Xmin, s.CatalogXmin, s.XminAge, s.RestartLSN, s.ConfirmedFlushLSN, s.RetainedWALBytes, s.WALStatus}
}

type SlotDetail struct {
	Status        Status
	Reason        string
	Target        string
	Rows          []SlotDetailRow
	HasWALStatus  bool
	WALStatusNote string
}
