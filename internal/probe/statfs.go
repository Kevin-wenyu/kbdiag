package probe

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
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
