//go:build darwin

package scan

import (
	"errors"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// The values of stat.go must be the values of macOS. Each line fails to compile when a value differs.
var (
	_ [0]struct{} = [sfDataless - unix.SF_DATALESS]struct{}{}
	_ [0]struct{} = [mntNoAtime - unix.MNT_NOATIME]struct{}{}
	_ [0]struct{} = [mntStrictAtime - unix.MNT_STRICTATIME]struct{}{}
)

// noNofollowAny is true after open with O_NOFOLLOW_ANY gave EINVAL (a macOS without the flag).
var noNofollowAny atomic.Bool

// openFolder opens a folder for the exact reader. It uses O_NOFOLLOW_ANY, so a symbolic link in any part of
// the path gives ELOOP. When the system does not have the flag (EINVAL), or a sandbox refuses the call
// (EPERM), it uses O_NOFOLLOW only, which refuses a link as the last part.
func openFolder(path string) (int, error) {
	flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	if !noNofollowAny.Load() {
		fd, err := unix.Open(path, flags|unix.O_NOFOLLOW_ANY, 0)
		switch {
		case err == nil:
			return fd, nil
		case errors.Is(err, unix.EINVAL):
			noNofollowAny.Store(true)
		case errors.Is(err, unix.EPERM):
		default:
			return -1, err
		}
	}
	return unix.Open(path, flags, 0)
}

// fstatInfo reads the folder of fd itself.
func fstatInfo(fd int) (statInfo, error) {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

// markMountRoot finds the mount point of a volume that has the device number of the folder above it. On macOS
// 11 and later the data volume (/System/Volumes/Data) is in one volume group with the system volume, and both
// give the same st_dev, so the device rule of isMountPoint does not see it (measured on macOS 26.7). For a
// folder with the device number of its parent, statfs tells the mount point of its volume: when that is the
// path itself, the folder is a mount point. statfs follows a link, so it is called for a real folder only, and a
// path with a link in it does not match.
func markMountRoot(s *statInfo, dir statInfo, path string) {
	if s.Mode&modeType != modeDir || s.Dev != dir.Dev {
		return
	}
	var sf unix.Statfs_t
	if err := unix.Statfs(path, &sf); err != nil {
		return
	}
	if unix.ByteSliceToString(sf.Mntonname[:]) == path {
		s.MountRoot, s.MountRootKnown = true, true
	}
}

// lstatAt reads one name in the folder of dirfd without following a link. The call goes through the
// descriptor of the folder, so it never uses a path through an online-only folder.
func lstatAt(dirfd int, name string, _ bool) (statInfo, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

// statPath reads one path. When follow is false, it does not follow a link as the last part.
func statPath(path string, follow bool) (statInfo, error) {
	var st unix.Stat_t
	var err error
	if follow {
		err = unix.Stat(path, &st)
	} else {
		err = unix.Lstat(path, &st)
	}
	if err != nil {
		return statInfo{}, err
	}
	return infoOfStat(&st), nil
}

// infoOfStat converts the stat data of macOS. A birth time of 0 means that the file system has none.
func infoOfStat(st *unix.Stat_t) statInfo {
	return statInfo{
		Mode:     uint32(st.Mode),
		Dev:      uint64(uint32(st.Dev)),
		Ino:      st.Ino,
		Nlink:    uint64(st.Nlink),
		Size:     st.Size,
		Blocks:   st.Blocks,
		Mtime:    time.Unix(st.Mtim.Unix()),
		Atime:    time.Unix(st.Atim.Unix()),
		Ctime:    time.Unix(st.Ctim.Unix()),
		Btime:    time.Unix(st.Btim.Unix()),
		HasBtime: st.Btim.Sec != 0 || st.Btim.Nsec != 0,
		Flags:    st.Flags,
	}
}
