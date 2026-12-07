package main

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/conn"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

// commandModes is the source for top-level help and generated CLI documentation.
var commandModes = map[string]string{
	"session": "triage", "lock": "triage", "txn": "triage", "progress": "triage", "profile": "triage",
	"vacuum": "triage", "wal": "triage", "repl": "triage", "slots": "triage", "cluster": "triage",
	"server": "inventory",
	"status": "both", "sql": "both", "space": "both", "object": "both", "freeze": "both", "checkpoint": "both", "check": "both",
}

func addCommandTree(root *cobra.Command, g *globalFlags, stdout, stderr io.Writer) {
	root.AddGroup(&cobra.Group{ID: "entry", Title: "Entry:"}, &cobra.Group{ID: "runtime", Title: "Runtime & Concurrency:"}, &cobra.Group{ID: "workload", Title: "Workload:"}, &cobra.Group{ID: "storage", Title: "Storage & Objects:"}, &cobra.Group{ID: "durability", Title: "Durability & Flush:"}, &cobra.Group{ID: "server", Title: "Replication & Server:"}, &cobra.Group{ID: "patrol", Title: "Health Check:"})
	root.SetHelpCommandGroupID("entry")
	root.SetCompletionCommandGroupID("entry")
	sql := newTop(g, stdout)
	sql.Use, sql.Short = "sql", "Cumulative SQL statistics; defaults to top"
	sql.Args = noUnknownArgs
	sql.AddCommand(newTop(g, stdout), newSQLShow(g, stdout))
	object := newObjectTree(g, stdout, stderr)
	object.Use, object.Aliases = "object", []string{"obj"}
	wal := newWAL(g, stdout)
	wal.Args = noUnknownArgs
	checkpointCompat := newCheckpoint(g, stdout)
	checkpointCompat.Hidden = true
	wal.AddCommand(newArchive(g, stdout), checkpointCompat)
	server := newInstTree(g, stdout)
	server.Use = "server"
	for _, child := range server.Commands() {
		if child.Name() == "summary" {
			child.Hidden = true
		}
	}
	maint := newMaintTree(g, stdout)
	vac, _, _ := maint.Find([]string{"vacuum"})
	fr, _, _ := maint.Find([]string{"freeze"})
	maint.RemoveCommand(vac, fr)
	groups := []struct {
		id       string
		commands []*cobra.Command
	}{
		{"entry", []*cobra.Command{newStatus(g, stdout)}},
		{"runtime", []*cobra.Command{newSessionTree(g, stdout, stderr), newLockTree(g, stdout), newTxn(g, stdout), newProgress(g, stdout)}},
		{"workload", []*cobra.Command{sql, newProfile(g, stdout)}},
		{"storage", []*cobra.Command{newSpace(g, stdout), object, vac, fr}},
		{"durability", []*cobra.Command{wal, newCheckpoint(g, stdout)}},
		{"server", []*cobra.Command{newRepl(g, stdout), newSlots(g, stdout), newCluster(g, stdout), server}},
		{"patrol", []*cobra.Command{newCheck(g, stdout)}},
	}
	for _, group := range groups {
		for _, cmd := range group.commands {
			cmd.GroupID = group.id
			mode := commandModes[cmd.Name()]
			cmd.Annotations = map[string]string{"mode": mode}
			cmd.Short += " [" + mode + "]"
			root.AddCommand(cmd)
		}
	}
	for _, cmd := range []*cobra.Command{newMaintTree(g, stdout), newHATree(g, stdout), newInstTree(g, stdout), newParams(g, stdout), newLicense(g, stdout), newTop(g, stdout), newTopObjects(g, stdout), newSeq(g, stdout), newArchive(g, stdout), newWaits(g, stdout), newTable(g, stdout, stderr)} {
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
	c.Use, c.Aliases, c.Short = "session [pid]", []string{"sessions"}, "List sessions or inspect one PID; wait summary"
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
	progress := newProgress(g, stdout)
	progress.Hidden = true
	c.AddCommand(newWaits(g, stdout), progress)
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
			locks := probe.LockList(ctx, x, info, opts.FilterPID)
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
	c := &cobra.Command{Use: "show [signed-int64]", Long: "Inspect cumulative SQL profile using --id=<signed-int64> or one positional signed decimal int64 (including 0). Use -- before a negative positional ID. The two forms are mutually exclusive.", Example: "  kbdiag sql show --id=-123\n  kbdiag sql show -- -123", Short: "Inspect cumulative SQL profile by signed queryid"}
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

// newObjectTree wires the object inventory and targeted object commands.
func newObjectTree(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	return newObjectCommands(g, stdout, stderr)
}

func allowedByValues(cmd *cobra.Command) []string {
	switch cmd.Name() {
	case "table":
		return []string{"size", "rows", "dead", "seq_scan"}
	case "index":
		return []string{"size", "scans"}
	case "sql", "top":
		return []string{"time", "mean", "calls", "io", "temp"}
	default:
		return []string{"time", "mean", "calls", "io", "temp", "size", "rows", "dead", "seq_scan", "scans"}
	}
}

// Shared validation runs before budget/debug setup and before any connection.
func validateCommandFlags(cmd *cobra.Command, args []string, g *globalFlags) error {
	if cmd.Flags().Lookup("schema") != nil {
		schemas, _ := cmd.Flags().GetStringArray("schema")
		all, _ := cmd.Flags().GetBool("all-schemas")
		if err := validateObjTarget(schemas, all, ""); err != nil {
			return err
		}
	}
	if cmd.Name() == "table" && cmd.Parent() != nil && (cmd.Parent().Name() == "obj" || cmd.Parent().Name() == "object") && len(args) == 1 {
		for _, flagName := range []string{"exact", "exact-budget", "limit", "by", "partitioned"} {
			if f := cmd.Flags().Lookup(flagName); f != nil && f.Changed {
				return fmt.Errorf("--%s applies only to table lists, not single-table lookup", flagName)
			}
		}
	}

	if cmd.Name() == "profile" {
		if dur, err := cmd.Flags().GetDuration("duration"); err == nil {
			if err := validateProfileFlags(dur, g.totalTimeout); err != nil {
				return err
			}
		}
	}

	if g.cfg.Port < 1 || g.cfg.Port > 65535 {
		return fmt.Errorf("--port must be between 1 and 65535")
	}
	switch g.cfg.SSLMode {
	case "", "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		return fmt.Errorf("--sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full; got %q", g.cfg.SSLMode)
	}
	if err := conn.ValidateConfig(g.cfg); err != nil {
		return err
	}
	validations := map[string][]string{
		"sort":  {"", "xact", "query"},
		"state": {"", "active", "idle", "idle-in-txn", "waiting"},
	}
	if cmd.Flags().Lookup("by") != nil {
		validations["by"] = allowedByValues(cmd)
	}
	for name, allowed := range validations {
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
	for _, name := range []string{"limit", "sql-len", "events-limit", "exact-budget"} {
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
	if cmd.Flags().Lookup("xid") != nil {
		rawXID, _ := cmd.Flags().GetString("xid")
		rawGID, _ := cmd.Flags().GetString("gid")
		if _, _, _, err := rule.ParseTxnDrillFlags(cmd.Flags().Changed("xid"), rawXID, cmd.Flags().Changed("gid"), rawGID); err != nil {
			return err
		}
	}
	return nil
}
