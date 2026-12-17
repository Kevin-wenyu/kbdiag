package probe

import (
	"os"
	"syscall"
	"testing"
)

func TestTraverseOnlyMountID(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	var st syscall.Statfs_t
	if id := directoryMountID(dir, &st); id == "" || st.Blocks == 0 {
		t.Fatalf("mount ID=%q blocks=%d", id, st.Blocks)
	}
}
