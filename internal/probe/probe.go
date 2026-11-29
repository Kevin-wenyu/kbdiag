// Package probe collects facts: one probe_id, one SQL (inst.disk, a statfs,
// is the one exception). It makes no judgment; its correctness is only
// provable on a real KES (L3).
package probe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// WithDebug attaches a writer to ctx so probe_id, SQL variant, SQL hash,
// templates, timings, row counts, status codes, and remaining command budget
// are logged to stderr without printing query parameters, DSNs, result rows,
// or sensitive error details.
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

// SQLHash returns the first 12 hex chars of SHA-256 over the whitespace-normalized SQL.
func SQLHash(sql string) string {
	compact := strings.Join(strings.Fields(sql), " ")
	sum := sha256.Sum256([]byte(compact))
	return hex.EncodeToString(sum[:6])
}

// LogDebug writes one structured debug line to stderr if debug mode is enabled.
func LogDebug(ctx context.Context, probeID, variant, sql string, rows int, elapsed time.Duration, st facts.Status, err error) {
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
	rem := ""
	if dl, ok := ctx.Deadline(); ok {
		ms := time.Until(dl).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		rem = fmt.Sprintf(" rem=%dms", ms)
	}
	compact := strings.Join(strings.Fields(sql), " ")
	if probeID == "" {
		probeID = "query"
	}
	if variant == "" {
		variant = "default"
	}
	fmt.Fprintf(w, "debug: probe=%s variant=%s hash=%s status=%s rows=%d elapsed=%dms%s%s sql=%s\n",
		probeID, variant, SQLHash(sql), st, rows, elapsed.Milliseconds(), rem, code, compact)
}

// RecordDebug is the stable name for probe debug emission. It deliberately
// records metadata only; bindings, DSNs, result rows and raw error details
// are never written.
func RecordDebug(ctx context.Context, probeID, variant, sql string, rows int, elapsed time.Duration, st facts.Status, err error) {
	LogDebug(ctx, probeID, variant, sql, rows, elapsed, st, err)
}

// collect runs one probe SQL and scans every row; a failure becomes the
// probe status, never an empty ok.
func collect[T any](ctx context.Context, x *pgx.Conn, sql string, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	return collectArgsMeta(ctx, x, "", "", sql, nil, scan)
}

// collectArgs is collect with query parameters.
func collectArgs[T any](ctx context.Context, x *pgx.Conn, sql string, args []any, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	return collectArgsMeta(ctx, x, "", "", sql, args, scan)
}

// collectMeta runs one probe SQL with explicit probeID and variant metadata for --debug.
func collectMeta[T any](ctx context.Context, x *pgx.Conn, probeID, variant, sql string, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	return collectArgsMeta(ctx, x, probeID, variant, sql, nil, scan)
}

// collectArgsMeta runs one parameterized probe SQL with explicit probeID and variant metadata.
func collectArgsMeta[T any](ctx context.Context, x *pgx.Conn, probeID, variant, sql string, args []any, scan pgx.RowToFunc[T]) (facts.Status, string, []T) {
	start := time.Now()
	rows, err := x.Query(ctx, sql, args...)
	if err != nil {
		st, reason := classify(err)
		RecordDebug(ctx, probeID, variant, sql, 0, time.Since(start), st, err)
		return st, reason, nil
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		st, reason := classify(err)
		RecordDebug(ctx, probeID, variant, sql, 0, time.Since(start), st, err)
		return st, reason, nil
	}
	RecordDebug(ctx, probeID, variant, sql, len(out), time.Since(start), facts.StatusOK, nil)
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
	st, reason, out := collectMeta(ctx, x, facts.SessionActivityID, "track-activities", "select current_setting('track_activities')", func(r pgx.CollectableRow) (string, error) {
		var track string
		err := r.Scan(&track)
		return track, err
	})
	if st != facts.StatusOK {
		return st, reason
	}
	if len(out) != 1 {
		return facts.StatusError, "track_activities setting missing"
	}
	track := out[0]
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
