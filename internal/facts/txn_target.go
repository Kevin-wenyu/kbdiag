package facts

// TxnTargetID is the derived probe for transaction/XID/GID target matching.
const TxnTargetID = "txn.target"

// TxnLongID is the filtered transaction-age detail probe.
const TxnLongID = "txn.long"

// TxnTargetColumns is the column contract of txn.target.
var TxnTargetColumns = []string{
	"target_kind", "target_xid", "target_gid", "match_kind",
	"owner_pids", "horizon_refs", "prepared_gid", "prepared_owner",
	"prepared_database", "prepared_age_s", "blocking_pids", "blocked_by_pids",
}

type TxnTargetRow struct {
	TargetKind       string
	TargetXID        *string
	TargetGID        *string
	MatchKind        string
	OwnerPIDs        []int32
	HorizonRefs      []string
	PreparedGID      *string
	PreparedOwner    *string
	PreparedDatabase *string
	PreparedAgeS     *float64
	BlockingPIDs     []int32
	BlockedByPIDs    []int32
}

func (r TxnTargetRow) Row() []any {
	return []any{
		r.TargetKind, r.TargetXID, r.TargetGID, r.MatchKind,
		r.OwnerPIDs, r.HorizonRefs, r.PreparedGID, r.PreparedOwner,
		r.PreparedDatabase, r.PreparedAgeS, r.BlockingPIDs, r.BlockedByPIDs,
	}
}

type TxnTarget struct {
	Status Status
	Reason string
	Rows   []TxnTargetRow
}
