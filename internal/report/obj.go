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
		cols := []TableCol{
			{Title: "schema", Align: AlignLeft},
			{Title: "type", Align: AlignLeft},
			{Title: "partition", Align: AlignLeft},
			{Title: "objects", Align: AlignRight},
			{Title: "estimated", Align: AlignRight},
			{Title: "exact", Align: AlignRight},
		}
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
		} else if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
			return err
		}
		writeObjSummaryTotals(w, pal, s)
		if s.Exact && s.Partial {
			diagnosticLine(w, pal, fmt.Sprintf("  exact: partial, budget %d, skipped %d", s.ExactBudget, s.SkippedCount), "")
		}
	}
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	scope, safe := objScopeArgs(o.Schemas, o.AllSchemas)
	if !safe {
		_ = writeSection(w, pal, "NEXT")
		diagnosticLine(w, pal, "  Inspect raw schema identifiers with --json before choosing a drilldown.", "")
		writeRedacted(w, r.Redacted)
		return nil
	}
	var next []nextEntry
	if s.Status != facts.StatusOK {
		next = append(next, nextEntry{Command: "kbdiag object summary" + dbArg + scope, Note: "retry after restoring coverage"})
	} else if s.Partial {
		if s.ExactBudget > 0 && s.ExactComputed >= s.ExactBudget {
			nextBudget := max(50, s.ExactBudget*2)
			next = append(next, nextEntry{
				Command: fmt.Sprintf("kbdiag object summary%s%s --exact --exact-budget %d", dbArg, scope, nextBudget),
				Note:    "raise budget only if the database can accept bounded locks",
			})
		} else {
			next = append(next, nextEntry{Command: "kbdiag lock" + dbArg + " --tree", Note: "check lock contention or privilege issues during --exact"})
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
				nextEntry{Command: "kbdiag object partition" + dbArg + scope, Note: "inspect partition topology and leaf capacity"},
				nextEntry{Command: "kbdiag object table" + dbArg + scope, Note: "drill tables and partition leaves"},
			)
		} else {
			next = append(next,
				nextEntry{Command: "kbdiag object table" + dbArg + scope, Note: "drill tables and partition leaves"},
				nextEntry{Command: "kbdiag object index" + dbArg + scope, Note: "drill indexes"},
			)
		}
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	if err := writeNextSection(w, pal, r, next, width); err != nil {
		return err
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
	width := max(20, termWidth(w))
	writeObjOverview(w, pal, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	diagnosticSection(w, pal, "TABLES")
	_ = writeKVBlock(w, "  ", []kvItem{{Key: "rows", Value: fmt.Sprintf("%d  (by=%s)", len(t.Rows), objBy(o.By, "size"))}}, width)
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	if t.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.tables", t.Status, t.Reason)
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			_ = writeNextSection(w, pal, r, []nextEntry{{Command: "kbdiag object summary" + dbArg + scope, Note: "verify catalog coverage"}}, width)
		}
		return nil
	}
	shown := t.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	cols := []TableCol{
		{Title: "table", Align: AlignLeft},
		{Title: "partition", Align: AlignLeft},
		{Title: "self est.", Align: AlignRight},
		{Title: "subtree est.", Align: AlignRight},
		{Title: "exact", Align: AlignRight},
		{Title: "rows", Align: AlignRight},
		{Title: "live", Align: AlignRight},
		{Title: "dead", Align: AlignRight},
		{Title: "seq scans", Align: AlignRight},
	}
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
		subtree := size(float64(v.SubtreeBytes))
		if v.Incomplete {
			subtree += " (scope only)"
		}
		name := escapeControl(v.Schema + "." + v.Name)
		rows = append(rows, []string{name, label, size(float64(v.EstimatedBytes)), subtree, exact, fmt.Sprint(v.EstimatedRows),
			fmt.Sprint(int64Ptr(v.LiveTuples)), fmt.Sprint(int64Ptr(v.DeadTuples)), fmt.Sprint(int64Ptr(v.SeqScan))})
	}
	if len(rows) == 0 {
		diagnosticLine(w, pal, "  no matching tables", "")
	} else if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
		return err
	}
	if t.Partial {
		diagnosticLine(w, pal, fmt.Sprintf("  exact: partial, budget %d, skipped %d", t.ExactBudget, t.SkippedCount), "")
	}
	if o.Partitioned {
		diagnosticLine(w, pal, "  partitioned filter: self/subtree estimate table pages in scope; exact is relation-local, not a subtree total", "")
	}
	if r.Context.Role == "standby" {
		diagnosticLine(w, pal, "  table live/dead/scan stats are node-local and do not reflect primary workload", "2")
	}
	writeTruncated(w, r.Data[facts.ObjTablesID].Truncated)
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	var next []nextEntry
	for _, table := range shown {
		if table.SchemaDenied {
			continue
		}
		if target := tableTarget(table.Schema, table.Name); target != "" {
			next = append(next, nextEntry{Command: "kbdiag object table" + dbArg + " " + target, Note: "drill one table"})
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		next = append(next, nextEntry{Command: "kbdiag object index" + dbArg + scope, Note: "inspect indexes"})
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	if err := writeNextSection(w, pal, r, next, width); err != nil {
		return err
	}
	writeRedacted(w, r.Redacted)
	return nil
}

func writeObjIndexes(w io.Writer, r *Report, i facts.ObjIndexes, o facts.ObjIndexesOptions) error {
	pal := paletteFor(w)
	width := max(20, termWidth(w))
	writeObjOverview(w, pal, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	diagnosticSection(w, pal, "INDEXES")
	_ = writeKVBlock(w, "  ", []kvItem{{Key: "rows", Value: fmt.Sprintf("%d  (by=%s)", len(i.Rows), objBy(o.By, "size"))}}, width)
	dbArg := ""
	if r.targetContext().Endpoint == "" {
		dbArg = dbScopeArg(r.Context.Database)
	}
	if i.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.indexes", i.Status, i.Reason)
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			_ = writeNextSection(w, pal, r, []nextEntry{{Command: "kbdiag object summary" + dbArg + scope, Note: "verify catalog coverage"}}, width)
		}
		return nil
	}
	shown := i.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
	}
	cols := []TableCol{
		{Title: "index", Align: AlignLeft},
		{Title: "table", Align: AlignLeft},
		{Title: "estimated", Align: AlignRight},
		{Title: "exact", Align: AlignRight},
		{Title: "scans", Align: AlignRight},
		{Title: "identity", Align: AlignLeft},
		{Title: "status", Align: AlignLeft},
	}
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
	} else if err := writeAlignedTable(w, "  ", cols, rows, width); err != nil {
		return err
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
	if err := writeCompactFindings(w, pal, r.Findings, width); err != nil {
		return err
	}
	var next []nextEntry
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
			next = append(next, nextEntry{Command: "kbdiag object index" + dbArg + scope + " " + target, Note: "inspect invalid or unready index"})
		}
		if target := tableTarget(idx.TableSchema, idx.TableName); target != "" {
			next = append(next, nextEntry{Command: "kbdiag object table" + dbArg + " " + target, Note: "inspect the affected table"})
		}
		return writeNextSection(w, pal, r, next, width)
	}
	for _, index := range shown {
		if target := tableTarget(index.TableSchema, index.TableName); target != "" {
			next = append(next, nextEntry{Command: "kbdiag object table" + dbArg + " " + target, Note: "inspect the owning table"})
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		next = append(next, nextEntry{Command: "kbdiag object summary" + dbArg + scope, Note: "review the database object scope"})
	}
	for _, f := range r.Findings {
		for _, n := range f.Next {
			next = append(next, nextEntry{Command: n.Command, SQL: n.SQL, Note: n.Note})
		}
	}
	if err := writeNextSection(w, pal, r, next, width); err != nil {
		return err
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
