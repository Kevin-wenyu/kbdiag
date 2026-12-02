package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

func objScopeFlags(c *cobra.Command, schemas *[]string, all *bool) {
	c.Flags().StringArrayVar(schemas, "schema", nil, "include schema (repeatable)")
	c.Flags().BoolVar(all, "all-schemas", false, "include all schemas")
}
func newObjectCommands(g *globalFlags, out, stderr io.Writer) *cobra.Command {
	var schemas []string
	var all, exact, partitioned, unused, invalid bool
	var budget, limit int
	var by string
	build := func(cmd *cobra.Command, x *pgx.Conn, info facts.Context) *report.Report {
		ctx := cmd.Context()
		o := facts.ObjSummaryOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget}
		return scenario.ObjSummary(info, probe.ObjSummary(ctx, x, o), o)
	}
	c := &cobra.Command{Use: "obj", Short: "Inventory and diagnose database objects", Args: noUnknownArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := validateObjTarget(schemas, all, ""); err != nil {
			return err
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report { return build(cmd, x, i) })
	}}
	objScopeFlags(c, &schemas, &all)
	c.Flags().BoolVar(&exact, "exact", false, "compute exact bytes within bounded budget")
	c.Flags().IntVar(&budget, "exact-budget", 20, "maximum objects for exact sizes")
	summary := &cobra.Command{Use: "summary", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := validateObjTarget(schemas, all, ""); err != nil {
			return err
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report { return build(cmd, x, i) })
	}}
	objScopeFlags(summary, &schemas, &all)
	summary.Flags().BoolVar(&exact, "exact", false, "compute exact sizes")
	summary.Flags().IntVar(&budget, "exact-budget", 20, "exact-size budget")
	tables := &cobra.Command{Use: "table [name]", Aliases: []string{"tables"}, Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if err := validateObjTarget(schemas, all, target); err != nil {
			return err
		}
		if len(args) == 1 {
			return runTableLookup(cmd.Context(), g, out, stderr, args[0], schemas)
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
			o := facts.ObjTablesOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget, Limit: limit, By: by, Partitioned: partitioned}
			return scenario.ObjTables(i, probe.ObjTables(cmd.Context(), x, o), o)
		})
	}}
	objScopeFlags(tables, &schemas, &all)
	tables.Flags().BoolVar(&exact, "exact", false, "compute exact sizes")
	tables.Flags().IntVar(&budget, "exact-budget", 20, "exact-size budget")
	tables.Flags().IntVar(&limit, "limit", 20, "rows to display")
	tables.Flags().StringVar(&by, "by", "size", "order by size, rows, dead or seq_scan")
	tables.Flags().BoolVar(&partitioned, "partitioned", false, "show partition parents and leaves")
	indexes := &cobra.Command{Use: "index [name]", Aliases: []string{"indexes"}, Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if by != "" && by != "size" && by != "scans" {
			return fmt.Errorf("--by must be size or scans")
		}
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if err := validateObjTarget(schemas, all, target); err != nil {
			return err
		}
		if len(args) == 1 {
			return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
				o := facts.ObjIndexesOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget, Limit: limit, By: by, Unused: unused, Invalid: invalid, Target: args[0]}
				v := probe.ObjIndexes(cmd.Context(), x, o)
				v.Rows = filterIndexName(v.Rows, args[0])
				return scenario.ObjIndexes(i, v, o)
			})
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
			o := facts.ObjIndexesOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget, Limit: limit, By: by, Unused: unused, Invalid: invalid}
			return scenario.ObjIndexes(i, probe.ObjIndexes(cmd.Context(), x, o), o)
		})
	}}
	objScopeFlags(indexes, &schemas, &all)
	indexes.Flags().BoolVar(&exact, "exact", false, "compute exact sizes")
	indexes.Flags().IntVar(&budget, "exact-budget", 20, "exact-size budget")
	indexes.Flags().IntVar(&limit, "limit", 20, "rows to display")
	indexes.Flags().StringVar(&by, "by", "size", "order by size or scans")
	indexes.Flags().BoolVar(&unused, "unused", false, "show zero-scan indexes (review only)")
	indexes.Flags().BoolVar(&invalid, "invalid", false, "show invalid/not-ready indexes")
	var seqLimit int
	seq := &cobra.Command{Use: "seq [name]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if err := validateObjTarget(schemas, all, target); err != nil {
			return err
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
			v := probe.SeqList(cmd.Context(), x)
			filtered := v.Rows[:0]
			for _, row := range v.Rows {
				if len(args) > 0 && !matchSQLTarget(row.Schemaname, row.Sequencename, args[0]) {
					continue
				}
				if len(schemas) > 0 {
					if !contains(schemas, row.Schemaname) {
						continue
					}
				} else if !all && defaultExcludedSchema(row.Schemaname) {
					continue
				}
				filtered = append(filtered, row)
			}
			v.Rows = filtered
			return scenario.Seq(i, v, scenario.SeqOptions{Limit: seqLimit, Target: target, Schemas: schemas, AllSchemas: all})
		})
	}}
	objScopeFlags(seq, &schemas, &all)
	seq.Flags().IntVar(&seqLimit, "limit", 20, "rows to display")
	c.AddCommand(summary, tables, indexes, seq)
	return c
}

