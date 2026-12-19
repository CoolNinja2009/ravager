//go:build darwin

package trash

import (
	"golang.org/x/sys/unix"
)

// statOf converts the stat data of macOS. The device number is a signed 32-bit number.
func statOf(st *unix.Stat_t) Stat {
	return Stat{Dev: uint64(uint32(st.Dev)), Ino: st.Ino, Uid: st.Uid, Mode: uint32(st.Mode)}
}

// Mount gives the volume that holds the path, from statfs: the mount point (f_mntonname), MNT_LOCAL and the
// type. statfs follows a link: the Trash calls it only for an item that is not a link.
func (realFS) Mount(path string) (MountInfo, error) {
	var sf unix.Statfs_t
	if err := unix.Statfs(path, &sf); err != nil {
		return MountInfo{}, err
	}
	return MountInfo{Point: unix.ByteSliceToString(sf.Mntonname[:]), Local: sf.Flags&unix.MNT_LOCAL != 0,
		Type: unix.ByteSliceToString(sf.Fstypename[:])}, nil
}
