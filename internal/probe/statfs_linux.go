package probe

import (
	"fmt"
	"os"
	"syscall"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// statfsOS counts blocks the way df does: in fragment size units.
func statfsOS(path string) (facts.Disk, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return facts.Disk{}, &pathError{path, err}
	}
	const btrfsSuperMagic = 0x9123683e
	var mountID string
	if uint32(st.Type) == btrfsSuperMagic {
		mountID = directoryMountID(path, &st)
	}
	unit := uint64(st.Frsize)
	if unit == 0 {
		unit = uint64(st.Bsize)
	}
	return facts.Disk{MountID: mountID, Btrfs: uint32(st.Type) == btrfsSuperMagic, TotalBytes: st.Blocks * unit, UsedBytes: (st.Blocks - st.Bfree) * unit, AvailBytes: st.Bavail * unit}, nil
}

// Bind capacity and mount identity to the same directory, even under overmounts.
func directoryMountID(path string, st *syscall.Statfs_t) string {
	// O_PATH needs no directory listing permission. Go syscall omits it on amd64.
	const oPath = 0x200000
	fd, err := syscall.Open(path, oPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return ""
	}
	defer syscall.Close(fd)
	var current syscall.Statfs_t
	if syscall.Fstatfs(fd, &current) != nil {
		return ""
	}
	*st = current
	info, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
	if err != nil {
		return ""
	}
	return visibleMountID(string(info))
}
