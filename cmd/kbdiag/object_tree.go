package main

import (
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
			return newTable(g, out, stderr).RunE(cmd, args)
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
				o := facts.ObjIndexesOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget, Limit: limit, By: by, Unused: unused, Invalid: invalid}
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
				qualified := row.Schemaname + "." + row.Sequencename
				if len(args) > 0 && args[0] != row.Sequencename && args[0] != qualified {
					continue
				}
				if len(schemas) > 0 && !contains(schemas, row.Schemaname) {
					continue
				}
				filtered = append(filtered, row)
			}
			v.Rows = filtered
			return scenario.Seq(i, v, scenario.SeqOptions{Limit: seqLimit})
		})
	}}
	objScopeFlags(seq, &schemas, &all)
	seq.Flags().IntVar(&seqLimit, "limit", 20, "rows to display")
	c.AddCommand(summary, tables, indexes, seq)
	return c
}

func validateObjTarget(schemas []string, all bool, target string) error {
	if err := scenario.ValidateObjOptions(schemas, all); err != nil {
		return err
	}
	if len(schemas) == 0 || target == "" {
		return nil
	}
	schema, qualified := qualifiedTargetSchema(target)
	if !qualified || contains(schemas, schema) {
		return nil
	}
	return fmt.Errorf("schema-qualified target %q conflicts with --schema (target schema is %q)", target, schema)
}

func qualifiedTargetSchema(target string) (string, bool) {
	s := strings.TrimSpace(target)
	if s == "" {
		return "", false
	}
	if s[0] == '"' {
		var schema strings.Builder
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '"':
				if i+1 < len(s) && s[i+1] == '"' {
					schema.WriteByte('"')
					i++
					continue
				}
				if strings.TrimSpace(s[i+1:]) == "" || !strings.HasPrefix(strings.TrimSpace(s[i+1:]), ".") {
					return "", false
				}
				return schema.String(), true
			default:
				schema.WriteByte(s[i])
			}
		}
		return "", false
	}
	dot := strings.IndexByte(s, '.')
	if dot <= 0 {
		return "", false
	}
	schema := strings.TrimSpace(s[:dot])
	if schema == "" || strings.ContainsAny(schema, "\" \t\r\n") {
		return "", false
	}
	return strings.ToLower(schema), true
}

func filterIndexName(rows []facts.ObjIndex, name string) []facts.ObjIndex {
	out := rows[:0]
	for _, r := range rows {
		if r.Name == name || r.Schema+"."+r.Name == name {
			out = append(out, r)
		}
	}
	return out
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
