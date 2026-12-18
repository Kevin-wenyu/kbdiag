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
	var all, exact, partitioned, catalogOnly, unused, invalid bool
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
	summary := &cobra.Command{Use: "summary", Short: "Inventory object counts and sizes by schema", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if err := validateObjTarget(schemas, all, ""); err != nil {
			return err
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report { return build(cmd, x, i) })
	}}
	objScopeFlags(summary, &schemas, &all)
	summary.Flags().BoolVar(&exact, "exact", false, "compute exact sizes")
	summary.Flags().IntVar(&budget, "exact-budget", 20, "exact-size budget")
	tables := &cobra.Command{Use: "table [name]", Aliases: []string{"tables"}, Short: "Rank tables or inspect a single table", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if err := validateObjTarget(schemas, all, target); err != nil {
			return err
		}
		if len(args) == 1 {
			return runTableLookup(cmd.Context(), g, out, stderr, args[0], schemas, catalogOnly)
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
	tables.Flags().BoolVar(&catalogOnly, "catalog-only", false, "skip AccessShareLock size/indexdef probes on single-table lookup and use catalog estimates")
	indexes := &cobra.Command{Use: "index [name]", Aliases: []string{"indexes"}, Short: "Rank indexes or inspect a single index", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if by != "" && by != "size" && by != "scans" {
			return fmt.Errorf("--by must be size or scans")
		}
		if len(args) == 1 {
			target := args[0]
			if target == "" {
				return fmt.Errorf("index name must not be empty")
			}
			if cmd.Flags().Changed("unused") || cmd.Flags().Changed("invalid") {
				return fmt.Errorf("--unused and --invalid cannot be used with a target index name")
			}
			if err := validateObjTarget(schemas, all, target); err != nil {
				return err
			}
			return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
				o := facts.ObjIndexesOptions{Schemas: schemas, AllSchemas: all, Exact: exact, ExactBudget: budget, Limit: limit, By: by, Target: target}
				list, detail := scenario.CollectObjIndexDetail(cmd.Context(), x, target, o)
				return scenario.ObjIndexDetail(i, target, list, detail)
			})
		}
		if err := validateObjTarget(schemas, all, ""); err != nil {
			return err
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
	seq := &cobra.Command{Use: "seq [name]", Aliases: []string{"sequence"}, Short: "Check sequence capacity and exhaustion risk", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		target := ""
		if len(args) == 1 {
			target = args[0]
		}
		if err := validateObjTarget(schemas, all, target); err != nil {
			return err
		}
		return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
			v := probe.SeqListInScope(cmd.Context(), x, schemas, all, target)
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
	var partSchemas []string
	var partAll, partTree, partBounds bool
	var partLimit int
	var partBy, partGroupBy string
	partition := &cobra.Command{
		Use:     "partition [name]",
		Aliases: []string{"partitions", "part"},
		Short:   "Inspect partition topology, hierarchy and leaf capacity",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := ""
			if len(args) == 1 {
				target = args[0]
				if strings.TrimSpace(target) == "" {
					return fmt.Errorf("partition target name must not be empty")
				}
			}
			if err := validateObjTarget(partSchemas, partAll, target); err != nil {
				return err
			}
			return diagnose(cmd.Context(), g, out, func(x *pgx.Conn, i facts.Context) *report.Report {
				ctx := cmd.Context()
				o := facts.PartitionOptions{
					Target:     target,
					By:         partBy,
					GroupBy:    partGroupBy,
					Schemas:    partSchemas,
					Tree:       partTree,
					Bounds:     partBounds,
					AllSchemas: partAll,
					Limit:      partLimit,
				}
				return scenario.Partition(i, probe.Partitions(ctx, x), o, func(parents map[uint32]uint32) facts.PartitionBounds {
					return probe.PartitionBounds(ctx, x, parents)
				})
			})
		},
	}
	objScopeFlags(partition, &partSchemas, &partAll)
	partition.Flags().StringVar(&partBy, "by", "leaves", "order roots by leaves or size")
	partition.Flags().IntVar(&partLimit, "limit", 20, "rows to display")
	partition.Flags().BoolVar(&partTree, "tree", false, "show full partition hierarchy tree")
	partition.Flags().BoolVar(&partBounds, "bounds", false, "show partition bound expressions from system catalogs (no per-relation size locks; subject to catalog locks and timeouts)")
	partition.Flags().StringVar(&partGroupBy, "group-by", "", "group leaf capacity by schema")
	c.AddCommand(summary, tables, partition, indexes, seq)
	return c
}

func runTableLookup(ctx context.Context, g *globalFlags, stdout, stderr io.Writer, rawName string, schemas []string, catalogOnly bool) error {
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
			s = probe.TableStats(ctx, x, info, oid)
			if catalogOnly {
				z = facts.TableSizes{Status: facts.StatusNotApplicable, Reason: "catalog-only: skipped AccessShareLock size probes; see sys_class.relpages estimate"}
				ix = probe.TableIndexesCatalogOnly(ctx, x, oid)
			} else {
				z = probe.TableSize(ctx, x, oid)
				ix = probe.TableIndexes(ctx, x, oid, z.Status == facts.StatusOK)
			}
		}
		rep, found := scenario.TableWithOptions(info, i, z, s, ix, probe.FreezeLimits(ctx, x), probe.VacuumSettings(ctx, x), scenario.TableOptions{CatalogOnly: catalogOnly})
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

func parseSQLTarget(target string) (schema, name string, hasSchema, ok bool) {
	return facts.ParseSQLTarget(target)
}

func matchSQLTarget(rowSchema, rowName, target string) bool {
	return facts.MatchSQLTarget(rowSchema, rowName, target)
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
