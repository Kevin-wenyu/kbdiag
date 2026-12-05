package facts

const ObjIndexDetailID = "obj.index.detail"

var ObjIndexDetailColumns = []string{"oid", "schema", "index_name", "table_schema", "table_name", "table_oid", "access_method", "tablespace", "estimated_bytes", "exact_bytes", "estimated_rows", "idx_scan", "idx_tup_read", "idx_tup_fetch", "table_seq_scan", "table_idx_scan", "is_primary", "is_unique", "is_valid", "is_ready", "is_live", "stats_reset", "indexdef"}

type ObjIndexDetailRow struct {
	OID            uint32
	Schema         string
	Name           string
	TableSchema    string
	TableName      string
	TableOID       uint32
	AccessMethod   string
	Tablespace     *string
	EstimatedBytes int64
	ExactBytes     *int64
	EstimatedRows  int64
	IdxScan        *int64
	IdxTupRead     *int64
	IdxTupFetch    *int64
	TableSeqScan   *int64
	TableIdxScan   *int64
	IsPrimary      bool
	IsUnique       bool
	IsValid        bool
	IsReady        bool
	IsLive         bool
	StatsReset     *string
	IndexDef       *string
}

func (r ObjIndexDetailRow) Row() []any {
	return []any{r.OID, r.Schema, r.Name, r.TableSchema, r.TableName, r.TableOID, r.AccessMethod, r.Tablespace, r.EstimatedBytes, r.ExactBytes, r.EstimatedRows, r.IdxScan, r.IdxTupRead, r.IdxTupFetch, r.TableSeqScan, r.TableIdxScan, r.IsPrimary, r.IsUnique, r.IsValid, r.IsReady, r.IsLive, r.StatsReset, r.IndexDef}
}

type ObjIndexDetail struct {
	Status       Status
	Reason       string
	Target       string
	Standby      bool
	Exact        bool
	ExactPartial bool
	ExactError   string
	DefError     string
	StatsReset   *string
	Candidates   []ObjIndex
	Rows         []ObjIndexDetailRow
}
