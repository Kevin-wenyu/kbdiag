// Command kbdiag diagnoses a KingbaseES instance from the command line.
// This file only parses flags and wires packages together.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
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
	cfg              conn.Config
	portExplicit     bool
	json             bool
	totalTimeout     time.Duration
	debug            bool
	password         bool
	passwordPrompted bool
	stderr           io.Writer
	cancel           context.CancelFunc
}

func newRoot(stdout, stderr io.Writer) (*cobra.Command, func()) {
	g := &globalFlags{stderr: stderr}
	root := &cobra.Command{
		Use:           "kbdiag",
		Short:         "Diagnose a KingbaseES instance from the command line",
		Long:          "Connection settings use explicit flags first, then KINGBASE_* environment variables, then their PG* aliases, then defaults.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		// statement_timeout=0 would mean no timeout at all.
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			base := cmd.Context()
			if base == nil {
				base = context.Background()
			}
			flags := cmd.Root().PersistentFlags()
			_, kingbase := os.LookupEnv("KINGBASE_PORT")
			_, pg := os.LookupEnv("PGPORT")
			g.portExplicit = flags.Changed("port") || kingbase || pg
			if err := applyConnectionEnvironment(&g.cfg, flags.Changed); err != nil {
				return err
			}
			if g.cfg.QueryTimeout <= 0 {
				return fmt.Errorf("--timeout must be positive, got %v", g.cfg.QueryTimeout)
			}
			if g.totalTimeout <= 0 {
				return fmt.Errorf("--total-timeout must be positive, got %v", g.totalTimeout)
			}
			if err := validateCommandFlags(cmd, cmd.Flags().Args(), g); err != nil {
				return err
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
	pf.Bool("help", false, "help for kbdiag")
	pf.StringVarP(&g.cfg.Host, "host", "h", "", "server host, or socket directory (default /tmp)")
	pf.IntVarP(&g.cfg.Port, "port", "p", 54321, "server port")
	pf.StringVarP(&g.cfg.User, "user", "U", "system", "database user (KINGBASE_* environment overrides PG*; password from -W, KINGBASE_PASSWORD, PGPASSWORD or ~/.pgpass)")
	pf.StringVarP(&g.cfg.DBName, "dbname", "d", "test", "database to connect to")
	pf.BoolVarP(&g.password, "password", "W", false, "prompt for a password without echo")
	pf.StringVar(&g.cfg.SSLMode, "sslmode", "", "SSL mode (PGSSLMODE environment; default prefer)")
	pf.DurationVar(&g.cfg.QueryTimeout, "timeout", 10*time.Second, "statement timeout for each query")
	pf.DurationVar(&g.totalTimeout, "total-timeout", 30*time.Second, "overall deadline for the whole command")
	pf.BoolVar(&g.json, "json", false, "print the report as JSON")
	pf.BoolVar(&g.debug, "debug", false, "log probe SQL templates, timings and row counts to stderr")
	root.SetVersionTemplate("{{with .Name}}{{printf \"%s \" .}}{{end}}{{printf \"version %s\" .Version}}\nAuthor: Kevin (https://github.com/Kevin-wenyu/kbdiag)\n")
	addCommandTree(root, g, stdout, stderr)
	return root, func() {
		if g.cancel != nil {
			g.cancel()
		}
	}
}

// ensurePassword prompts once right before connecting so every subcommand's
// flag/argument validation rejects invalid invocations with 64 before -W.
func ensurePassword(ctx context.Context, g *globalFlags) error {
	if !g.password || g.passwordPrompted {
		return nil
	}
	password, err := promptPasswordFn(ctx, os.Stdin, g.stderr)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return &exitError{code: report.ExitCode(rule.VerdictUNKNOWN), err: err}
		}
		return err
	}
	g.cfg.Password = password
	g.cfg.PasswordSet = true
	g.passwordPrompted = true
	return nil
}

