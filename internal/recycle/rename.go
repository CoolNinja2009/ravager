package recycle

import (
	"errors"
	"io/fs"
	"os"

	"ravager/internal/env"
)

// RenameNoReplace renames src to dst with one rename on the same file system. It never replaces an entry that
// exists, never copies and never follows a link: a rename of a link renames the link. It is the only rename
// of the fold, of Unfold and of the Trash (package recycle/trash).
//
// On Windows it is MoveFileExW without MOVEFILE_REPLACE_EXISTING and MOVEFILE_COPY_ALLOWED. On Linux it is
// renameat2 with RENAME_NOREPLACE, on macOS renamex_np with RENAME_EXCL. When the file system does not have
// the flag (EINVAL, ENOTSUP, EOPNOTSUPP or ENOSYS), it reads dst without following a link, and only when dst
// does not exist it uses a plain rename. A rename to another file system fails (EXDEV): there is no copy.
func RenameNoReplace(src, dst string) error {
	return renameWithFallback(src, dst, renameNoReplace, noFlag, os.Lstat, os.Rename)
}

// renameWithFallback is RenameNoReplace with the calls as parameters, so a test on each host can run the
// fallback.
func renameWithFallback(src, dst string, noReplace func(src, dst string) error, noFlag func(error) bool,
	lstat func(string) (fs.FileInfo, error), plain func(src, dst string) error) error {
	err := noReplace(src, dst)
	if err == nil || !noFlag(err) {
		return err
	}
	_, lerr := lstat(env.Long(dst))
	switch {
	case lerr == nil:
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrExist}
	case !errors.Is(lerr, fs.ErrNotExist):
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: lerr}
	}
	return plain(env.Long(src), env.Long(dst))
}