func runTableLookup(ctx context.Context, g *globalFlags, stdout, stderr io.Writer, rawName string, schemas []string) error {
	if strings.TrimSpace(rawName) == "" {
		return fmt.Errorf("table name must not be empty")
	}
	tSchema, tName, hasSchema, okIdent := parseSQLTarget(rawName)
	return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
		var i facts.TableInfos
		if !hasSchema && okIdent && len(schemas) > 0 && tName != "" {
			i = probe.TableInfoInSchemas(ctx, x, tName, schemas)
		} else {
			i = probe.TableInfo(ctx, x, rawName)
		}
		outOfScope, ambiguous := applyTableScope(&i, schemas)
		st, reason := scenario.TableAfter(i)
		z := facts.TableSizes{Status: st, Reason: reason}
		s := facts.TableStats{Status: st, Reason: reason}
		ix := facts.TableIndexes{Status: st, Reason: reason}
		if i.Status == facts.StatusOK && len(i.Rows) == 1 && scenario.TableKinds[i.Rows[0].Relkind] {
			oid := i.Rows[0].OID
			z, s = probe.TableSize(ctx, x, oid), probe.TableStats(ctx, x, info, oid)
			ix = probe.TableIndexes(ctx, x, oid, z.Status == facts.StatusOK)
		}
		rep, found := scenario.Table(info, i, z, s, ix, probe.FreezeLimits(ctx, x), probe.VacuumSettings(ctx, x))
		switch {
		case found:
		case len(ambiguous) > 1:
			fmt.Fprintf(stderr, "kbdiag: ambiguous table %q matched schemas %v; qualify as schema.table\n", rawName, ambiguous)
		case outOfScope:
			fmt.Fprintf(stderr, "kbdiag: no table %q in requested schema(s) %v (resolved outside schema scope; target schema was %q)\n", rawName, schemas, tSchema)
		case len(i.Rows) == 0:
			fmt.Fprintf(stderr, "kbdiag: no table %q in database %q (unquoted names fold to lower case; quote them as in SQL: '\"Name\"'; use -d for another database)\n", rawName, info.Database)
		default:
			fmt.Fprintf(stderr, "kbdiag: %q is not a table (relkind %s)\n", rawName, i.Rows[0].Relkind)
		}
		return rep
	})
}

func applyTableScope(i *facts.TableInfos, schemas []string) (outOfScope bool, ambiguous []string) {
	if i.Status != facts.StatusOK || len(schemas) == 0 {
		return false, nil
	}
	if len(i.Rows) > 1 {
		for _, row := range i.Rows {
			ambiguous = append(ambiguous, row.Schemaname)
		}
		i.Rows = nil
		return false, ambiguous
	}
	if len(i.Rows) == 1 && !contains(schemas, i.Rows[0].Schemaname) {
		i.Rows = nil
		return true, nil
	}
	return false, nil
}

func validateObjTarget(schemas []string, all bool, target string) error {
	if err := scenario.ValidateObjOptions(schemas, all); err != nil {
		return err
	}
	if len(schemas) == 0 || target == "" {
		return nil
	}
	schema, _, qualified, ok := parseSQLTarget(target)
	if !qualified || !ok || contains(schemas, schema) {
		return nil
	}
	return fmt.Errorf("schema-qualified target %q conflicts with --schema (target schema is %q)", target, schema)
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

func parseSQLTarget(target string) (schema, name string, hasSchema, ok bool) {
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

func matchSQLTarget(rowSchema, rowName, target string) bool {
	tSchema, tName, hasSchema, ok := parseSQLTarget(target)
	if !ok {
		return rowName == target || rowSchema+"."+rowName == target
	}
	if hasSchema {
		return rowSchema == tSchema && rowName == tName
	}
	return rowName == tName
}

func filterIndexName(rows []facts.ObjIndex, name string) []facts.ObjIndex {
	out := rows[:0]
	for _, r := range rows {
		if matchSQLTarget(r.Schema, r.Name, name) {
			out = append(out, r)
		}
	}
	return out
}

func defaultExcludedSchema(schema string) bool {
	if contains(facts.DefaultObjExcludedSchemas, schema) {
		return true
	}
	return strings.HasPrefix(schema, "pg_temp") || strings.HasPrefix(schema, "pg_toast_temp")
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