// diagnose opens the connection, identifies the instance and hands both to
// build. A failed identify is exit 3: we reached the server but cannot say
// what it is, which is not "unavailable".
func diagnose(ctx context.Context, g *globalFlags, stdout io.Writer, build func(*pgx.Conn, facts.Context) *report.Report) error {
	if err := ensurePassword(ctx, g); err != nil {
		return err
	}
	x, err := conn.Open(ctx, g.cfg)
	if err != nil {
		return &exitError{code: report.ExitUnavailable, err: g.connectionError(ctx, err)}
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
				rep, found := scenario.Session(info, probe.SessionActivity(ctx, x, info), probe.LockList(ctx, x, info, o.PID), o)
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
	var rawXID, rawGID string
	c := &cobra.Command{
		Use:   "txn",
		Short: "List open transactions and prepared (2PC) ones, or drill down by --xid/--gid",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kind, xid, gid, err := rule.ParseTxnDrillFlags(cmd.Flags().Changed("xid"), rawXID, cmd.Flags().Changed("gid"), rawGID)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				a := probe.SessionActivity(ctx, x, info)
				p := probe.TxnPrepared(ctx, x, info)
				slots := probe.SlotList(ctx, x)
				if kind != "" {
					l := probe.LockList(ctx, x, info)
					return scenario.TxnTarget(info, a, p, l, scenario.TxnTargetOptions{
						Kind:       kind,
						XID:        xid,
						GID:        gid,
						Thresholds: o.Thresholds,
						Slots:      &slots,
					})
				}
				opts := o
				opts.Slots = &slots
				feedback := probe.TxnFeedback(ctx, x)
				opts.Feedback = &feedback
				return scenario.Txn(info, a, p, opts)
			})
		},
	}
	limitFlag(c, &o.Limit)
	f := c.Flags()
	f.StringVar(&rawXID, "xid", "", "drill down into a transaction or horizon reference by positive uint64 XID")
	f.StringVar(&rawGID, "gid", "", "drill down into one prepared (2PC) transaction by exact GID")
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
				downstreams := probe.ReplDownstreams(ctx, x)
				upstream := probe.InstUpstream(ctx, x, info)
				disk := probe.SpaceDiskContext(ctx, i, facts.SpaceTablespaces{Status: facts.StatusNotApplicable}, g.cfg.Local(), g.cfg.Loopback())
				license := probe.LicenseInfo(ctx, x)
				replay := probe.ReplReplay(ctx, x, info)
				waits := probe.WaitSummary(ctx, x)
				signals := scenario.StatusSignals{
					Disk:    disk,
					Lock:    probe.StatusLockWait(ctx, x, info, waits),
					Sync:    probe.ReplSync(ctx, x, info),
					Slots:   probe.SlotList(ctx, x),
					Archive: probe.ArchiveStatus(ctx, x),
				}
				databases := statusDatabases(ctx, x, g.cfg.QueryTimeout)
				return scenario.Status(info, i, databases, downstreams, upstream, signals, license, replay, waits)
			})
		},
	}
}

func statusDatabases(ctx context.Context, x *pgx.Conn, queryTimeout time.Duration) facts.InstDatabases {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= queryTimeout {
		return facts.InstDatabases{
			Status: facts.StatusSkipped,
			Reason: "insufficient total-time budget remains for database-size collection",
		}
	}
	if err := ctx.Err(); err != nil {
		return facts.InstDatabases{Status: facts.StatusSkipped, Reason: "total-time budget exhausted before database-size collection"}
	}
	return probe.InstDatabases(ctx, x)
}

var promptPasswordFn = promptPassword

func applyConnectionEnvironment(cfg *conn.Config, changed func(string) bool) error {
	// If both naming schemes are set, KINGBASE_* intentionally wins over PG*.
	if !changed("host") {
		if value := firstEnv("KINGBASE_HOST", "PGHOST"); value != "" {
			cfg.Host = value
		}
	}
	if !changed("port") {
		if value := firstEnv("KINGBASE_PORT", "PGPORT"); value != "" {
			port, err := strconv.Atoi(value)
			if err != nil || port < 1 || port > 65535 {
				return fmt.Errorf("invalid port in KINGBASE_PORT/PGPORT: %q", value)
			}
			cfg.Port = port
		}
	}
	if !changed("user") {
		if value := firstEnv("KINGBASE_USER", "PGUSER"); value != "" {
			cfg.User = value
		}
	}
	if !changed("dbname") {
		if value := firstEnv("KINGBASE_DATABASE", "PGDATABASE"); value != "" {
			cfg.DBName = value
		}
	}
	if !changed("sslmode") {
		cfg.SSLMode = firstEnv("PGSSLMODE")
	}
	cfg.Password = firstEnv("KINGBASE_PASSWORD", "PGPASSWORD")
	cfg.PasswordSet = cfg.Password != ""
	return nil
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok && value != "" {
			return value
		}
	}
	return ""
}

