package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SetObjSummary attaches the obj.summary-specific hierarchy to a report.
func (r *Report) SetObjSummary(s facts.ObjSummary, o facts.ObjSummaryOptions) {
	r.layout = func(r *Report, w io.Writer) error { return writeObjSummary(w, r, s, o) }
}

// SetObjTables attaches the obj.tables-specific hierarchy to a report.
func (r *Report) SetObjTables(t facts.ObjTables, o facts.ObjTablesOptions) {
	r.layout = func(r *Report, w io.Writer) error { return writeObjTables(w, r, t, o) }
}

// SetObjIndexes attaches the obj.indexes-specific hierarchy to a report.
func (r *Report) SetObjIndexes(i facts.ObjIndexes, o facts.ObjIndexesOptions) {
	r.layout = func(r *Report, w io.Writer) error { return writeObjIndexes(w, r, i, o) }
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

func writeObjOverview(w io.Writer, pal palette, scope string) {
	diagnosticSection(w, pal, "SCOPE")
	diagnosticLine(w, pal, "  "+scope, "")
}

func tableTotalWidth(indent string, header []string, rows [][]string) int {
	all := append([][]string{header}, rows...)
	n := len(header)
	for _, r := range rows {
		n = max(n, len(r))
	}
	widths := make([]int, n)
	for _, r := range all {
		for i, c := range r {
			widths[i] = max(widths[i], displayWidth(c))
		}
	}
	total := len(indent) + max(0, n-1)*2
	for _, w := range widths {
		total += w
	}
	return total
}

func writeObjSummary(w io.Writer, r *Report, s facts.ObjSummary, o facts.ObjSummaryOptions) error {
	pal := paletteFor(w)
	writeObjOverview(w, pal, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	diagnosticSection(w, pal, "OBJECTS")
	width := max(20, termWidth(w))
	if s.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.summary", s.Status, s.Reason)
	} else {
		headers := []string{"schema", "type", "partition", "objects", "estimated", "exact"}
		rows := make([][]string, 0, len(s.Rows))
		for _, v := range s.Rows {
			exact := "-"
			if v.ExactBytes != nil {
				exact = size(float64(*v.ExactBytes))
			}
			role := v.PartitionRole
			if role == "" {
				role = "none"
			}
			rows = append(rows, []string{escapeControl(v.Schema), v.ObjectType, role, fmt.Sprint(v.Objects), size(float64(v.EstimatedBytes)), exact})
		}
		if len(rows) == 0 {
			diagnosticLine(w, pal, "  no matching objects", "")
		} else if tableTotalWidth("  ", headers, rows) <= width {
			if err := writeTable(w, "  ", headers, rows); err != nil {
				return err
			}
		} else {
			for _, v := range s.Rows {
				exact := "-"
				if v.ExactBytes != nil {
					exact = size(float64(*v.ExactBytes))
				}
				role := v.PartitionRole
				if role == "" {
					role = "none"
				}
				diagnosticLine(w, pal, fmt.Sprintf("  +- %s | %s (%s) | objects=%d est=%s exact=%s",
					v.Schema, v.ObjectType, role, v.Objects, size(float64(v.EstimatedBytes)), exact), "")
			}
		}
		writeObjSummaryTotals(w, pal, s)
		if s.Exact && s.Partial {
			diagnosticLine(w, pal, fmt.Sprintf("  exact: partial, budget %d, skipped %d", s.ExactBudget, s.SkippedCount), "")
		}
	}
	diagnosticSection(w, pal, "NEXT")
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	scope, safe := objScopeArgs(o.Schemas, o.AllSchemas)
	if !safe {
		diagnosticLine(w, pal, "  Inspect raw schema identifiers with --json before choosing a drilldown.", "")
		writeRedacted(w, r.Redacted)
		return nil
	}
	if s.Status != facts.StatusOK {
		writeNextLine(w, pal, r, "  ", "kbdiag object summary"+dbArg+scope, "retry after restoring coverage", width)
	} else if s.Partial {
		if s.ExactBudget > 0 && s.ExactComputed >= s.ExactBudget {
			nextBudget := max(50, s.ExactBudget*2)
			writeNextLine(w, pal, r, "  ", fmt.Sprintf("kbdiag object summary%s%s --exact --exact-budget %d", dbArg, scope, nextBudget), "raise budget only if the database can accept bounded locks", width)
		} else {
			writeNextLine(w, pal, r, "  ", "kbdiag lock"+dbArg+" --tree", "check lock contention or privilege issues during --exact", width)
		}
	} else {
		writeNextLine(w, pal, r, "  ", "kbdiag object table"+dbArg+scope, "drill tables and partition leaves", width)
		writeNextLine(w, pal, r, "  ", "kbdiag object index"+dbArg+scope, "drill indexes", width)
	}
	writeRedacted(w, r.Redacted)
	return nil
}

func writeObjSummaryTotals(w io.Writer, pal palette, s facts.ObjSummary) {
	if len(s.Rows) == 0 && len(s.EmptySchemas) == 0 {
		return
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
	diagnosticLine(w, pal, line, "")
	if len(s.EmptySchemas) > 0 {
		escaped := make([]string, len(s.EmptySchemas))
		for i, name := range s.EmptySchemas {
			escaped[i] = escapeControl(name)
		}
		diagnosticLine(w, pal, "  empty schemas: "+strings.Join(escaped, ", "), "")
	}
}

func writeObjTables(w io.Writer, r *Report, t facts.ObjTables, o facts.ObjTablesOptions) error {
	pal := paletteFor(w)
	writeObjOverview(w, pal, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	fmt.Fprintln(w)
	width := max(20, termWidth(w))
	writeWrappedLine(w, pal, fmt.Sprintf("[TABLES]  %d rows  by=%s", len(t.Rows), objBy(o.By, "size")), "  ", "1;36")
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	if t.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.tables", t.Status, t.Reason)
		diagnosticSection(w, pal, "NEXT")
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			writeNextLine(w, pal, r, "  ", "kbdiag object summary"+dbArg+scope, "verify catalog coverage", width)
		}
		return nil
	}
	shown := t.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	headers := []string{"table", "partition", "self est.", "subtree est.", "exact", "rows", "live", "dead", "seq scans"}
	rows := make([][]string, 0, len(shown))
	for _, v := range shown {
		exact := "-"
		if v.ExactBytes != nil {
			exact = size(float64(*v.ExactBytes))
		}
		label := v.PartitionRole
		if label == "" {
			label = "self"
		}
		name := escapeControl(v.Schema + "." + v.Name)
		rows = append(rows, []string{name, label, size(float64(v.EstimatedBytes)), size(float64(v.SubtreeBytes)), exact, fmt.Sprint(v.EstimatedRows),
			fmt.Sprint(int64Ptr(v.LiveTuples)), fmt.Sprint(int64Ptr(v.DeadTuples)), fmt.Sprint(int64Ptr(v.SeqScan))})
	}
	if len(rows) == 0 {
		diagnosticLine(w, pal, "  no matching tables", "")
	} else if tableTotalWidth("  ", headers, rows) <= width {
		if err := writeTable(w, "  ", headers, rows); err != nil {
			return err
		}
	} else {
		for _, v := range shown {
			exact := "-"
			if v.ExactBytes != nil {
				exact = size(float64(*v.ExactBytes))
			}
			label := v.PartitionRole
			if label == "" {
				label = "self"
			}
			diagnosticLine(w, pal, fmt.Sprintf("  +- %s.%s [%s]", v.Schema, v.Name, label), "1")
			diagnosticLine(w, pal, fmt.Sprintf("     > size: self=%s subtree=%s exact=%s",
				size(float64(v.EstimatedBytes)), size(float64(v.SubtreeBytes)), exact), "")
			diagnosticLine(w, pal, fmt.Sprintf("     > tuples: est=%d live=%s dead=%s seq_scans=%s",
				v.EstimatedRows, int64Ptr(v.LiveTuples), int64Ptr(v.DeadTuples), int64Ptr(v.SeqScan)), "")
		}
	}
	if t.Partial {
		diagnosticLine(w, pal, fmt.Sprintf("  exact: partial, budget %d, skipped %d", t.ExactBudget, t.SkippedCount), "")
	}
	if o.Partitioned {
		diagnosticLine(w, pal, "  partitioned filter: parent and leaf rows; parent self size is separate from subtree", "")
	}
	if r.Context.Role == "standby" {
		diagnosticLine(w, pal, "  table live/dead/scan stats are node-local and do not reflect primary workload", "2")
	}
	writeTruncated(w, r.Data[facts.ObjTablesID].Truncated)
	diagnosticSection(w, pal, "NEXT")
	for _, table := range shown {
		if target := tableTarget(table.Schema, table.Name); target != "" {
			writeNextLine(w, pal, r, "  ", "kbdiag object table"+dbArg+" "+target, "drill one table", width)
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		writeNextLine(w, pal, r, "  ", "kbdiag object index"+dbArg+scope, "inspect indexes", width)
	}
	writeRedacted(w, r.Redacted)
	return nil
}

func writeObjIndexes(w io.Writer, r *Report, i facts.ObjIndexes, o facts.ObjIndexesOptions) error {
	pal := paletteFor(w)
	writeObjOverview(w, pal, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	fmt.Fprintln(w)
	width := max(20, termWidth(w))
	writeWrappedLine(w, pal, fmt.Sprintf("[INDEXES]  %d rows  by=%s", len(i.Rows), objBy(o.By, "size")), "  ", "1;36")
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	if i.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.indexes", i.Status, i.Reason)
		diagnosticSection(w, pal, "NEXT")
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			writeNextLine(w, pal, r, "  ", "kbdiag object summary"+dbArg+scope, "verify catalog coverage", width)
		}
		return nil
	}
	shown := i.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	headers := []string{"index", "table", "estimated", "exact", "scans", "identity", "status"}
	rows := make([][]string, 0, len(shown))
	for _, v := range shown {
		exact := "-"
		if v.ExactBytes != nil {
			exact = size(float64(*v.ExactBytes))
		}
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
			diagnosticLine(w, pal, fmt.Sprintf("  no index matching %q in the searched schema scope", o.Target), "")
		} else {
			diagnosticLine(w, pal, "  no matching indexes", "")
		}
	} else if tableTotalWidth("  ", headers, rows) <= width {
		if err := writeTable(w, "  ", headers, rows); err != nil {
			return err
		}
	} else {
		for idx, v := range shown {
			rCols := rows[idx]
			diagnosticLine(w, pal, fmt.Sprintf("  +- %s.%s [%s]", v.Schema, v.Name, rCols[6]), "1")
			info := fmt.Sprintf("     > table=%s.%s | est=%s exact=%s scans=%s", v.TableSchema, v.TableName, rCols[2], rCols[3], rCols[4])
			if rCols[5] != "-" {
				info += " | identity=" + rCols[5]
			}
			diagnosticLine(w, pal, info, "")
		}
	}
	if i.Standby {
		diagnosticLine(w, pal, "  index stats are node-local; standby idx_scan is not a primary-node usage judgment", "2")
	}
	if o.Unused {
		diagnosticLine(w, pal, "  unused means idx_scan = 0 on this node; statistics may have reset", "")
		diagnosticLine(w, pal, "  primary key and unique indexes retain identity and are never recommended for DROP", "")
	}
	if i.Partial {
		diagnosticLine(w, pal, fmt.Sprintf("  exact: partial, budget %d, skipped %d", i.ExactBudget, i.SkippedCount), "")
	}
	writeTruncated(w, r.Data[facts.ObjIndexesID].Truncated)
	diagnosticSection(w, pal, "NEXT")
	for _, index := range shown {
		if target := tableTarget(index.TableSchema, index.TableName); target != "" {
			writeNextLine(w, pal, r, "  ", "kbdiag object table"+dbArg+" "+target, "inspect the owning table", width)
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		writeNextLine(w, pal, r, "  ", "kbdiag object summary"+dbArg+scope, "review the database object scope", width)
	}
	writeRedacted(w, r.Redacted)
	return nil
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
