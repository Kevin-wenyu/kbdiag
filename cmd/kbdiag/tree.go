package main

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

func addCommandTree(root *cobra.Command, g *globalFlags, stdout, stderr io.Writer) {
	root.AddGroup(&cobra.Group{ID: "live", Title: "Live troubleshooting:"}, &cobra.Group{ID: "storage", Title: "Objects and storage:"}, &cobra.Group{ID: "operations", Title: "Maintenance and instance:"}, &cobra.Group{ID: "health", Title: "Health check:"}, &cobra.Group{ID: "tools", Title: "CLI utilities:"})
	root.SetHelpCommandGroupID("tools")
	root.SetCompletionCommandGroupID("tools")
	session := newSessionTree(g, stdout, stderr)
	lock := newLockTree(g, stdout)
	sql := newTop(g, stdout)
	sql.Use, sql.Short = "sql", "Cumulative SQL statistics; defaults to top"
	sql.Args = noUnknownArgs
	sql.AddCommand(newTop(g, stdout), newSQLShow(g, stdout))
	obj := newObjectTree(g, stdout, stderr)
	wal := newWAL(g, stdout)
	wal.Args = noUnknownArgs
	wal.AddCommand(newArchive(g, stdout), newCheckpoint(g, stdout))
	maint := newMaintTree(g, stdout)
	ha := newHATree(g, stdout)
	inst := newInstTree(g, stdout)
	groups := []struct {
		id       string
		commands []*cobra.Command
	}{
		{"live", []*cobra.Command{newStatus(g, stdout), session, lock, newTxn(g, stdout), sql}},
		{"storage", []*cobra.Command{obj, newSpace(g, stdout), wal}},
		{"operations", []*cobra.Command{maint, ha, inst}},
		{"health", []*cobra.Command{newCheck(g, stdout)}},
	}
	for _, group := range groups {
		for _, cmd := range group.commands {
			cmd.GroupID = group.id
			root.AddCommand(cmd)
		}
	}
	// Compatibility handlers are independent commands, never recursive Execute calls.
	// In particular top-objects must keep both its table and index probes.
	for _, cmd := range []*cobra.Command{newRepl(g, stdout), newSlots(g, stdout), newCluster(g, stdout), newVacuum(g, stdout), newFreeze(g, stdout), newParams(g, stdout), newLicense(g, stdout), newTop(g, stdout), newTopObjects(g, stdout), newSeq(g, stdout), newArchive(g, stdout), newCheckpoint(g, stdout), newWaits(g, stdout), newProgress(g, stdout), newTable(g, stdout, stderr)} {
		cmd.Hidden = true
		root.AddCommand(cmd)
	}
}

func commandGroup(name, short string, children ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: name, Short: short, Args: noUnknownArgs, RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
	c.AddCommand(children...)
	return c
}

func unknownArgument(cmd *cobra.Command, arg string) error {
	msg := fmt.Sprintf("unknown command or argument %q for %q", arg, cmd.CommandPath())
	if suggestions := cmd.SuggestionsFor(arg); len(suggestions) > 0 {
		msg += "\nDid you mean?\n  " + strings.Join(suggestions, "\n  ")
	}
	return fmt.Errorf("%s", msg)
}

func noUnknownArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return unknownArgument(cmd, args[0])
	}
	return nil
}

func positivePID(cmd *cobra.Command, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("expected at most one positive int32 PID")
	}
	if len(args) == 0 {
		return nil
	}
	n, err := strconv.ParseInt(args[0], 10, 32)
	if err != nil || n <= 0 {
		return unknownArgument(cmd, args[0])
	}
	return nil
}

func newSessionTree(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	c := newSessions(g, stdout, stderr)
	drill := newSession(g, stdout, stderr)
	listRun := c.RunE
	c.Use, c.Aliases, c.Short = "session [pid]", []string{"sessions"}, "List sessions or inspect one PID; waits and global operation progress"
	c.Args = positivePID
	// Both paths share the threshold flag; the PID handler owns its own value.
	c.Flags().AddFlag(drill.Flags().Lookup("lock-wait-warn"))
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return listRun(cmd, args)
		}
		if err := drill.Flags().Set("idle-in-txn-warn", cmd.Flag("idle-in-txn-warn").Value.String()); err != nil {
			return err
		}
		return drill.RunE(cmd, args)
	}
	c.AddCommand(newWaits(g, stdout), newProgress(g, stdout))
	return c
}

func newLockTree(g *globalFlags, stdout io.Writer) *cobra.Command {
	c := newLocks(g, stdout)
	c.Use, c.Aliases = "lock [pid]", []string{"locks"}
	c.Args = positivePID
	c.Flags().Bool("tree", false, "show blocking tree and queued predecessors")
	c.Flags().String("table", "", "filter locks by relation name")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		opts := lockTreeOptions(cmd, args)
		ctx := cmd.Context()
		return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
			locks := probe.LockList(ctx, x, info)
			return scenario.Locks(info, locks, opts)
		})
	}
	return c
}