type sttyRunner func(stdin *os.File, args ...string) ([]byte, error)

func execStty(stdin *os.File, args ...string) ([]byte, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = stdin
	return cmd.Output()
}

func promptPassword(ctx context.Context, stdin *os.File, stderr io.Writer) (string, error) {
	return promptPasswordWithStty(ctx, stdin, stderr, execStty)
}

func promptPasswordWithStty(ctx context.Context, stdin *os.File, stderr io.Writer, runStty sttyRunner) (password string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	state, err := runStty(stdin, "-g")
	if err != nil {
		return "", errors.New("--password requires an interactive TTY; use KINGBASE_PASSWORD or PGPASSWORD otherwise")
	}
	savedState := strings.TrimSpace(string(state))
	if _, err := runStty(stdin, "-echo"); err != nil {
		return "", fmt.Errorf("disable terminal echo for password input: %w", err)
	}
	defer func() {
		if _, restoreErr := runStty(stdin, savedState); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore terminal settings after password input: %w", restoreErr))
		}
	}()

	fmt.Fprint(stderr, "Password: ")
	line, readErr := readCancelableLine(ctx, stdin)
	fmt.Fprintln(stderr)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		if errors.Is(readErr, context.Canceled) || errors.Is(readErr, context.DeadlineExceeded) {
			return "", readErr
		}
		return "", fmt.Errorf("read password: %w", readErr)
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
}

// readCancelableLine reads up to '\n' using short read deadlines when supported
// by Go's runtime poller so cancellation exits synchronously without stranding
// a blocked reader on stdin.
func readCancelableLine(ctx context.Context, stdin *os.File) (string, error) {
	if err := stdin.SetReadDeadline(time.Now().Add(25 * time.Millisecond)); err == nil {
		defer func() { _ = stdin.SetReadDeadline(time.Time{}) }()
		var buf strings.Builder
		var b [1]byte
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			_ = stdin.SetReadDeadline(time.Now().Add(25 * time.Millisecond))
			n, err := stdin.Read(b[:])
			if n > 0 {
				if b[0] == '\n' {
					buf.WriteByte('\n')
					return buf.String(), nil
				}
				buf.WriteByte(b[0])
			}
			if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}
			if errors.Is(err, io.EOF) {
				return buf.String(), io.EOF
			}
			return "", err
		}
	}
	return readLineFallback(ctx, stdin)
}

func readLineFallback(ctx context.Context, r *os.File) (string, error) {
	type readResult struct {
		line string
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		line, readErr := bufio.NewReader(r).ReadString('\n')
		ch <- readResult{line: line, err: readErr}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-ch:
		return res.line, res.err
	}
}

var defaultSocketDir = "/tmp"

func (g *globalFlags) connectionError(ctx context.Context, err error) error {
	if strings.Contains(strings.ToLower(err.Error()), "scram-sm3") {
		return fmt.Errorf("%w; this kbdiag version does not include the SCRAM-SM3 (national cryptography) protocol; use a local Unix socket with passwordless authentication or configure a trusted/compatible authentication path for the diagnostic account", err)
	}
	if g.portExplicit || g.cfg.Port != 54321 || (g.cfg.Host != "" && filepath.Clean(g.cfg.Host) != defaultSocketDir) ||
		ctx.Err() != nil || conn.ServerError(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, syscall.ETIMEDOUT) || errors.Is(err, os.ErrDeadlineExceeded) ||
		(!errors.Is(err, syscall.ECONNREFUSED) && !errors.Is(err, syscall.ENOENT)) {
		return err
	}
	ports := socketPorts(defaultSocketDir)
	if len(ports) == 0 {
		return err
	}
	const limit = 5
	var shown []string
	for _, p := range ports[:min(limit, len(ports))] {
		shown = append(shown, strconv.Itoa(p))
	}
	if len(ports) > limit {
		shown = append(shown, "...")
	}
	return fmt.Errorf("%w\nHint: local KES socket candidates (unverified): %s (specify -p <port>).", err, strings.Join(shown, ", "))
}

