//go:build linux

package scan

import (
	"os"
	"time"

	"ravager/internal/env"
)

var atimes atimeCache

// volumeAtime tells if the access time of the volume of the folder is a sign of use. It reads the mount
// options of /proc/self/mountinfo one time for each device number. When the file cannot be read, the answer is
// false.
func volumeAtime(_ int, dir statInfo, path string) bool {
	return atimes.get(dir.Dev, func() bool {
		b, err := os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return false
		}
		return atimeUsableLinux(env.ParseMountInfo(string(b)), path)
	})
}

// extraAccess gives no time on Linux: Linux has no other record of the last use.
func extraAccess(string, string, statInfo) time.Time { return time.Time{} }
