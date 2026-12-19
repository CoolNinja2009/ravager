//go:build linux

package recycle

import (
	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// renameNoReplace renames an entry. It never replaces an entry that exists (RENAME_NOREPLACE) and never
// copies: a rename to another file system fails.
func renameNoReplace(src, dst string) error {
	return unix.Renameat2(unix.AT_FDCWD, env.Long(src), unix.AT_FDCWD, env.Long(dst), unix.RENAME_NOREPLACE)
}

// utimeOmit is UTIME_OMIT of <linux/stat.h>: the time is not changed.
const utimeOmit = (1 << 30) - 2
