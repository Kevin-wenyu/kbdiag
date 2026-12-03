package probe

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"syscall"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// pathError names the path, as os.PathError would, so the reason says what
// could not be read.
type pathError struct {
	path string
	err  error
}

func (e *pathError) Error() string { return "statfs " + e.path + ": " + e.err.Error() }

func (e *pathError) Unwrap() error { return e.err }

func isPermissionErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, fs.ErrPermission) ||
		errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) ||
		strings.Contains(strings.ToLower(err.Error()), "permission denied")
}

func isContextErr(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func classifyLocalIOErr(err error) (facts.Status, string) {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return facts.StatusSkipped, "timeout: local filesystem I/O timed out"
	case errors.Is(err, context.Canceled):
		return facts.StatusSkipped, "canceled: local filesystem I/O canceled"
	case isPermissionErr(err):
		return facts.StatusSkipped, facts.ReasonInsufficientPrivilege + ": " + err.Error()
	default:
		return facts.StatusError, err.Error()
	}
}

func runLocalIO[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	if ctx == nil {
		return fn()
	}
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	type result struct {
		val T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := fn()
		ch <- result{val: v, err: err}
	}()
	select {
	case r := <-ch:
		return r.val, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
