// Command kbdiag diagnoses a KingbaseES instance from the command line.
// This file only parses flags and wires packages together.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/Kevin-wenyu/kbdiag/internal/conn"
	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/probe"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
	"github.com/Kevin-wenyu/kbdiag/internal/scenario"
)

var version = "dev"

func init() {
	cobra.EnableCommandSorting = false
	cobra.EnablePrefixMatching = false
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// exitError carries a non-usage exit code out of a command.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

// run returns the process exit code. Any error cobra raises on its own
// (unknown command or flag, bad arguments) is a usage error: 64, not 1,
// which would read as WARN.
func run(args []string, stdout, stderr io.Writer) int {
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root, cleanup := newRoot(stdout, stderr)
	defer cleanup()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.ExecuteContext(sigCtx)
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		if ee.err != nil {
			fmt.Fprintln(stderr, "kbdiag:", ee.err)
		}
		return ee.code
	}
	fmt.Fprintln(stderr, "kbdiag:", err)
	fmt.Fprintln(stderr, "Run 'kbdiag --help' for usage.")
	return report.ExitUsage
}

type globalFlags struct {
	cfg          conn.Config
	json         bool
	totalTimeout time.Duration
	debug        bool
	stderr       io.Writer
	cancel       context.CancelFunc
}

func newRoot(stdout, stderr io.Writer) (*cobra.Command, func()) {
	g := &globalFlags{stderr: stderr}
	root := &cobra.Command{
		Use:           "kbdiag",
		Short:         "Diagnose a KingbaseES instance from the command line",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		// statement_timeout=0 would mean no timeout at all.
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if g.cfg.QueryTimeout <= 0 {
				return fmt.Errorf("--timeout must be positive, got %v", g.cfg.QueryTimeout)
			}
			if g.totalTimeout <= 0 {
				return fmt.Errorf("--total-timeout must be positive, got %v", g.totalTimeout)
			}
			if err := validateCommandFlags(cmd, g); err != nil {
				return err
			}
			base := cmd.Context()
			if base == nil {
				base = context.Background()
			}
			ctx, cancel := context.WithTimeout(base, g.totalTimeout)
			g.cancel = cancel
			if g.debug {
				ctx = probe.WithDebug(ctx, stderr)
			}
			cmd.SetContext(ctx)
			return nil
		},
	}
	pf := root.PersistentFlags()
	pf.StringVar(&g.cfg.Host, "host", "", "server host, or socket directory (default /tmp)")
	pf.IntVarP(&g.cfg.Port, "port", "p", 54321, "server port")
	pf.StringVarP(&g.cfg.User, "user", "U", "system", "database user (password from PGPASSWORD or ~/.pgpass)")
	pf.StringVarP(&g.cfg.DBName, "dbname", "d", "test", "database to connect to")
	pf.DurationVar(&g.cfg.QueryTimeout, "timeout", 10*time.Second, "statement timeout for each query")
	pf.DurationVar(&g.totalTimeout, "total-timeout", 30*time.Second, "overall deadline for the whole command")
	pf.BoolVar(&g.json, "json", false, "print the report as JSON")
	pf.BoolVar(&g.debug, "debug", false, "log probe SQL templates, timings and row counts to stderr")
	addCommandTree(root, g, stdout, stderr)
	return root, func() {
		if g.cancel != nil {
			g.cancel()
		}
	}
}

// diagnose opens the connection, identifies the instance and hands both to
// build. A failed identify is exit 3: we reached the server but cannot say
// what it is, which is not "unavailable".
func diagnose(ctx context.Context, g *globalFlags, stdout io.Writer, build func(*pgx.Conn, facts.Context) *report.Report) error {
	x, err := conn.Open(ctx, g.cfg)
	if err != nil {
		return &exitError{code: report.ExitUnavailable, err: err}
	}
	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = x.Close(cctx)
	}()
	info, err := conn.Identify(ctx, x, g.cfg)
	if err != nil {
		return &exitError{code: report.ExitCode(rule.VerdictUNKNOWN), err: fmt.Errorf("identify instance: %w", err)}
	}
	if g.debug {
		writeIdentifyMetadata(g.stderr, info, g.cfg.Endpoint())
	}
	return write(build(x, info), g.json, stdout, g.cfg.Endpoint())
}

