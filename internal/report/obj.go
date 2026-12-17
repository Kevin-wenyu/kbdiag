package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetObjSummary attaches the obj.summary-specific hierarchy to a report.
func (r *Report) SetObjSummary(s facts.ObjSummary, o facts.ObjSummaryOptions) {
	r.constitution = func(r *Report, w io.Writer) error { return writeObjSummary(w, r, s, o) }
}

// SetObjTables attaches the obj.tables-specific hierarchy to a report.
func (r *Report) SetObjTables(t facts.ObjTables, o facts.ObjTablesOptions) {
	r.constitution = func(r *Report, w io.Writer) error { return writeObjTables(w, r, t, o) }
}

// SetObjIndexes attaches the obj.indexes-specific hierarchy to a report.
func (r *Report) SetObjIndexes(i facts.ObjIndexes, o facts.ObjIndexesOptions) {
	r.constitution = func(r *Report, w io.Writer) error { return writeObjIndexes(w, r, i, o) }
}

// RenderObjSummary renders obj.summary text with the shared obj hierarchy.
func RenderObjSummary(w io.Writer, r *Report) error { return r.WriteText(w) }

// RenderObjTables renders obj.tables text with the shared obj hierarchy.
func RenderObjTables(w io.Writer, r *Report) error { return r.WriteText(w) }

// RenderObjIndexes renders obj.indexes text with the shared obj hierarchy.
func RenderObjIndexes(w io.Writer, r *Report) error { return r.WriteText(w) }

func objScopeText(db string, schemas []string, all bool) string {
	if all {
		return "scope=current database, all schemas"
	}
	if len(schemas) > 0 {
		return "scope=current database, schemas=" + strings.Join(schemas, ",")
	}
	if db == "" {
		return "scope=current database, default system schemas excluded"
	}
	return "db=" + escapeControl(db) + ", default system schemas excluded"
}

func writeObjOverview(w io.Writer, r *Report, cmd, title, scope string) error {
	if err := writeConstitutionHeader(w, r, cmd, termWidth(w), r.missingProbes()); err != nil {
		return err
	}
	if err := viewSection(w, title); err != nil {
		return err
	}
	return sessionLine(w, "  "+scope)
}

func deadPercent(live, dead *int64) string {
	if live != nil && dead != nil && *live >= 0 && *dead >= 0 {
		if total := float64(*live) + float64(*dead); total > 0 {
			return fmt.Sprintf("%.1f%%", float64(*dead)*100/total)
		}
	}
	return "-"
}

func writeObjSummary(w io.Writer, r *Report, s facts.ObjSummary, o facts.ObjSummaryOptions) error {
	pal := paletteFor(w)
	if err := writeObjOverview(w, r, "object summary", "OBJECTS", objScopeText(r.Context.Database, o.Schemas, o.AllSchemas)); err != nil {
		return err
	}
	width := termWidth(w)
	if s.Status == facts.StatusOK {
		cols := []string{"SCHEMA", "TYPE", "PARTITION", "OBJECTS", "ESTIMATED", "EXACT"}
		rows := make([][]string, 0, len(s.Rows))
		for _, v := range s.Rows {
			exact := sizeOf(v.ExactBytes)
			role := v.PartitionRole
			if role == "" {
				role = "none"
			}
			rows = append(rows, []string{escapeControl(v.Schema), v.ObjectType, role, fmt.Sprint(v.Objects), size(float64(v.EstimatedBytes)), exact})
		}
		if len(rows) == 0 {
			if err := sessionLine(w, "  no matching objects"); err != nil {
				return err
			}
		} else if err := writeTableWithSublines(w, "  ", pal, cols, rows, nil,
			AlignLeft, AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight); err != nil {
			return err
		}
		if err := writeObjSummaryTotals(w, s); err != nil {
			return err
		}
		if s.Exact && s.Partial {
			if err := sessionLine(w, fmt.Sprintf("  exact: partial, budget %d, skipped %d", s.ExactBudget, s.SkippedCount)); err != nil {
				return err
			}
		}
	}

	dbArg := r.viewDBArg()
	scope, safe := objScopeArgs(o.Schemas, o.AllSchemas)
	if !safe {
		if err := viewSection(w, "NEXT"); err != nil {
			return err
		}
		if err := sessionLine(w, "  Inspect raw schema identifiers with --json before choosing a drilldown."); err != nil {
			return err
		}

		return nil
	}
	var next []string
	if s.Status != facts.StatusOK {
		next = append(next, "kbdiag object summary"+dbArg+scope)
	} else if s.Partial {
		if s.ExactBudget > 0 && s.ExactComputed >= s.ExactBudget {
			if err := sessionLine(w, "  Raise the budget only if bounded locks are acceptable."); err != nil {
				return err
			}
			nextBudget := max(50, s.ExactBudget*2)
			next = append(next, fmt.Sprintf("kbdiag object summary%s%s --exact --exact-budget %d", dbArg, scope, nextBudget))
		} else {
			next = append(next, "kbdiag lock"+dbArg+" --tree")
		}
	} else {
		hasPartition := false
		for _, row := range s.Rows {
			if row.PartitionRole == "parent" || row.PartitionRole == "leaf" || row.ObjectType == "partitioned table" {
				hasPartition = true
				break
			}
		}
		if hasPartition {
			next = append(next,
				"kbdiag object partition"+dbArg+scope,
				"kbdiag object table"+dbArg+scope,
			)
		} else {
			next = append(next,
				"kbdiag object table"+dbArg+scope,
				"kbdiag object index"+dbArg+scope,
			)
		}
	}
	return writeConstitutionNext(w, r, next, width, 4)
}

