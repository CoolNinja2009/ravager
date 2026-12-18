//go:build !windows

package fixture

import "os"

// allocOf gives the logical size and no file ID on other systems.
func allocOf(path string) (alloc int64, id uint64, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	return fi.Size(), 0, nil
}
