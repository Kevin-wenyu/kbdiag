package facts

const (
	ObjSummaryID = "obj.summary"
	ObjTablesID  = "obj.tables"
	ObjIndexesID = "obj.indexes"
)

var (
	ObjSummaryColumns = []string{"schema", "object_type", "partition_role", "objects", "estimated_bytes", "exact_bytes"}
	ObjTableColumns   = []string{"oid", "schema", "name", "relkind", "partition_role", "estimated_bytes", "subtree_bytes", "exact_bytes", "estimated_rows", "live_tuples", "dead_tuples", "seq_scan", "idx_scan"}
	ObjIndexColumns   = []string{"oid", "schema", "name", "table_schema", "table_name", "partition_role", "estimated_bytes", "exact_bytes", "idx_scan", "is_primary", "is_unique", "is_valid", "is_ready", "is_live"}

	// Explicit default exclusions. These are exact names or LIKE patterns;
	// they do not broadly exclude every sys* or pg* name.
	DefaultObjExcludedSchemas        = []string{"pg_catalog", "sys_catalog", "information_schema", "pg_toast", "sys", "sysmac", "sysaudit", "dbms_sql", "utl_file"}
	DefaultObjExcludedSchemaPatterns = []string{"pg_temp%", "pg_toast_temp%"}
)

type ObjSummaryOptions struct {
	Schemas     []string
	AllSchemas  bool
	Exact       bool
	ExactBudget int
}

type ObjTablesOptions struct {
	Schemas     []string
	AllSchemas  bool
	Exact       bool
	ExactBudget int
	Limit       int
	By          string
	Partitioned bool
}

type ObjIndexesOptions struct {
	Schemas     []string
	AllSchemas  bool
	Exact       bool
	ExactBudget int
	Limit       int
	By          string
	Unused      bool
	Invalid     bool
	Target      string
}

type ObjSummaryRow struct {
	Schema         string
	ObjectType     string
	PartitionRole  string
	Objects        int64
	EstimatedBytes int64
	ExactBytes     *int64
}

func (r ObjSummaryRow) Row() []any {
	return []any{r.Schema, r.ObjectType, r.PartitionRole, r.Objects, r.EstimatedBytes, r.ExactBytes}
}

type ObjSummary struct {
	Status        Status
	Reason        string
	Rows          []ObjSummaryRow
	Exact         bool
	ExactBudget   int
	ExactComputed int
	Partial       bool
	SkippedCount  int
	SkippedReason string
}

type ObjTable struct {
	OID            uint32
	Schema         string
	Name           string
	Relkind        string
	PartitionRole  string
	ParentOID      *uint32
	EstimatedBytes int64
	SubtreeBytes   int64
	ExactBytes     *int64
	EstimatedRows  int64
	LiveTuples     *int64
	DeadTuples     *int64
	SeqScan        *int64
	IdxScan        *int64
}

func (r ObjTable) Row() []any {
	return []any{r.OID, r.Schema, r.Name, r.Relkind, r.PartitionRole, r.EstimatedBytes, r.SubtreeBytes, r.ExactBytes, r.EstimatedRows, r.LiveTuples, r.DeadTuples, r.SeqScan, r.IdxScan}
}

type ObjTables struct {
	Status        Status
	Reason        string
	Rows          []ObjTable
	Exact         bool
	ExactBudget   int
	ExactComputed int
	Partial       bool
	SkippedCount  int
	SkippedReason string
}

type ObjIndex struct {
	OID            uint32
	Schema         string
	Name           string
	TableSchema    string
	TableName      string
	PartitionRole  string
	EstimatedBytes int64
	ExactBytes     *int64
	IdxScan        *int64
	IsPrimary      bool
	IsUnique       bool
	IsValid        bool
	IsReady        bool
	IsLive         bool
	StatsReset     *string
}

func (r ObjIndex) Row() []any {
	return []any{r.OID, r.Schema, r.Name, r.TableSchema, r.TableName, r.PartitionRole, r.EstimatedBytes, r.ExactBytes, r.IdxScan, r.IsPrimary, r.IsUnique, r.IsValid, r.IsReady, r.IsLive}
}

type ObjIndexes struct {
	Status        Status
	Reason        string
	Rows          []ObjIndex
	Standby       bool
	StatsReset    *string
	Exact         bool
	ExactBudget   int
	ExactComputed int
	Partial       bool
	SkippedCount  int
	SkippedReason string
}