func newSessions(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	o := scenario.SessionsOptions{Thresholds: rule.Defaults, Sort: "xact", SQLLen: -1}
	c := &cobra.Command{
		Use:   "sessions",
		Short: "Who holds the connections (by state, wait events, and top sources) and which sessions are active, waiting, blocking, or idle in transaction",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch o.Sort {
			case "", "xact", "query":
			default:
				return fmt.Errorf("--sort must be xact or query; got %q", o.Sort)
			}
			switch o.State {
			case "", "active", "idle", "idle-in-txn", "waiting":
			default:
				return fmt.Errorf("--state must be one of active, idle, idle-in-txn, waiting; got %q", o.State)
			}
			if math.IsNaN(o.MinXactAgeS) || math.IsInf(o.MinXactAgeS, 0) || o.MinXactAgeS < 0 {
				return fmt.Errorf("--min-xact-age must be a finite non-negative number, got %v", o.MinXactAgeS)
			}
			if math.IsNaN(o.Thresholds.IdleInTxnWarnS) || math.IsInf(o.Thresholds.IdleInTxnWarnS, 0) || o.Thresholds.IdleInTxnWarnS < 0 {
				return fmt.Errorf("--idle-in-txn-warn must be a finite non-negative number, got %v", o.Thresholds.IdleInTxnWarnS)
			}
			if o.Limit < 0 {
				return fmt.Errorf("--limit must be non-negative (0 for all), got %d", o.Limit)
			}
			if cmd.Flags().Changed("sql-len") && o.SQLLen < 0 {
				return fmt.Errorf("--sql-len must be non-negative, got %d", o.SQLLen)
			}
			o.SQLUnlimited = cmd.Flags().Changed("sql-len") && o.SQLLen == 0
			if g.json {
				fs := cmd.Flags()
				if fs.Changed("all") || fs.Changed("wide") || fs.Changed("sort") || fs.Changed("session-user") ||
					fs.Changed("session-db") || fs.Changed("app") || fs.Changed("state") || fs.Changed("wait-type") ||
					fs.Changed("min-xact-age") || fs.Changed("sql-len") {
					fmt.Fprintln(stderr, "kbdiag: note: --json outputs unfiltered rows (subject to --limit); text display filters/sort are ignored in JSON mode")
				}
			}
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				act := probe.SessionActivity(ctx, x, info)
				probe.AttachSessionBlockers(ctx, x, &act, probe.DefaultBlockerBudget)
				return scenario.Sessions(info, act, o)
			})
		},
	}
	f := c.Flags()
	f.BoolVar(&o.All, "all", false, "text-only: list every session, including idle ones and background processes")
	f.BoolVar(&o.Wide, "wide", false, "text-only: show client:port, backend age, and queryid columns")
	f.StringVar(&o.Sort, "sort", "xact", "text-only: sort displayed sessions by xact (transaction age) or query (current/last statement start age)")
	f.StringVar(&o.SessionUser, "session-user", "", "text-only: filter displayed sessions by database user (summary/findings/JSON remain unfiltered)")
	f.StringVar(&o.SessionDB, "session-db", "", "text-only: filter displayed sessions by database name (summary/findings/JSON remain unfiltered)")
	f.StringVar(&o.App, "app", "", "text-only: filter displayed sessions by exact application_name")
	f.StringVar(&o.State, "state", "", "text-only: filter displayed sessions: active, idle, idle-in-txn, waiting (any non-idle wait event)")
	f.StringVar(&o.WaitType, "wait-type", "", "text-only: filter displayed sessions by wait_event_type (e.g. Lock, IO, LWLock)")
	f.Float64Var(&o.MinXactAgeS, "min-xact-age", 0, "text-only: filter displayed sessions with transaction age >= N seconds")
	f.IntVar(&o.SQLLen, "sql-len", -1, "text-only: max SQL width (default auto-fits terminal width; 0 for unlimited, bounded by track_activity_query_size)")
	limitFlag(c, &o.Limit)
	f.Float64Var(&o.Thresholds.IdleInTxnWarnS, "idle-in-txn-warn", rule.Defaults.IdleInTxnWarnS, "seconds idle in transaction before WARN")
	return c
}

func newSession(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	o := scenario.SessionOptions{Thresholds: rule.Defaults}
	c := &cobra.Command{
		Use:   "session <pid>",
		Short: "Show one session: its SQL, waits, locks held and who blocks it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pid, err := strconv.ParseInt(args[0], 10, 32)
			if err != nil || pid <= 0 {
				return fmt.Errorf("pid must be a positive integer, got %q", args[0])
			}
			o.PID = int32(pid)
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				rep, found := scenario.Session(info, probe.SessionActivity(ctx, x, info), probe.LockList(ctx, x, info), o)
				if !found {
					fmt.Fprintf(stderr, "kbdiag: no session with pid %d (it may have ended)\n", o.PID)
				}
				return rep
			})
		},
	}
	f := c.Flags()
	f.Float64Var(&o.Thresholds.IdleInTxnWarnS, "idle-in-txn-warn", rule.Defaults.IdleInTxnWarnS, "seconds idle in transaction before WARN")
	f.Float64Var(&o.Thresholds.LockWaitWarnS, "lock-wait-warn", rule.Defaults.LockWaitWarnS, "seconds waiting for a lock before WARN")
	return c
}