func lockTreeOptions(cmd *cobra.Command, args []string) scenario.LocksOptions {
	o := scenario.LocksOptions{Thresholds: rule.Defaults}
	o.Tree, _ = cmd.Flags().GetBool("tree")
	o.FilterTable, _ = cmd.Flags().GetString("table")
	o.Limit, _ = cmd.Flags().GetInt("limit")
	o.Thresholds.LockWaitWarnS, _ = cmd.Flags().GetFloat64("lock-wait-warn")
	if len(args) > 0 {
		pid, _ := strconv.ParseInt(args[0], 10, 32) // positivePID validates first
		o.FilterPID = int32(pid)
	}
	return o
}

func newSQLShow(g *globalFlags, stdout io.Writer) *cobra.Command {
	var id string
	var sqlDB, sqlUser string
	c := &cobra.Command{Use: "show", Short: "Inspect cumulative SQL profile by signed queryid"}
	c.Flags().StringVar(&id, "id", "", "signed decimal int64 query ID (including 0)")
	c.Flags().StringVar(&sqlDB, "sql-db", "", "filter by statement database")
	c.Flags().StringVar(&sqlUser, "sql-user", "", "filter by statement user")
	c.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			return fmt.Errorf("provide one query ID using --id or one positional argument")
		}
		supplied := cmd.Flags().Changed("id")
		if supplied && len(args) > 0 {
			return fmt.Errorf("--id and positional query ID are mutually exclusive")
		}
		if !supplied && len(args) == 0 {
			return fmt.Errorf("query ID required: use --id=<signed-int64>")
		}
		raw := id
		if len(args) == 1 {
			raw = args[0]
		}
		if !decimalInt64(raw) {
			return fmt.Errorf("query ID must be a decimal signed int64, got %q", raw)
		}
		id = raw
		return nil
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return diagnose(cmd.Context(), g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
			id64, _ := strconv.ParseInt(id, 10, 64)
			factsResult := probe.SQLShow(cmd.Context(), x, info, facts.SQLShowOptions{QueryID: id64, SQLDB: sqlDB, SQLUser: sqlUser})
			return scenario.SQLShow(info, factsResult, scenario.SQLShowOptions{QueryID: id64, SQLDB: sqlDB, SQLUser: sqlUser})
		})
	}
	return c
}

func decimalInt64(s string) bool {
	digits := s
	if strings.HasPrefix(digits, "-") || strings.HasPrefix(digits, "+") {
		digits = digits[1:]
	}
	if digits == "" {
		return false
	}
	for _, ch := range digits {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

func unavailableReport(operation string, info facts.Context, reason string) *report.Report {
	rep := report.New(operation, info, rule.Result{Verdict: rule.VerdictUNKNOWN})
	rep.AddProbe(operation, facts.StatusSkipped, reason, []string{}, [][]any{}, 0)
	return rep
}

// newObjectTree wires the object inventory and targeted object commands.
func newObjectTree(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	return newObjectCommands(g, stdout, stderr)
}

// Shared validation runs before budget/debug setup and before any connection.
func validateCommandFlags(cmd *cobra.Command, g *globalFlags) error {
	if g.cfg.Port < 1 || g.cfg.Port > 65535 {
		return fmt.Errorf("--port must be between 1 and 65535")
	}
	for name, allowed := range map[string][]string{
		"by":    {"time", "mean", "calls", "io", "temp", "size", "rows", "dead", "seq_scan", "scans"},
		"sort":  {"", "xact", "query"},
		"state": {"", "active", "idle", "idle-in-txn", "waiting"},
	} {
		if cmd.Flags().Lookup(name) == nil {
			continue
		}
		value, _ := cmd.Flags().GetString(name)
		valid := false
		for _, candidate := range allowed {
			if candidate == value {
				valid = true
			}
		}
		if !valid {
			return fmt.Errorf("--%s must be one of %s, got %q", name, strings.Join(allowed, ", "), value)
		}
	}
	for _, name := range []string{"limit", "sql-len"} {
		if f := cmd.Flags().Lookup(name); f != nil {
			n, _ := cmd.Flags().GetInt(name)
			if n < 0 && (name != "sql-len" || f.Changed) {
				return fmt.Errorf("--%s must be non-negative", name)
			}
		}
	}
	for _, name := range []string{"idle-in-txn-warn", "lock-wait-warn", "xact-warn", "prepared-warn", "min-xact-age"} {
		if cmd.Flags().Lookup(name) != nil {
			n, _ := cmd.Flags().GetFloat64(name)
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return fmt.Errorf("--%s must be finite and non-negative", name)
			}
		}
	}
	return nil
}

func hasReportOutput(err error) bool {
	if err == nil {
		return true
	}
	e, ok := err.(*exitError)
	return ok && e.err == nil
}
