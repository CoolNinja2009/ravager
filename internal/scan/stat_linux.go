//go:build linux

package scan

import (
	"errors"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// The flags and the mask of each statx call. AT_NO_AUTOMOUNT: a read of an automount point does not mount it.
const (
	statxFlags = unix.AT_SYMLINK_NOFOLLOW | unix.AT_NO_AUTOMOUNT | unix.AT_STATX_SYNC_AS_STAT
	statxMask  = unix.STATX_BASIC_STATS | unix.STATX_BTIME | unix.STATX_MNT_ID
)

// noStatx is true after statx gave ENOSYS (a kernel before 4.11). Then the reader uses fstatat.
var noStatx atomic.Bool

// noOpenat2 is true after openat2 gave ENOSYS (a kernel before 5.6). Then the reader uses open with O_NOFOLLOW.
var noOpenat2 atomic.Bool

// openFolder opens a folder for the exact reader. It uses openat2 with RESOLVE_NO_SYMLINKS, so a symbolic
// link in any part of the path gives ELOOP. When the kernel does not have openat2 (ENOSYS), or the kernel or a
// sandbox refuses the call (EINVAL, E2BIG, EPERM), it uses open with O_NOFOLLOW, which refuses a link as the
// last part only.
func openFolder(path string) (int, error) {
	flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	if !noOpenat2.Load() {
		fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{Flags: uint64(flags), Resolve: unix.RESOLVE_NO_SYMLINKS})
		switch {
		case err == nil:
			return fd, nil
		case errors.Is(err, unix.ENOSYS):
			noOpenat2.Store(true)
		case errors.Is(err, unix.EINVAL), errors.Is(err, unix.E2BIG), errors.Is(err, unix.EPERM):
		default:
			return -1, err
		}
	}
	return unix.Open(path, flags, 0)
}

// fstatInfo reads the folder of fd itself. With statx it also gets the mount ID.
func fstatInfo(fd int) (statInfo, error) {
	if !noStatx.Load() {
		var x unix.Statx_t
		err := unix.Statx(fd, "", unix.AT_EMPTY_PATH|unix.AT_STATX_SYNC_AS_STAT, statxMask, &x)
		if err == nil {
			return infoOfStatx(&x), nil
		}
		if !errors.Is(err, unix.ENOSYS) {
			return statInfo{}, err
		}
		noStatx.Store(true)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

// markMountRoot does nothing on Linux: statx gives STATX_ATTR_MOUNT_ROOT for each entry.
func markMountRoot(*statInfo, statInfo, string) {}

// lstatAt reads one name in the folder of dirfd without following a link. Both readers use statx: it gives the
// creation time, the mount root bit and the mount ID (isMountPoint needs the bit, so a file of overlayfs with
// another device number is not a mount point). On a kernel without statx it uses fstatat.
func lstatAt(dirfd int, name string, _ bool) (statInfo, error) {
	if !noStatx.Load() {
		var x unix.Statx_t
		err := unix.Statx(dirfd, name, statxFlags, statxMask, &x)
		if err == nil {
			return infoOfStatx(&x), nil
		}
		if !errors.Is(err, unix.ENOSYS) {
			return statInfo{}, err
		}
		noStatx.Store(true)
	}
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW|unix.AT_NO_AUTOMOUNT); err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

// statPath reads one path. When follow is false, it does not follow a link as the last part.
func statPath(path string, follow bool) (statInfo, error) {
	flags := statxFlags
	if follow {
		flags &^= unix.AT_SYMLINK_NOFOLLOW
	}
	if !noStatx.Load() {
		var x unix.Statx_t
		err := unix.Statx(unix.AT_FDCWD, path, flags, statxMask, &x)
		if err == nil {
			return infoOfStatx(&x), nil
		}
		if !errors.Is(err, unix.ENOSYS) {
			return statInfo{}, err
		}
		noStatx.Store(true)
	}
	var st unix.Stat_t
	if err := unix.Fstatat(unix.AT_FDCWD, path, &st, flags&^unix.AT_STATX_SYNC_AS_STAT); err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

func infoOfStatx(x *unix.Statx_t) statInfo {
	return statInfo{
		Mode:           uint32(x.Mode),
		Dev:            unix.Mkdev(x.Dev_major, x.Dev_minor),
		Ino:            x.Ino,
		Nlink:          uint64(x.Nlink),
		Size:           int64(x.Size),
		Blocks:         int64(x.Blocks),
		Mtime:          time.Unix(x.Mtime.Sec, int64(x.Mtime.Nsec)),
		Atime:          time.Unix(x.Atime.Sec, int64(x.Atime.Nsec)),
		Ctime:          time.Unix(x.Ctime.Sec, int64(x.Ctime.Nsec)),
		Btime:          time.Unix(x.Btime.Sec, int64(x.Btime.Nsec)),
		HasBtime:       x.Mask&unix.STATX_BTIME != 0,
		MountRootKnown: x.Attributes_mask&unix.STATX_ATTR_MOUNT_ROOT != 0,
		MountRoot:      x.Attributes&unix.STATX_ATTR_MOUNT_ROOT != 0,
		AutoMount:      x.Attributes&unix.STATX_ATTR_AUTOMOUNT != 0,
		MntID:          x.Mnt_id,
		HasMntID:       x.Mask&unix.STATX_MNT_ID != 0,
	}
}

func infoOfStat(st *unix.Stat_t) statInfo {
	return statInfo{
		Mode:   st.Mode,
		Dev:    st.Dev,
		Ino:    st.Ino,
		Nlink:  uint64(st.Nlink),
		Size:   st.Size,
		Blocks: st.Blocks,
		Mtime:  time.Unix(st.Mtim.Unix()),
		Atime:  time.Unix(st.Atim.Unix()),
		Ctime:  time.Unix(st.Ctim.Unix()),
	}
}
