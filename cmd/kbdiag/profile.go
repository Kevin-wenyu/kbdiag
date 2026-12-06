package main

import (
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
)

const (
	defaultProfileDuration = 10 * time.Second
	minProfileDuration     = 1 * time.Second
	maxProfileDuration     = 60 * time.Second
)

func newProfile(g *globalFlags, stdout io.Writer) *cobra.Command {
	duration := defaultProfileDuration
	c := &cobra.Command{
		Use:   "profile",
		Short: "Sample bounded 1s deltas of database counters, WAL rate, and wait events",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Profile(info, probe.Profile(ctx, x, duration))
			})
		},
	}
	c.Flags().DurationVar(&duration, "duration", defaultProfileDuration, "sampling window length between 1s and 60s")
	return c
}

func validateProfileFlags(duration, totalTimeout time.Duration) error {
	if duration < minProfileDuration || duration > maxProfileDuration {
		return fmt.Errorf("--duration must be between 1s and 60s, got %v", duration)
	}
	if duration+2*time.Second >= totalTimeout {
		return fmt.Errorf("--duration %v requires --total-timeout >= %v (currently %v)", duration, duration+5*time.Second, totalTimeout)
	}
	return nil
}
