package facts

import (
	"cmp"
	"slices"
	"strings"
)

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
	DefaultObjExcludedSchemas        = []string{"pg_catalog", "sys_catalog", "information_schema", "pg_toast", "sys", "sysmac", "sysaudit", "dbms_sql", "utl_file", "sys_hm", "kdb_schedule"}
	DefaultObjExcludedSchemaPatterns = []string{`pg\_temp%`, `pg\_toast\_temp%`}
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
	EmptySchemas  []string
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
	ChildCount     int64
	SchemaDenied   bool
	Incomplete     bool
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

func parseSQLIdentSegment(raw string) (val, rest string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					b.WriteByte('"')
					i++
					continue
				}
				return b.String(), strings.TrimSpace(s[i+1:]), true
			}
			b.WriteByte(s[i])
		}
		return "", "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			ident := strings.TrimSpace(s[:i])
			if ident == "" || strings.ContainsAny(ident, "\" \t\r\n") {
				return "", "", false
			}
			return strings.ToLower(ident), strings.TrimSpace(s[i:]), true
		}
	}
	if strings.ContainsAny(s, "\" \t\r\n") {
		return "", "", false
	}
	return strings.ToLower(s), "", true
}

// ParseSQLTarget parses an optional schema-qualified SQL identifier target
// following PostgreSQL/KES identifier case-folding rules.
func ParseSQLTarget(target string) (schema, name string, hasSchema, ok bool) {
	first, rest, ok := parseSQLIdentSegment(target)
	if !ok {
		return "", "", false, false
	}
	if rest == "" {
		return "", first, false, true
	}
	if !strings.HasPrefix(rest, ".") {
		return "", "", false, false
	}
	second, rem, ok := parseSQLIdentSegment(rest[1:])
	if !ok || rem != "" || second == "" {
		return "", "", false, false
	}
	return first, second, true, true
}

// MatchSQLTarget reports whether rowSchema.rowName matches target.
func MatchSQLTarget(rowSchema, rowName, target string) bool {
	tSchema, tName, hasSchema, ok := ParseSQLTarget(target)
	if !ok {
		return rowName == target || rowSchema+"."+rowName == target
	}
	if hasSchema {
		return rowSchema == tSchema && rowName == tName
	}
	return rowName == tName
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

func int64Value(v *int64) int64 {
	if v == nil {
		return -1
	}
	return *v
}

// SelectTables filters and ranks in place. Display limits never define the exact budget.
func (o ObjTablesOptions) SelectTables(rows []ObjTable) []ObjTable {
	if o.Partitioned {
		rows = slices.DeleteFunc(rows, func(v ObjTable) bool { return v.Relkind != "p" && v.PartitionRole != "leaf" })
	}
	score := func(v ObjTable) int64 {
		switch o.By {
		case "rows":
			return v.EstimatedRows
		case "dead":
			return int64Value(v.DeadTuples)
		case "seq_scan":
			return int64Value(v.SeqScan)
		default:
			return v.SubtreeBytes
		}
	}
	slices.SortStableFunc(rows, func(a, b ObjTable) int {
		return cmp.Or(cmp.Compare(score(b), score(a)), cmp.Compare(a.Schema, b.Schema), cmp.Compare(a.Name, b.Name))
	})
	return rows
}

// SelectIndexes uses the same eligibility rules for measurement and display.
func (o ObjIndexesOptions) SelectIndexes(rows []ObjIndex, standby bool) []ObjIndex {
	rows = slices.DeleteFunc(rows, func(v ObjIndex) bool {
		return (o.Unused && (standby || v.IdxScan == nil || *v.IdxScan != 0)) || (o.Invalid && v.IsValid && v.IsReady)
	})
	slices.SortStableFunc(rows, func(a, b ObjIndex) int {
		order := cmp.Compare(b.EstimatedBytes, a.EstimatedBytes)
		if o.By == "scans" {
			order = cmp.Compare(int64Value(b.IdxScan), int64Value(a.IdxScan))
		}
		return cmp.Or(order, cmp.Compare(a.Schema, b.Schema), cmp.Compare(a.Name, b.Name))
	})
	return rows
}
