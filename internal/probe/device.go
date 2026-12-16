package probe

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// deviceOf names the device a directory lives on (st_dev, following
// symlinks), which tells filesystems apart; statfs's f_fsid is zero on some
// of them. Swapped out in tests.
var deviceOf = func(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprint(st.Dev), nil
	}
	return "", nil
}

// Use the process mount namespace, including bind mounts. FSID still
// determines which paths share capacity.
func mountPoints(r io.Reader) []string {
	var points []string
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) >= 5 {
			points = append(points, unescape.Replace(fields[4]))
		}
	}
	if s.Err() != nil {
		return nil
	}
	return points
}

func mountFor(path string, points []string) string {
	best := ""
	for _, m := range points {
		if len(m) > len(best) && (path == m || strings.HasPrefix(path, strings.TrimSuffix(m, "/")+"/")) {
			best = m
		}
	}
	return best
}

func localMounts(paths []facts.Mount) ([]string, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	points := mountPoints(file)
	result := make([]string, len(paths))
	for i, m := range paths {
		if path, err := filepath.EvalSymlinks(m.Path); err == nil {
			result[i] = mountFor(path, points)
		}
	}
	return result, nil
}
