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

type btrfsMount struct{ point, pool string }

func visibleMountID(info string) string {
	for _, line := range strings.Split(info, "\n") {
		if id, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			return strings.TrimSpace(id)
		}
	}
	return ""
}

// Use the process mount namespace, including bind mounts. FSID still
// determines which paths share capacity.
func mountPoints(r io.Reader) ([]string, map[string]btrfsMount) {
	pools := make(map[string]btrfsMount)
	var points []string
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) >= 5 {
			point := unescape.Replace(fields[4])
			points = append(points, point)
			// Linux assigns distinct st_dev values to Btrfs subvolumes sharing
			// capacity. Match their backing source from the same mount namespace.

			for i := 6; i+2 < len(fields); i++ {
				if fields[i] != "-" {
					continue
				}
				if fields[i+1] == "btrfs" && strings.HasPrefix(fields[i+2], "/dev/") {
					pools[fields[0]] = btrfsMount{point, "btrfs:" + unescape.Replace(fields[i+2])}
				}
				break
			}
		}
	}
	if s.Err() != nil {
		return nil, nil
	}
	return points, pools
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

func localMounts(paths []facts.Mount) ([]facts.Mount, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	points, pools := mountPoints(file)
	result := append([]facts.Mount(nil), paths...)
	for i, m := range paths {
		if m.Btrfs {
			// A longer matching pathname can be hidden by a later overmount.
			mount := pools[m.MountID]
			result[i].MountPoint, result[i].FSID = mount.point, mount.pool
		} else if path, err := filepath.EvalSymlinks(m.Path); err == nil {
			result[i].MountPoint = mountFor(path, points)
		}
	}
	return result, nil
}