func newLocks(g *globalFlags, stdout io.Writer) *cobra.Command {
	o := scenario.LocksOptions{Thresholds: rule.Defaults}
	c := &cobra.Command{
		Use:   "locks",
		Short: "List lock waits and their direct blockers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Locks(info, probe.LockList(ctx, x, info), o)
			})
		},
	}
	limitFlag(c, &o.Limit)
	c.Flags().Float64Var(&o.Thresholds.LockWaitWarnS, "lock-wait-warn", rule.Defaults.LockWaitWarnS, "seconds waiting for a lock before WARN")
	return c
}

func newTxn(g *globalFlags, stdout io.Writer) *cobra.Command {
	o := scenario.TxnOptions{Thresholds: rule.Defaults}
	c := &cobra.Command{
		Use:   "txn",
		Short: "List open transactions and prepared (2PC) ones; flag long ones",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Txn(info, probe.SessionActivity(ctx, x, info), probe.TxnPrepared(ctx, x, info), o)
			})
		},
	}
	limitFlag(c, &o.Limit)
	f := c.Flags()
	f.Float64Var(&o.Thresholds.XactWarnS, "xact-warn", rule.Defaults.XactWarnS, "transaction age in seconds before WARN")
	f.Float64Var(&o.Thresholds.PreparedWarnS, "prepared-warn", rule.Defaults.PreparedWarnS, "prepared transaction age in seconds before WARN")
	return c
}

func newWaits(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "waits",
		Short: "Summarize what sessions are waiting on right now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Waits(info, probe.WaitSummary(ctx, x))
			})
		},
	}
}

func newStatus(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show what this instance is and whether its basics hold: role, replication, connections, sizes, disk",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				i := probe.InstInfo(ctx, x)
				return scenario.Status(info, i, probe.InstDatabases(ctx, x), probe.InstDownstreams(ctx, x),
					probe.InstUpstream(ctx, x, info), probe.InstDisk(i, g.cfg.Local(), g.cfg.Loopback()))
			})
		},
	}
}

func newSlots(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "slots",
		Short: "List replication slots; flag inactive ones",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Slots(info, probe.SlotList(ctx, x))
			})
		},
	}
}

func newSpace(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "space",
		Short: "Show where the space goes: filesystems, WAL, databases, tablespaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				t := probe.SpaceTablespaces(ctx, x)
				disk := probe.SpaceDisk(probe.InstInfo(ctx, x), t, g.cfg.Local(), g.cfg.Loopback())
				return scenario.Space(info, probe.InstDatabases(ctx, x), t, probe.SpaceWAL(ctx, x), disk)
			})
		},
	}
}

func newFreeze(g *globalFlags, stdout io.Writer) *cobra.Command {
	var o scenario.FreezeOptions
	c := &cobra.Command{
		Use:   "freeze",
		Short: "How far each database is from transaction ID wraparound; the oldest tables of this one",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Freeze(info, probe.FreezeDatabases(ctx, x), probe.FreezeTables(ctx, x), probe.FreezeLimits(ctx, x), o)
			})
		},
	}
	limitFlagN(c, &o.Limit, 20)
	return c
}

func newVacuum(g *globalFlags, stdout io.Writer) *cobra.Command {
	var o scenario.VacuumOptions
	c := &cobra.Command{
		Use:   "vacuum",
		Short: "Which tables have the most dead tuples, whether autovacuum will clean them, and what is vacuuming now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Vacuum(info, probe.VacuumTables(ctx, x, info), probe.VacuumProgress(ctx, x, info), probe.VacuumSettings(ctx, x), o)
			})
		},
	}
	limitFlagN(c, &o.Limit, 20)
	return c
}

func newArchive(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "archive",
		Short: "Whether WAL archiving works: settings, last success and failure, WAL waiting to be archived",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Archive(info, probe.ArchiveStatus(ctx, x), probe.ArchiveReady(ctx, x))
			})
		},
	}
}

func newParams(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "params",
		Short: "Which parameters are not at their default and where they are set; flag changes waiting for a restart",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Params(info, probe.ParamsChanged(ctx, x))
			})
		},
	}
}