func writeObjSummaryTotals(w io.Writer, s facts.ObjSummary) error {
	if len(s.Rows) == 0 && len(s.EmptySchemas) == 0 {
		return nil
	}
	schemas := make(map[string]struct{}, len(s.Rows)+len(s.EmptySchemas))
	var totalObjects, totalEst, totalExact int64
	hasExact := false
	for _, v := range s.Rows {
		schemas[v.Schema] = struct{}{}
		totalObjects += v.Objects
		totalEst += v.EstimatedBytes
		if v.ExactBytes != nil {
			hasExact = true
			totalExact += *v.ExactBytes
		}
	}
	for _, schema := range s.EmptySchemas {
		schemas[schema] = struct{}{}
	}
	schemaText := fmt.Sprintf("%d schemas", len(schemas))
	if len(s.EmptySchemas) > 0 {
		schemaText += fmt.Sprintf(" (%d empty)", len(s.EmptySchemas))
	}
	line := fmt.Sprintf("  total: %s, %d objects, est=%s", schemaText, totalObjects, size(float64(totalEst)))
	if s.Exact && hasExact {
		exactText := size(float64(totalExact))
		if s.Partial {
			exactText += " (partial)"
		}
		line += ", exact=" + exactText
	}
	if err := sessionLine(w, line); err != nil {
		return err
	}
	if len(s.EmptySchemas) > 0 {
		escaped := make([]string, len(s.EmptySchemas))
		for i, name := range s.EmptySchemas {
			escaped[i] = escapeControl(name)
		}
		if err := sessionLine(w, "  empty schemas: "+strings.Join(escaped, ", ")); err != nil {
			return err
		}
	}
	return nil
}

func writeObjTables(w io.Writer, r *Report, t facts.ObjTables, o facts.ObjTablesOptions) error {
	pal := paletteFor(w)
	width := termWidth(w)
	if err := writeObjOverview(w, r, "object table", "TABLES", objScopeText(r.Context.Database, o.Schemas, o.AllSchemas)); err != nil {
		return err
	}
	if err := writeViewKV(w, []viewKVItem{{Key: "rows", Value: fmt.Sprintf("%d  (by=%s)", len(t.Rows), objBy(o.By, "size"))}}); err != nil {
		return err
	}
	dbArg := r.viewDBArg()
	if t.Status != facts.StatusOK {
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			return writeConstitutionNext(w, r, []string{"kbdiag object summary" + dbArg + scope}, width, 4)
		}
		return nil
	}
	shown := t.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	cols := []string{"TABLE", "PART", "SELF_EST", "SUBTREE_EST", "EXACT", "ROWS", "LIVE", "DEAD", "DEAD%", "SEQ_SCAN"}
	rows := make([][]string, 0, len(shown))
	for _, v := range shown {
		exact := sizeOf(v.ExactBytes)
		label := v.PartitionRole
		if label == "" {
			label = "self"
		}
		subtree := size(float64(v.SubtreeBytes))
		if v.Incomplete {
			subtree += " (scope only)"
		}
		name := escapeControl(v.Schema + "." + v.Name)
		rows = append(rows, []string{name, label, size(float64(v.EstimatedBytes)), subtree, exact, fmt.Sprint(v.EstimatedRows),
			int64Ptr(v.LiveTuples), int64Ptr(v.DeadTuples), deadPercent(v.LiveTuples, v.DeadTuples), int64Ptr(v.SeqScan)})
	}
	if len(rows) == 0 {
		if err := sessionLine(w, "  no matching tables"); err != nil {
			return err
		}
	} else if err := writeTableWithSublines(w, "  ", pal, cols, rows, nil,
		AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight, AlignRight); err != nil {
		return err
	}
	if t.Partial {
		if err := sessionLine(w, fmt.Sprintf("  exact: partial, budget %d, skipped %d", t.ExactBudget, t.SkippedCount)); err != nil {
			return err
		}
	}
	if o.Partitioned {
		if err := sessionLine(w, "  partitioned filter: self/subtree estimate table pages in scope; exact is relation-local, not a subtree total"); err != nil {
			return err
		}
	}
	if r.Context.Role == "standby" {
		if err := sessionLine(w, "  table live/dead/scan stats are node-local and do not reflect primary workload"); err != nil {
			return err
		}
	}
	writeTruncated(w, r.Data[facts.ObjTablesID].Truncated)

	var next []string
	for _, table := range shown {
		if table.SchemaDenied {
			continue
		}
		if target := tableTarget(table.Schema, table.Name); target != "" {
			next = append(next, "kbdiag object table"+dbArg+" "+target)
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		next = append(next, "kbdiag object index"+dbArg+scope)
	}
	return writeConstitutionNext(w, r, next, width, 4)
}

