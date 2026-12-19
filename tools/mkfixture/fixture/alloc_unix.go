//go:build darwin || linux

package fixture

import (
	"fmt"
	"os"
	"syscall"
)

// allocOf gives the allocated size and the inode number of one file on macOS and Linux. The allocated size is
// the number of blocks of 512 bytes (st_blocks) times 512, as the exact reader of the scanner reads it. It uses
// lstat, so it does not follow a link.
func allocOf(path string) (alloc int64, id uint64, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("fixture: no stat data for %s", path)
	}
	return int64(st.Blocks) * 512, uint64(st.Ino), nil
}
