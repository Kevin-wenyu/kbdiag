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

func writeObjOverview(w io.Writer, r *Report, scope string) {
	pal := paletteFor(w)
	fmt.Fprintf(w, "[OVERVIEW]\n")
	fmt.Fprintf(w, "  verdict %s\n", pal.verdict(string(r.Verdict)))
	fmt.Fprintf(w, "  %s\n", scope)
	fmt.Fprintf(w, "  user=%s  location=%s\n", escapeControl(r.Context.User), escapeControl(r.Context.Location))
}

func writeObjSummary(w io.Writer, r *Report, s facts.ObjSummary, o facts.ObjSummaryOptions) error {
	writeObjOverview(w, r, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	pal := paletteFor(w)
	fmt.Fprintln(w, "\n[OBJECTS]")
	if s.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.summary", s.Status, s.Reason)
		return nil
	}
	width := termWidth(w)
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
		rows = append(rows, []string{fitWidth(escapeControl(v.Schema), 30), v.ObjectType, role, fmt.Sprint(v.Objects), size(float64(v.EstimatedBytes)), exact})
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "  no matching objects")
	} else if err := writeTable(w, "  ", []string{"schema", "type", "partition", "objects", "estimated", "exact"}, rows); err != nil {
		return err
	}
	if s.Exact && s.Partial {
		fmt.Fprintf(w, "  exact: partial, budget %d, skipped %d\n", s.ExactBudget, s.SkippedCount)
	}
	fmt.Fprintf(w, "\n[NEXT]\n")
	scope, safe := objScopeArgs(o.Schemas, o.AllSchemas)
	if !safe {
		fmt.Fprintln(w, "  Inspect raw schema identifiers with --json before choosing a drilldown.")
		return nil
	}
	if s.Status != facts.StatusOK {
		fmt.Fprintln(w, "  kbdiag object summary"+scope+"  # retry after restoring coverage")
	} else if s.Partial {
		fmt.Fprintln(w, "  kbdiag object summary"+scope+" --exact --exact-budget 50  # raise budget only if the database can accept the bounded locks")
	} else {
		fmt.Fprintln(w, "  kbdiag object table"+scope+"  # drill tables and partition leaves")
		fmt.Fprintln(w, "  kbdiag object index"+scope+"  # drill indexes")
	}
	_ = width
	_ = pal
	writeRedacted(w, r.Redacted)
	return nil
}

func writeObjTables(w io.Writer, r *Report, t facts.ObjTables, o facts.ObjTablesOptions) error {
	writeObjOverview(w, r, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	pal := paletteFor(w)
	fmt.Fprintf(w, "\n[TABLES]  %d rows  by=%s\n", len(t.Rows)+objTruncated(r, facts.ObjTablesID), objBy(o.By, "size"))
	if t.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.tables", t.Status, t.Reason)
		fmt.Fprintln(w, "\n[NEXT]")
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			fmt.Fprintln(w, "  kbdiag object summary"+scope+"  # verify catalog coverage")
		}
		return nil
	}
	width := termWidth(w)
	shown := t.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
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
		name := fitWidth(escapeControl(v.Schema+"."+v.Name), 30)
		rows = append(rows, []string{name, label, size(float64(v.EstimatedBytes)), size(float64(v.SubtreeBytes)), exact, fmt.Sprint(v.EstimatedRows),
			fmt.Sprint(int64Ptr(v.LiveTuples)), fmt.Sprint(int64Ptr(v.DeadTuples)), fmt.Sprint(int64Ptr(v.SeqScan))})
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "  no matching tables")
	} else if err := writeTable(w, "  ", []string{"table", "partition", "self est.", "subtree est.", "exact", "rows", "live", "dead", "seq scans"}, rows); err != nil {
		return err
	}
	if t.Partial {
		fmt.Fprintf(w, "  exact: partial, budget %d, skipped %d\n", t.ExactBudget, t.SkippedCount)
	}
	if o.Partitioned {
		fmt.Fprintln(w, "  partitioned filter: parent and leaf rows; parent self size is separate from subtree")
	}
	writeTruncated(w, r.Data[facts.ObjTablesID].Truncated)
	fmt.Fprintln(w, "\n[NEXT]")
	for _, table := range shown {
		if target := tableTarget(table.Schema, table.Name); target != "" {
			fmt.Fprintln(w, "  kbdiag object table "+target+"  # drill one table")
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		fmt.Fprintln(w, "  kbdiag object index"+scope+"  # inspect indexes")
	}
	_ = width
	_ = pal
	writeRedacted(w, r.Redacted)
	return nil
}

func writeObjIndexes(w io.Writer, r *Report, i facts.ObjIndexes, o facts.ObjIndexesOptions) error {
	writeObjOverview(w, r, objScopeText(r.Context.Database, o.Schemas, o.AllSchemas))
	fmt.Fprintf(w, "\n[INDEXES]  %d rows  by=%s\n", len(i.Rows)+objTruncated(r, facts.ObjIndexesID), objBy(o.By, "size"))
	if i.Status != facts.StatusOK {
		writeNotOKAs(w, "obj.indexes", i.Status, i.Reason)
		fmt.Fprintln(w, "\n[NEXT]")
		if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
			fmt.Fprintln(w, "  kbdiag object summary"+scope+"  # verify catalog coverage")
		}
		return nil
	}
	width := termWidth(w)
	shown := i.Rows
	if o.Limit > 0 && len(shown) > o.Limit {
		shown = shown[:o.Limit]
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
		name := fitWidth(escapeControl(v.Schema+"."+v.Name), 30)
		table := fitWidth(escapeControl(v.TableSchema+"."+v.TableName), 30)
		rows = append(rows, []string{name, table, size(float64(v.EstimatedBytes)), exact, scans, kind, valid})
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "  no matching indexes")
	} else if err := writeTable(w, "  ", []string{"index", "table", "estimated", "exact", "scans", "identity", "status"}, rows); err != nil {
		return err
	}
	if i.Standby {
		fmt.Fprintln(w, "  index stats are node-local; standby idx_scan is not a primary-node usage judgment")
	}
	if o.Unused {
		fmt.Fprintln(w, "  unused means idx_scan = 0 on this node; statistics may have reset")
		fmt.Fprintln(w, "  primary key and unique indexes retain identity and are never recommended for DROP")
	}
	if i.Partial {
		fmt.Fprintf(w, "  exact: partial, budget %d, skipped %d\n", i.ExactBudget, i.SkippedCount)
	}
	writeTruncated(w, r.Data[facts.ObjIndexesID].Truncated)
	fmt.Fprintln(w, "\n[NEXT]")
	for _, index := range shown {
		if target := tableTarget(index.TableSchema, index.TableName); target != "" {
			fmt.Fprintln(w, "  kbdiag object table "+target+"  # inspect the owning table")
			break
		}
	}
	if scope, safe := objScopeArgs(o.Schemas, o.AllSchemas); safe {
		fmt.Fprintln(w, "  kbdiag object summary"+scope+"  # review the database object scope")
	}
	_ = width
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

func objTruncated(r *Report, id string) int {
	p, ok := r.Data[id]
	if !ok {
		return 0
	}
	return p.Truncated
}