func writeObjIndexes(w io.Writer, r *Report, i facts.ObjIndexes, o facts.ObjIndexesOptions) error {
	pal := paletteFor(w)
	width := termWidth(w)
	if err := writeObjOverview(w, r, "object index", "INDEXES", objScopeText(r.Context.Database, o.Schemas, o.AllSchemas)); err != nil {
		return err
	}
	if err := writeViewKV(w, []viewKVItem{{Key: "rows", Value: fmt.Sprintf("%d  (by=%s)", len(i.Rows), objBy(o.By, "size"))}}); err != nil {
		return err
	}
	dbArg := r.viewDBArg()
	if i.Status != facts.StatusOK {
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			return writeConstitutionNext(w, r, []string{"kbdiag object summary" + dbArg + scope}, width, 4)
		}
		return nil
	}
	shown := i.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	cols := []string{"INDEX", "TABLE", "ESTIMATED", "EXACT", "SCANS", "IDENTITY", "STATUS"}
	rows := make([][]string, 0, len(shown))
	for _, v := range shown {
		exact := sizeOf(v.ExactBytes)
		scans := "-"
		if v.IdxScan != nil {
			scans = fmt.Sprint(*v.IdxScan)
		}
		kind := "-"
		switch {
		case v.IsPrimary:
			kind = "primary key"
		case v.IsUnique:
			kind = "unique"
		case v.PartitionRole == "parent":
			kind = "partition parent"
		case v.PartitionRole == "leaf":
			kind = "partition leaf"
		}
		valid := "valid"
		if !v.IsValid || !v.IsReady {
			valid = "invalid"
			if !v.IsReady {
				valid = "not ready"
			}
		}
		name := escapeControl(v.Schema + "." + v.Name)
		table := escapeControl(v.TableSchema + "." + v.TableName)
		rows = append(rows, []string{name, table, size(float64(v.EstimatedBytes)), exact, scans, kind, valid})
	}
	if len(rows) == 0 {
		if o.Target != "" {
			if err := sessionLine(w, fmt.Sprintf("  no index matching %q in the searched schema scope", o.Target)); err != nil {
				return err
			}
		} else {
			if err := sessionLine(w, "  no matching indexes"); err != nil {
				return err
			}
		}
	} else if err := writeTableWithSublines(w, "  ", pal, cols, rows, nil,
		AlignLeft, AlignLeft, AlignRight, AlignRight, AlignRight, AlignLeft, AlignLeft); err != nil {
		return err
	}
	if i.Standby {
		if err := sessionLine(w, "  index stats are node-local; standby idx_scan is not a primary-node usage judgment"); err != nil {
			return err
		}
	}
	if o.Unused {
		if err := sessionLine(w, "  unused means idx_scan = 0 on this node; statistics may have reset"); err != nil {
			return err
		}
		if err := sessionLine(w, "  primary key and unique indexes retain identity and are never recommended for DROP"); err != nil {
			return err
		}
	}
	if i.Partial {
		if err := sessionLine(w, fmt.Sprintf("  exact: partial, budget %d, skipped %d", i.ExactBudget, i.SkippedCount)); err != nil {
			return err
		}
	}
	writeTruncated(w, r.Data[facts.ObjIndexesID].Truncated)

	var next []string
	for _, idx := range i.Rows {
		if idx.IsValid && idx.IsReady {
			continue
		}
		if target := tableTarget(idx.Schema, idx.Name); target != "" {
			scope := ""
			if o.AllSchemas {
				scope = " --all-schemas"
			} else if len(o.Schemas) > 0 {
				scope = " --schema " + shellQuote(idx.Schema)
			}
			next = append(next, "kbdiag object index"+dbArg+scope+" "+target)
		}
		if target := tableTarget(idx.TableSchema, idx.TableName); target != "" {
			next = append(next, "kbdiag object table"+dbArg+" "+target)
		}
		return writeConstitutionNext(w, r, next, width, 4)
	}
	for _, index := range shown {
		if target := tableTarget(index.TableSchema, index.TableName); target != "" {
			next = append(next, "kbdiag object table"+dbArg+" "+target)
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		next = append(next, "kbdiag object summary"+dbArg+scope)
	}
	return writeConstitutionNext(w, r, next, width, 4)
}

func int64Ptr(v *int64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(*v)
}

func objBy(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