func newRepl(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "repl",
		Short: "Replication from this node's side: each standby's lag and the synchronous settings on a primary; receive and replay on a standby",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Repl(info, probe.ReplDownstreams(ctx, x), probe.ReplSync(ctx, x, info), probe.InstUpstream(ctx, x, info), probe.ReplReplay(ctx, x, info))
			})
		},
	}
}

// repmgrDB is where KES keeps repmgr's metadata (stage 0 of plan
// 2026-09-27); cluster connects there unless -d is given.
const repmgrDB = "esrep"

func newCluster(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "cluster",
		Short: "repmgr's view of the cluster (nodes, roles, upstreams, latest events), checked against this node; connects to database esrep unless -d is given",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			// skip, when set, replaces the metadata probes: kbdiag could
			// not read them, and must not call the cluster OK.
			build := func(skip string, explicit bool) func(*pgx.Conn, facts.Context) *report.Report {
				return func(x *pgx.Conn, info facts.Context) *report.Report {
					n, e := probe.ClusterNodes(ctx, x, info), probe.ClusterEvents(ctx, x, info)
					if explicit && n.Status == facts.StatusNotApplicable { // -d named the metadata database, yet it has none
						skip = "no repmgr schema in database " + info.Database + " named by -d; repmgr keeps it in database " + repmgrDB + " by default"
					}
					if skip != "" {
						n = facts.ClusterNodes{Status: facts.StatusSkipped, Reason: skip}
						e = facts.ClusterEvents{Status: facts.StatusSkipped, Reason: skip}
					}
					s := probe.ClusterSync(ctx, x, info, n, g.cfg.Local(), g.cfg.Loopback())
					return scenario.Cluster(info, n, e, probe.InstDownstreams(ctx, x), s)
				}
			}
			if f := cmd.Flag("dbname"); f != nil && f.Changed {
				return diagnose(ctx, g, stdout, build("", true))
			}
			// no esrep database: not a KES repmgr cluster; the default
			// database then says so (no repmgr schema: not_applicable).
			// esrep refusing this user (pg_hba, CONNECT) is not exit 69:
			// the instance answered, so report from the default database.
			cg := *g
			cg.cfg.DBName = repmgrDB
			x, err := conn.Open(ctx, cg.cfg)
			switch {
			case err == nil:
				x.Close(ctx)
			case conn.MissingDatabase(err):
				return diagnose(ctx, g, stdout, build("", false))
			case conn.ServerError(err):
				return diagnose(ctx, g, stdout, build("cannot connect to database "+repmgrDB+": "+err.Error(), false))
			}
			return diagnose(ctx, &cg, stdout, build("", false))
		},
	}
}

func newTopObjects(g *globalFlags, stdout io.Writer) *cobra.Command {
	var o scenario.TopObjectsOptions
	var exact bool
	c := &cobra.Command{
		Use:   "top-objects",
		Short: "The largest tables (heap, indexes, TOAST) and indexes of this database (lock-free estimate by default; --exact sizes at most 50 estimated candidates per list)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.TopObjects(info, probe.ObjectTables(ctx, x, exact), probe.ObjectIndexes(ctx, x, exact), o)
			})
		},
	}
	limitFlagN(c, &o.Limit, 20)
	c.Flags().BoolVar(&exact, "exact", false, "size up to 50 estimated candidates per list (takes AccessShareLock)")
	return c
}

func newTable(g *globalFlags, stdout, stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "table <name>",
		Short: "One table: size, rows, vacuum and analyze, freeze age, access, indexes (the name follows SQL rules: unquoted folds to lower case)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("table name must not be empty")
			}
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				i := probe.TableInfo(ctx, x, name)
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
				case len(i.Rows) == 0:
					fmt.Fprintf(stderr, "kbdiag: no table %q in database %q (unquoted names fold to lower case; quote them as in SQL: '\"Name\"'; use -d for another database)\n", name, info.Database)
				default:
					fmt.Fprintf(stderr, "kbdiag: %q is not a table (relkind %s)\n", name, i.Rows[0].Relkind)
				}
				return rep
			})
		},
	}
}

