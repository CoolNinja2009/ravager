package recycle

import (
	"fmt"
	"os"
)

// RenameNoReplace renames src to dst with one rename on the same file system. It never replaces an entry that
// exists, never copies and never follows a link: a rename of a link renames the link. It is the only rename
// of the fold, of Unfold and of the Trash (package recycle/trash).
//
// On Windows it is MoveFileExW without MOVEFILE_REPLACE_EXISTING and MOVEFILE_COPY_ALLOWED. On Linux it is
// renameat2 with RENAME_NOREPLACE, on macOS renamex_np with RENAME_EXCL. There is no fallback and no plain
// rename: a plain rename can replace an entry that another program makes in the time between a check and the
// rename. When the file system does not have the flag (EINVAL, ENOTSUP, EOPNOTSUPP or ENOSYS), the rename
// fails and the item stays where it is. A rename to another file system fails (EXDEV): there is no copy.
func RenameNoReplace(src, dst string) error {
	return renameChecked(src, dst, renameNoReplace, noFlag)
}

// renameChecked is RenameNoReplace with the calls as parameters, so a test on each host can run the rule. It
// makes one call of noReplace and no other call.
func renameChecked(src, dst string, noReplace func(src, dst string) error, noFlag func(error) bool) error {
	err := noReplace(src, dst)
	if err == nil || !noFlag(err) {
		return err
	}
	return &os.LinkError{Op: "rename", Old: src, New: dst,
		Err: fmt.Errorf("the file system cannot rename without a replace, so the item stays: %w", err)}
}
