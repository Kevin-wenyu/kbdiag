// Command kbdiag-lab generates realistic KingbaseES workloads and deterministic
// incident faults on V8R6 and V9 clusters within strict VM resource guardrails.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
)

const (
	labPrefix   = "kbdiag_lab_"
	shopDB      = "kbdiag_lab_shop"
	crmDB       = "kbdiag_lab_crm"
	roleOrder   = "kbdiag_lab_order"
	roleSettle  = "kbdiag_lab_settle"
	roleBI      = "kbdiag_lab_bi"
	roleMon     = "kbdiag_lab_mon"
	rolePass    = "KbLab_T3st9"
	slotName    = "kbdiag_lab_standby_slot"
	gidShop     = "kbdiag_lab_2pc_shop"
	gidCRM      = "kbdiag_lab_2pc_crm"
	minAvailMiB = 512
	maxSlotWAL  = 2 << 30  // 2 GiB
	minFreeWAL  = 20 << 30 // 20 GiB
)

type connOpts struct {
	Host        string
	Port        int
	User        string
	Password    string
	StandbyHost string
	StandbyPort int
}

type scaleSpec struct {
	Merchants int
	Customers int
	Orders    int
	Items     int
	Ledger    int
	Audit     int
	CRMUsers  int
	CRMTicket int
}

func scalePreset(name string) (scaleSpec, error) {
	switch name {
	case "small":
		return scaleSpec{
			Merchants: 500, Customers: 20000, Orders: 150000, Items: 300000,
			Ledger: 50000, Audit: 20000, CRMUsers: 10000, CRMTicket: 20000,
		}, nil
	case "medium":
		return scaleSpec{
			Merchants: 2000, Customers: 100000, Orders: 750000, Items: 1500000,
			Ledger: 250000, Audit: 100000, CRMUsers: 50000, CRMTicket: 100000,
		}, nil
	default:
		return scaleSpec{}, fmt.Errorf("unknown --scale %q (want small or medium)", name)
	}
}

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := &connOpts{Host: "/tmp", Port: 54321, User: "system", StandbyPort: 54321}
	root := &cobra.Command{
		Use:          "kbdiag-lab",
		Short:        "Realistic KES V8/V9 workload and incident fault simulator",
		SilenceUsage: true,
	}
	pf := root.PersistentFlags()
	pf.Bool("help", false, "help for kbdiag-lab")
	pf.StringVarP(&opts.Host, "host", "h", "/tmp", "primary host or socket directory")
	pf.IntVarP(&opts.Port, "port", "p", 54321, "primary port")
	pf.StringVarP(&opts.User, "user", "U", "system", "administrative database user")
	pf.StringVar(&opts.Password, "password", "", "password (falls back to KINGBASE_PASSWORD / PGPASSWORD)")
	pf.StringVar(&opts.StandbyHost, "standby-host", "", "optional standby host or socket directory for standby conflict faults")
	pf.IntVar(&opts.StandbyPort, "standby-port", 54321, "standby port")

	root.AddCommand(newInitCmd(opts), newRunCmd(opts), newStatusCmd(opts), newCleanCmd(opts))
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "kbdiag-lab:", err)
		return 1
	}
	return 0
}

func (o *connOpts) resolvePassword(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if o.Password != "" {
		return o.Password
	}
	if v := os.Getenv("KINGBASE_PASSWORD"); v != "" {
		return v
	}
	return os.Getenv("PGPASSWORD")
}

func openRW(ctx context.Context, host string, port int, user, password, dbname, appName string) (*pgx.Conn, error) {
	if host == "" {
		host = "/tmp"
	}
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d", port)
	}
	kv := fmt.Sprintf("host=%s port=%d user=%s dbname=%s", quoteConnVal(host), port, quoteConnVal(user), quoteConnVal(dbname))
	cc, err := pgx.ParseConfig(kv)
	if err != nil {
		return nil, err
	}
	if password != "" {
		cc.Password = password
	}
	cc.ConnectTimeout = 5 * time.Second
	cc.ValidateConnect = nil
	cc.RuntimeParams["application_name"] = appName
	cc.DialFunc = func(dctx context.Context, network, addr string) (net.Conn, error) {
		if network == "unix" {
			addr = kingbaseSocketPath(addr)
		}
		var d net.Dialer
		return d.DialContext(dctx, network, addr)
	}
	return pgx.ConnectConfig(ctx, cc)
}

func quoteConnVal(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

func kingbaseSocketPath(s string) string {
	return strings.ReplaceAll(s, ".s.PGSQL.", ".s.KINGBASE.")
}

func quoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func isLabOwned(name string) bool {
	return strings.HasPrefix(name, labPrefix)
}

func parseMemAvailableMiB(procMeminfo string) (int64, error) {
	for _, line := range strings.Split(procMeminfo, "\n") {
		if !strings.HasPrefix(line, "MemAvailable:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, fmt.Errorf("malformed MemAvailable line %q", line)
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, err
		}
		return kb / 1024, nil
	}
	return 0, fmt.Errorf("MemAvailable not found")
}

func readMemAvailableMiB() (int64, error) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	return parseMemAvailableMiB(string(b))
}

func fsFreeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	target := path
	if _, err := os.Stat(target); err != nil {
		target = filepath.Dir(path)
	}
	if err := syscall.Statfs(target, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