func newTop(g *globalFlags, stdout io.Writer) *cobra.Command {
	o := scenario.TopOptions{By: "time"}
	var sqlDB, sqlUser string
	c := &cobra.Command{
		Use:   "top",
		Short: "Cumulative top SQL from sys_stat_statements; says so when statements are not being collected",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, ok := scenario.TopOrders[o.By]; !ok {
				return fmt.Errorf("--by must be time, mean, calls, io or temp, got %q", o.By)
			}
			ctx := cmd.Context()
			err := diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				top := probe.SQLTop(ctx, x, info)
				top.Rows = filterSQLRows(top.Rows, sqlDB, sqlUser)
				return scenario.Top(info, top, o)
			})
			if !g.json && (sqlDB != "" || sqlUser != "") && hasReportOutput(err) {
				fmt.Fprintf(stdout, "SQL filter: sql_db=%q sql_user=%q (connection_db is shown in the header)\n", sqlDB, sqlUser)
			}
			return err
		},
	}
	limitFlagN(c, &o.Limit, 20)
	c.Flags().StringVar(&sqlDB, "sql-db", "", "filter statement statistics by database name")
	c.Flags().StringVar(&sqlUser, "sql-user", "", "filter statement statistics by user name")
	c.Flags().StringVar(&o.By, "by", "time", "order: time (total), mean, calls, io (blocks read), temp (temp blocks written)")
	return c
}

func newProgress(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "progress",
		Short: "How far running VACUUM, CREATE INDEX, CLUSTER / VACUUM FULL and CHECKPOINT have got",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Progress(info, probe.ProgressList(ctx, x), probe.ProgressCheckpoint(ctx, x))
			})
		},
	}
}

func newCheckpoint(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "checkpoint",
		Short: "The last checkpoint, timed vs requested checkpoints, who writes dirty buffers, and the settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Checkpoint(info, probe.CheckpointStats(ctx, x), probe.CheckpointLast(ctx, x), probe.CheckpointSettings(ctx, x))
			})
		},
	}
}

func newWAL(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "wal",
		Short: "Where WAL is, how much sys_wal holds, and what keeps it: settings, slots, archiving",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.WAL(info, probe.WALPosition(ctx, x), probe.SpaceWAL(ctx, x), probe.SlotList(ctx, x), probe.ArchiveReady(ctx, x))
			})
		},
	}
}

func newSeq(g *globalFlags, stdout io.Writer) *cobra.Command {
	var o scenario.SeqOptions
	c := &cobra.Command{
		Use:   "seq",
		Short: "Sequences of this database by how much of their range is used; FAIL when one is exhausted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Seq(info, probe.SeqList(ctx, x), o)
			})
		},
	}
	limitFlagN(c, &o.Limit, 20)
	return c
}

func newLicense(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "license",
		Short: "Days the license has left and what it says; WARN within 30 days, FAIL once expired (the next start fails)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.License(info, probe.LicenseInfo(ctx, x))
			})
		},
	}
}

func limitFlag(c *cobra.Command, limit *int) { limitFlagN(c, limit, 50) }

func limitFlagN(c *cobra.Command, limit *int, n int) {
	c.Flags().IntVar(limit, "limit", n, "max rows to show, 0 for all (findings still cover every row)")
}

func write(rep *report.Report, asJSON bool, stdout io.Writer, endpoint ...string) error {
	var err error
	if asJSON {
		err = rep.WriteJSON(stdout)
	} else {
		target := ""
		if len(endpoint) > 0 {
			target = endpoint[0]
		}
		switch rep.Command {
		case "sql.show":
			err = report.RenderSQLShow(stdout, rep)
		case "obj.summary":
			err = report.RenderObjSummary(stdout, rep)
		case "obj.tables":
			err = report.RenderObjTables(stdout, rep)
		case "obj.indexes":
			err = report.RenderObjIndexes(stdout, rep)
		case "ha.summary":
			err = report.RenderHASummary(rep, stdout)
		case "maint.summary":
			err = report.RenderMaintSummary(rep, stdout)
		case "inst.summary":
			err = report.RenderInstSummary(rep, stdout)
		default:
			err = rep.WriteTextAt(stdout, target)
		}
	}
	if err != nil {
		return &exitError{code: 3, err: err}
	}
	if code := report.ExitCode(rep.Verdict); code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// Identify metadata is an explicit allowlist; never print a connection config,
// DSN, query parameters or arbitrary result rows in debug output.
func writeIdentifyMetadata(w io.Writer, info facts.Context, endpoint string) {
	fmt.Fprintf(w, "debug: probe=identify version=%q full_version=%q server_version_num=%d database_mode=%q xid_bytes=%d role=%q endpoint=%q\n", info.Version, info.Caps.FullVersion, info.Caps.ServerVersionNum, info.Caps.DatabaseMode, info.Caps.XIDBytes, info.Role, endpoint)
}

func filterSQLRows(rows []facts.Statement, database, user string) []facts.Statement {
	if database == "" && user == "" {
		return rows
	}
	filtered := make([]facts.Statement, 0, len(rows))
	for _, row := range rows {
		if database != "" && (row.Datname == nil || *row.Datname != database) {
			continue
		}
		if user != "" && (row.Username == nil || *row.Username != user) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}
