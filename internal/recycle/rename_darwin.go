//go:build darwin

package recycle

import (
	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// renameNoReplace renames an entry. It never replaces an entry that exists (RENAME_EXCL) and never copies: a
// rename to another file system fails.
func renameNoReplace(src, dst string) error {
	return unix.RenamexNp(env.Long(src), env.Long(dst), unix.RENAME_EXCL)
}

// utimeOmit is UTIME_OMIT of <sys/stat.h> of macOS: the time is not changed.
const utimeOmit = -2
