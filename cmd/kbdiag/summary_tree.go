package main

import (
	"context"
	"io"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

func newHATree(g *globalFlags, w io.Writer) *cobra.Command {
	c := commandGroup("ha", "Replication and repmgr cluster")
	summary := &cobra.Command{Use: "summary", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		return diagnose(ctx, g, w, func(x *pgx.Conn, i facts.Context) *report.Report {
			d := scenario.CollectHASummary(ctx, scenario.HASummarySources{
				Nodes: func(c context.Context) facts.ClusterNodes { return probe.ClusterNodes(c, x, i) }, Events: func(c context.Context) facts.ClusterEvents { return probe.ClusterEvents(c, x, i) }, ClusterSync: func(c context.Context, n facts.ClusterNodes) facts.ClusterSyncs {
					return probe.ClusterSync(c, x, i, n, g.cfg.Local(), g.cfg.Loopback())
				}, Downstreams: func(c context.Context) facts.ReplDownstreams { return probe.ReplDownstreams(c, x) }, Sync: func(c context.Context) facts.ReplSync { return probe.ReplSync(c, x, i) }, Upstream: func(c context.Context) facts.InstUpstream { return probe.InstUpstream(c, x, i) }, Replay: func(c context.Context) facts.ReplReplay { return probe.ReplReplay(c, x, i) }, Slots: func(c context.Context) facts.SlotList { return probe.SlotList(c, x) }, Position: func(c context.Context) facts.WALPosition { return probe.WALPosition(c, x) }, WAL: func(c context.Context) facts.SpaceWAL { return probe.SpaceWAL(c, x) }, Archive: func(c context.Context) facts.ArchiveStatus { return probe.ArchiveStatus(c, x) }, Ready: func(c context.Context) facts.ArchiveReady { return probe.ArchiveReady(c, x) }})
			r := scenario.HASummary(i, d)
			return r
		})
	}}
	repl := newRepl(g, w)
	repl.Aliases = []string{"replication"}
	c.AddCommand(summary, repl, newSlots(g, w), newCluster(g, w))
	c.RunE = summary.RunE
	return c
}
func newMaintTree(g *globalFlags, w io.Writer) *cobra.Command {
	c := commandGroup("maint", "Vacuum, freeze, and maintenance health")
	var vacSchemas, frSchemas []string
	var vacAll, frAll bool
	vac := newVacuum(g, w)
	vac.Flags().StringArrayVar(&vacSchemas, "schema", nil, "filter table schemas (repeatable)")
	vac.Flags().BoolVar(&vacAll, "all-schemas", false, "include all schemas")
	vac.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := scenario.ValidateMaintSummaryOptions(scenario.MaintSummaryOptions{Schemas: vacSchemas, AllSchemas: vacAll}); err != nil {
			return err
		}
		ctx := cmd.Context()
		return diagnose(ctx, g, w, func(x *pgx.Conn, i facts.Context) *report.Report {
			return scenario.Vacuum(i, probe.VacuumTablesInSchemas(ctx, x, i, vacSchemas, vacAll), probe.VacuumProgress(ctx, x, i), probe.VacuumSettings(ctx, x), scenario.VacuumOptions{Limit: maintenanceLimit(cmd), Schemas: vacSchemas, AllSchemas: vacAll})
		})
	}
	fr := newFreeze(g, w)
	fr.Flags().StringArrayVar(&frSchemas, "schema", nil, "filter table schemas (repeatable)")
	fr.Flags().BoolVar(&frAll, "all-schemas", false, "include all schemas")
	fr.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := scenario.ValidateMaintSummaryOptions(scenario.MaintSummaryOptions{Schemas: frSchemas, AllSchemas: frAll}); err != nil {
			return err
		}
		ctx := cmd.Context()
		return diagnose(ctx, g, w, func(x *pgx.Conn, i facts.Context) *report.Report {
			return scenario.Freeze(i, probe.FreezeDatabases(ctx, x), probe.FreezeTablesInSchemas(ctx, x, frSchemas, frAll), probe.FreezeLimits(ctx, x), scenario.FreezeOptions{Limit: maintenanceLimit(cmd), Schemas: frSchemas, AllSchemas: frAll})
		})
	}
	var ss []string
	var aa bool
	sum := &cobra.Command{Use: "summary", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		return diagnose(ctx, g, w, func(x *pgx.Conn, i facts.Context) *report.Report {
			schemas := scenario.MaintSummarySchemas(ss, aa)
			d := scenario.CollectMaintSummary(ctx, scenario.MaintSummarySources{VacuumTables: func(c context.Context) facts.VacuumTables { return probe.VacuumTablesInSchemas(c, x, i, schemas, aa) }, Progress: func(c context.Context) facts.VacuumProgress { return probe.VacuumProgress(c, x, i) }, Settings: func(c context.Context) facts.VacuumSettings { return probe.VacuumSettings(c, x) }, Databases: func(c context.Context) facts.FreezeDatabases { return probe.FreezeDatabases(c, x) }, Tables: func(c context.Context) facts.FreezeTables { return probe.FreezeTablesInSchemas(c, x, schemas, aa) }, Limits: func(c context.Context) facts.FreezeLimits { return probe.FreezeLimits(c, x) }, CheckpointStats: func(c context.Context) facts.CheckpointStats { return probe.CheckpointStats(c, x) }, CheckpointLast: func(c context.Context) facts.CheckpointLast { return probe.CheckpointLast(c, x) }, CheckpointSettings: func(c context.Context) facts.CheckpointSettings { return probe.CheckpointSettings(c, x) }})
			r := scenario.MaintSummary(i, d, scenario.MaintSummaryOptions{Schemas: ss, AllSchemas: aa, TablesPreFiltered: true})
			return r
		})
	}}
	objScopeFlags(c, &ss, &aa)
	sum.Flags().StringArrayVar(&ss, "schema", nil, "filter table schemas (repeatable)")
	sum.Flags().BoolVar(&aa, "all-schemas", false, "include all schemas")
	c.AddCommand(sum, vac, fr)
	c.RunE = sum.RunE
	return c
}
func newInstTree(g *globalFlags, w io.Writer) *cobra.Command {
	c := commandGroup("inst", "Instance configuration and license")
	sum := &cobra.Command{Use: "summary", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		return diagnose(ctx, g, w, func(x *pgx.Conn, i facts.Context) *report.Report {
			d := scenario.CollectInstSummary(ctx, scenario.InstSummarySources{Info: func(c context.Context) facts.InstInfo { return probe.InstInfo(c, x) }, Params: func(c context.Context) facts.ParamsChanged { return probe.ParamsChanged(c, x) }, License: func(c context.Context) facts.LicenseInfo { return probe.LicenseInfo(c, x) }})
			r := scenario.InstSummary(i, d)
			return r
		})
	}}
	c.AddCommand(sum, newParams(g, w), newLicense(g, w))
	c.RunE = sum.RunE
	return c
}

func maintenanceLimit(cmd *cobra.Command) int { n, _ := cmd.Flags().GetInt("limit"); return n }
