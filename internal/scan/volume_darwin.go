//go:build darwin

package scan

import (
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

var atimes atimeCache

// volumeAtime tells if the access time of the volume of the folder is a sign of use. It reads the flags of the
// volume with fstatfs on the folder, one time for each device number. When the call fails, the answer is false.
func volumeAtime(fd int, dir statInfo, _ string) bool {
	return atimes.get(dir.Dev, func() bool {
		var sf unix.Statfs_t
		if err := unix.Fstatfs(fd, &sf); err != nil {
			return false
		}
		return atimeUsableMac(sf.Flags)
	})
}

// lastUsedAttr is the extended attribute where the Finder records the time that it opened a file.
const lastUsedAttr = "com.apple.lastuseddate#PS"

// extraAccess reads the extended attribute com.apple.lastuseddate#PS of a regular file. Lgetxattr does not
// open the file and does not follow a link as the last part (XATTR_NOFOLLOW). Its path goes through the same
// folders as the open of the folder, which is not online-only. The reader does not read the attribute of an
// online-only file, a link, a folder or a special file (needsLastUsed).
func extraAccess(dirPath, name string, s statInfo) time.Time {
	if !needsLastUsed(s) {
		return time.Time{}
	}
	var buf [32]byte
	n, err := unix.Lgetxattr(filepath.Join(dirPath, name), lastUsedAttr, buf[:])
	if err != nil || n < 0 || n > len(buf) {
		return time.Time{}
	}
	t, ok := parseLastUsed(buf[:n], time.Now())
	if !ok {
		return time.Time{}
	}
	return t
}
