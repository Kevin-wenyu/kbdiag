// Package probe collects facts: one probe_id, one SQL (inst.disk, a statfs,
// is the one exception). It makes no judgment; its correctness is only
// provable on a real KES (L3).
package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

type debugKey struct{}

// WithDebug attaches a writer to ctx so probe SQL templates, timings, row
// counts, and status codes are logged to stderr without printing query
// parameters or sensitive error details.
func WithDebug(ctx context.Context, w io.Writer) context.Context {
	if w == nil {
		return ctx
	}
	return context.WithValue(ctx, debugKey{}, w)
}

func debugWriter(ctx context.Context) io.Writer {
	w, _ := ctx.Value(debugKey{}).(io.Writer)
	return w
}

func logDebug(ctx context.Context, sql string, rows int, elapsed time.Duration, st facts.Status, err error) {
	w := debugWriter(ctx)
	if w == nil {
		return
	}
	code := ""
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		code = " sqlstate=" + pe.Code
	} else if errors.Is(err, context.DeadlineExceeded) {
		code = " reason=deadline_exceeded"
	} else if errors.Is(err, context.Canceled) {
		code = " reason=canceled"
	}
	compact := strings.Join(strings.Fields(sql), " ")
	fmt.Fprintf(w, "debug: status=%s rows=%d elapsed=%dms%s sql=%s\n", st, rows, elapsed.Milliseconds(), code, compact)
}

// collect runs one probe SQL and scans every row; a failure becomes the
// probe status, never an empty ok.
func collect[T any](ctx context.Context, x *pgx.Conn, sql string, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	return collectArgs(ctx, x, sql, nil, scan)
}

// collectArgs is collect with query parameters.
func collectArgs[T any](ctx context.Context, x *pgx.Conn, sql string, args []any, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	start := time.Now()
	rows, err := x.Query(ctx, sql, args...)
	if err != nil {
		st, reason := classify(err)
		logDebug(ctx, sql, 0, time.Since(start), st, err)
		return st, reason, nil
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		st, reason := classify(err)
		logDebug(ctx, sql, 0, time.Since(start), st, err)
		return st, reason, nil
	}
	logDebug(ctx, sql, len(out), time.Since(start), facts.StatusOK, nil)
	return facts.StatusOK, "", out
}

// parseXID parses an xid/mxid returned as text (works uniformly for both 4-byte
// V8R6 xid and 8-byte V9 xid without relying on pgx's 32-bit OID decoder).
func parseXID(s string) (uint64, error) {
	return strconv.ParseUint(strings.TrimSpace(s), 10, 64)
}

// parseXIDPtr parses a nullable xid/mxid text value.
func parseXIDPtr(s *string) (*uint64, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	v, err := parseXID(*s)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// trackActivities checks our own track_activities: with it off, KES no
// longer records state, wait events and SQL, so probes that read them are
// skipped instead of returning rows that look idle.
func trackActivities(ctx context.Context, x *pgx.Conn) (facts.Status, string) {
	var track string
	if err := x.QueryRow(ctx, "select current_setting('track_activities')").Scan(&track); err != nil {
		return classify(err)
	}
	if track != "on" {
		return facts.StatusSkipped, "track_activities=" + track + ": session states and SQL are not recorded"
	}
	return facts.StatusOK, ""
}

// classify maps a query error to a probe status (PRD §5): timeouts,
// cancellations and missing privileges are skipped, anything else is an error
// with its code.
func classify(err error) (facts.Status, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return facts.StatusSkipped, "timeout: command deadline exceeded"
	}
	if errors.Is(err, context.Canceled) {
		return facts.StatusSkipped, "canceled: interrupted by signal"
	}
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return facts.StatusError, err.Error()
	}
	reason := fmt.Sprintf("%s: %s", pe.Code, pe.Message)
	switch pe.Code {
	case "57014", "55P03": // statement_timeout, lock_timeout
		return facts.StatusSkipped, "timeout " + reason
	case "42501":
		return facts.StatusSkipped, "insufficient_privilege " + reason
	}
	return facts.StatusError, reason
}
