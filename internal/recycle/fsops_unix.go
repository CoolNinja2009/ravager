//go:build linux || darwin

package recycle

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// whyOfRename gives the why code of a failed rename.
func whyOfRename(err error) string {
	if errors.Is(err, unix.EBUSY) || errors.Is(err, unix.ETXTBSY) {
		return WhyInUse
	}
	return WhyMoveFailed
}

// noFlag tells if a rename failed because the file system does not have the flag that refuses to replace an
// entry (RENAME_NOREPLACE or RENAME_EXCL). On macOS ENOTSUP and EOPNOTSUPP are two values.
func noFlag(err error) bool {
	return errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) ||
		errors.Is(err, unix.ENOSYS)
}

// setDirTime sets the modification time of a folder. It does not follow a symbolic link, and it refuses an
// entry that is not a folder.
func setDirTime(path string, t time.Time) error {
	p := env.Long(path)
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a folder")
	}
	ts := []unix.Timespec{{Sec: 0, Nsec: utimeOmit}, unix.NsecToTimespec(t.UnixNano())}
	return unix.UtimesNanoAt(unix.AT_FDCWD, p, ts, unix.AT_SYMLINK_NOFOLLOW)
}
