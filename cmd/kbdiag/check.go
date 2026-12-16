package main

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
)

func newCheck(g *globalFlags, stdout io.Writer) *cobra.Command {
	var htmlFile string
	var htmlRawSQL bool
	c := &cobra.Command{
		Use:   "check",
		Short: "Bounded health check: fatal findings first, with explicit domain coverage",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			var htmlErr error
			err := diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				var inst facts.InstInfo
				data := scenario.CollectCheck(ctx, scenario.CheckSources{
					Info:    func(c context.Context) facts.InstInfo { inst = probe.InstInfo(c, x); return inst },
					License: func(c context.Context) facts.LicenseInfo { return probe.LicenseInfo(c, x) },
					Disk: func(c context.Context) facts.SpaceDisk {
						d := probe.SpaceDiskContext(c, inst, facts.SpaceTablespaces{Status: facts.StatusNotApplicable}, g.cfg.Local(), g.cfg.Loopback())
						probe.LogDebug(c, facts.SpaceDiskID, "local-socket-statfs", "", len(d.Rows), 0, d.Status, nil)
						return d
					},
					WAL: func(c context.Context) facts.SpaceWAL {
						if !g.cfg.Local() {
							return facts.SpaceWAL{Status: facts.StatusNotApplicable, Reason: "check disk domain requires a local Unix socket"}
						}
						return probe.SpaceWAL(c, x)
					},
					Downstreams: func(c context.Context) facts.InstDownstreams { return probe.InstDownstreams(c, x) },
					Upstream:    func(c context.Context) facts.InstUpstream { return probe.InstUpstream(c, x, info) },
					Sync:        func(c context.Context) facts.ReplSync { return probe.ReplSync(c, x, info) },
					Replay:      func(c context.Context) facts.ReplReplay { return probe.ReplReplay(c, x, info) },
					Slots:       func(c context.Context) facts.SlotList { return probe.SlotList(c, x) },
					Archive:     func(c context.Context) facts.ArchiveStatus { return probe.ArchiveStatus(c, x) },
					Ready:       func(c context.Context) facts.ArchiveReady { return probe.ArchiveReady(c, x) },
					Databases:   func(c context.Context) facts.FreezeDatabases { return probe.FreezeDatabases(c, x) },
					Limits:      func(c context.Context) facts.FreezeLimits { return probe.FreezeLimits(c, x) },
					Locks:       func(c context.Context) facts.LockList { return probe.LockList(c, x, info) },
					Activity:    func(c context.Context) facts.SessionActivity { return probe.SessionActivity(c, x, info) },
					Indexes:     func(c context.Context) facts.ObjIndexes { return probe.CheckInvalidIndex(c, x) },
					Prepared:    func(c context.Context) facts.TxnPrepared { return probe.TxnPrepared(c, x, info) },
				})
				rep := scenario.Check(info, data, rule.Defaults)
				if htmlFile != "" {
					htmlErr = report.WriteCheckHTMLFile(htmlFile, rep, report.CheckHTMLOptions{IncludeRawSQL: htmlRawSQL})
				}
				return rep
			})
			if htmlErr != nil {
				return &exitError{code: report.ExitCode(rule.VerdictUNKNOWN), err: fmt.Errorf("write html report: %w", htmlErr)}
			}
			return err
		},
	}
	c.Flags().StringVar(&htmlFile, "html", "", "write an offline static HTML report")
	c.Flags().BoolVar(&htmlRawSQL, "html-raw-sql", false, "include raw SQL in HTML report")
	return c
}