func socketPorts(dir string) []int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ports []int
	for _, entry := range entries {
		suffix, ok := strings.CutPrefix(entry.Name(), ".s.KINGBASE.")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(suffix, 10, 16)
		if err != nil || port == 0 || port == 54321 || strconv.FormatUint(port, 10) != suffix {
			continue
		}
		if info, err := os.Lstat(filepath.Join(dir, entry.Name())); err == nil && info.Mode()&os.ModeSocket != 0 {
			ports = append(ports, int(port))
		}
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

func newSlots(g *globalFlags, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "slots [name]",
		Short: "List replication slots or inspect one slot in detail; flag inactive or WAL-lost ones",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && args[0] == "" {
				return fmt.Errorf("slot name must not be empty")
			}
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				list := probe.SlotList(ctx, x)
				if len(args) == 1 {
					return scenario.SlotDetail(info, args[0], list, probe.SlotDetail(ctx, x, args[0]))
				}
				return scenario.Slots(info, list)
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
				disk := probe.SpaceDiskContext(ctx, probe.InstInfo(ctx, x), t, g.cfg.Local(), g.cfg.Loopback())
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
	var name string
	c := &cobra.Command{
		Use:   "params",
		Short: "Which parameters are not at their default and where they are set; flag changes waiting for a restart",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				return scenario.Params(info, probe.ParamsNamed(ctx, x, name))
			})
		},
	}
	c.Flags().StringVar(&name, "name", "", "Exact parameter name, including defaults (effective in this diagnostic session)")
	c.Args = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("name") && strings.TrimSpace(name) == "" {
			return fmt.Errorf("--name requires a parameter name")
		}
		return cobra.NoArgs(cmd, args)
	}
	return c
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
	var eventsLimit int
	c := &cobra.Command{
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
					rep := scenario.Cluster(info, n, e, probe.InstDownstreams(ctx, x), s)
					rep.SetClusterEventsLimit(eventsLimit)
					return rep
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
			if err := conn.ValidateConfig(cg.cfg); err != nil {
				return err
			}
			if err := ensurePassword(ctx, g); err != nil {
				return err
			}
			cg.cfg.Password, cg.cfg.PasswordSet, cg.passwordPrompted = g.cfg.Password, g.cfg.PasswordSet, g.passwordPrompted
			x, err := conn.Open(ctx, cg.cfg)
			switch {
			case err == nil:
				x.Close(ctx)
			case conn.MissingDatabase(err):
				return diagnose(ctx, g, stdout, build("", false))
			case conn.ServerError(err):
				return diagnose(ctx, g, stdout, build("cannot connect to database "+repmgrDB+": "+err.Error(), false))
			default:
				return &exitError{code: report.ExitUnavailable, err: cg.connectionError(ctx, err)}
			}
			return diagnose(ctx, &cg, stdout, build("", false))
		},
	}
	c.Flags().IntVar(&eventsLimit, "events-limit", 5, "maximum collected historical events to display (0 shows all collected events)")
	return c
}

func newTopObjects(g *globalFlags, stdout io.Writer) *cobra.Command {
	var o scenario.TopObjectsOptions
	var exact bool
	c := &cobra.Command{
		Use:   "top-objects",
		Short: "The largest tables (heap, indexes, TOAST) and indexes of this database (low-lock estimate by default; --exact sizes at most 50 estimated candidates per list)",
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
	var catalogOnly bool
	c := &cobra.Command{
		Use:   "table <name>",
		Short: "One table: size, rows, vacuum and analyze, freeze age, access, indexes (the name follows SQL rules: unquoted folds to lower case)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTableLookup(cmd.Context(), g, stdout, stderr, args[0], nil, catalogOnly)
		},
	}
	c.Flags().BoolVar(&catalogOnly, "catalog-only", false, "skip AccessShareLock size/indexdef probes and use catalog estimates")
	return c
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
			return diagnose(ctx, g, stdout, func(x *pgx.Conn, info facts.Context) *report.Report {
				top := probe.SQLTop(ctx, x, info)
				top.Rows = filterSQLRows(top.Rows, sqlDB, sqlUser)
				opts := o
				opts.SQLDB, opts.SQLUser = sqlDB, sqlUser
				return scenario.Top(info, top, opts)
			})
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
				rep := scenario.WAL(info, probe.WALPosition(ctx, x), probe.SpaceWAL(ctx, x), probe.SlotList(ctx, x), probe.ArchiveReady(ctx, x))
				if cmd.Name() == "retention" {
					rep.Command = "wal.retention"
				}
				return rep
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
		err = rep.WriteTextAt(stdout, target)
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
