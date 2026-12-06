// Package conn opens the single read-only diagnostic connection and
// identifies the instance behind it.
package conn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type Config struct {
	Host         string // empty or an absolute path: Unix socket directory
	Port         int
	User         string
	DBName       string
	Password     string
	PasswordSet  bool
	SSLMode      string
	QueryTimeout time.Duration
}

const defaultSocketDir = "/tmp"

// Local reports whether the connection goes through a Unix socket.
func (c Config) Local() bool {
	return c.Host == "" || strings.HasPrefix(c.Host, "/")
}

// Loopback reports whether a TCP connection names this machine. It may still
// reach another one through a forwarded port, so it alone does not make the
// connection local.
func (c Config) Loopback() bool {
	switch strings.ToLower(c.Host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// Endpoint identifies the transport target without including credentials.
func (c Config) Endpoint() string {
	host := c.Host
	if host == "" {
		host = defaultSocketDir
	}
	if c.Local() {
		return fmt.Sprintf("%s/.s.KINGBASE.%d", strings.TrimRight(host, "/"), c.Port)
	}
	return net.JoinHostPort(host, fmt.Sprint(c.Port))
}

func (c Config) dsn() string {
	host := c.Host
	if host == "" {
		host = defaultSocketDir
	}
	kv := [][2]string{{"host", host}, {"port", fmt.Sprint(c.Port)}, {"user", c.User}, {"dbname", c.DBName}}
	if c.SSLMode != "" {
		kv = append(kv, [2]string{"sslmode", c.SSLMode})
	}
	parts := make([]string, len(kv))
	for i, p := range kv {
		parts[i] = p[0] + "=" + quote(p[1])
	}
	return strings.Join(parts, " ")
}

func quote(v string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
}

// Open connects read-only with lock and statement timeouts. The password,
// if any, comes from Config, PGPASSWORD or ~/.pgpass (handled by pgx).
func Open(ctx context.Context, c Config) (*pgx.Conn, error) {
	cc, err := connConfig(c)
	if err != nil {
		return nil, err
	}
	x, err := pgx.ConnectConfig(ctx, cc)
	if err != nil {
		return nil, &openError{msg: kingbaseSocket(err.Error()), err: err}
	}
	return x, nil
}

// openError shows the socket as .s.KINGBASE and keeps the server's error
// underneath, so callers can still tell what failed.
type openError struct {
	msg string
	err error
}

func (e *openError) Error() string { return e.msg }
func (e *openError) Unwrap() error { return e.err }

// MissingDatabase reports a connection refused because the database does
// not exist (SQLSTATE 3D000).
func MissingDatabase(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "3D000"
}

// ServerError says the server answered with an error (it is reachable),
// as opposed to a network failure.
func ServerError(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe)
}

// ValidateConfig parses the connection DSN and PG*/TLS environment without connecting.
func ValidateConfig(c Config) error {
	_, err := connConfig(c)
	return err
}

func connConfig(c Config) (*pgx.ConnConfig, error) {
	cc, err := pgx.ParseConfig(c.dsn())
	if err != nil {
		return nil, err
	}
	if c.PasswordSet || c.Password != "" {
		cc.Password = c.Password
	}
	cc.ConnectTimeout = 5 * time.Second
	// target_session_attrs=read-write checks SHOW transaction_read_only, which
	// conflicts with the read-only startup setting this diagnostic requires.
	cc.ValidateConnect = nil
	// Drop any PGOPTIONS inherited from the environment so a hostile caller
	// cannot override default_transaction_read_only or timeouts at startup.
	delete(cc.RuntimeParams, "options")
	cc.RuntimeParams["application_name"] = "kbdiag"
	cc.RuntimeParams["default_transaction_read_only"] = "on"
	cc.RuntimeParams["lock_timeout"] = "500ms"
	cc.RuntimeParams["statement_timeout"] = fmt.Sprint(timeoutMillis(c.QueryTimeout))
	// KES names its socket .s.KINGBASE.<port>; pgx only knows .s.PGSQL.<port>.
	cc.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if network == "unix" {
			addr = kingbaseSocket(addr)
		}
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}
	return cc, nil
}

func kingbaseSocket(s string) string {
	return strings.ReplaceAll(s, ".s.PGSQL.", ".s.KINGBASE.")
}

// Identify reads the report context and server capabilities in one round-trip.
// role is only the recovery role.
func Identify(ctx context.Context, x *pgx.Conn, c Config) (facts.Context, error) {
	const identifySQL = `
select version(),
       sys_is_in_recovery(),
       current_user::text,
       current_database()::text,
       current_setting('server_version_num')::int,
       coalesce(current_setting('database_mode', true), ''),
       coalesce((select typlen::int from sys_type where typname = 'xid' limit 1), 4),
       exists(select 1 from sys_attribute where attrelid = 'sys_locks'::regclass and attname = 'waitstart' and not attisdropped),
       exists(select 1 from sys_attribute where attrelid = 'sys_stat_activity'::regclass and attname = 'queryid' and not attisdropped)`
	var version, user, db, dbMode string
	var standby, hasLockWaitStart, hasActivityQueryID bool
	var serverVersionNum, xidBytes int
	err := x.QueryRow(ctx, identifySQL).Scan(
		&version, &standby, &user, &db,
		&serverVersionNum, &dbMode, &xidBytes,
		&hasLockWaitStart, &hasActivityQueryID,
	)
	if err != nil {
		return facts.Context{}, err
	}
	out := facts.Context{
		Version:     shortVersion(version),
		Role:        "primary",
		Location:    "remote",
		User:        user,
		Database:    db,
		Endpoint:    c.Endpoint(),
		Host:        c.Host,
		Port:        c.Port,
		SSLMode:     c.SSLMode,
		CollectedAt: time.Now(),
		Caps: facts.Capabilities{
			FullVersion:        version,
			ServerVersionNum:   serverVersionNum,
			DatabaseMode:       dbMode,
			XIDBytes:           xidBytes,
			HasLockWaitStart:   hasLockWaitStart,
			HasActivityQueryID: hasActivityQueryID,
		},
	}
	if standby {
		out.Role = "standby"
	}
	if c.Local() {
		out.Location = "local"
	}
	return out, nil
}

// shortVersion keeps "KingbaseES V008R006C009B0014" from the full version()
// text ("... on x86_64-pc-linux-gnu, compiled by ...").
func shortVersion(v string) string {
	f := strings.Fields(v)
	if len(f) < 2 {
		return v
	}
	return f[0] + " " + f[1]
}

// timeoutMillis rounds up, so a positive sub-millisecond timeout does not
// become statement_timeout=0, which means no timeout.
func timeoutMillis(d time.Duration) int64 {
	return int64((d + time.Millisecond - 1) / time.Millisecond)
}
