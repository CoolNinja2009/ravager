//go:build linux

package trash

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// statOf converts the stat data of Linux.
func statOf(st *unix.Stat_t) Stat {
	return Stat{Dev: st.Dev, Ino: st.Ino, Uid: st.Uid, Mode: st.Mode}
}

// Mount gives the mount of /proc/self/mountinfo that holds the path (MountFor). The Trash checks the device
// number of the mount point.
func (realFS) Mount(path string) (MountInfo, error) {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return MountInfo{}, err
	}
	m, ok := MountFor(env.ParseMountInfo(string(b)), path)
	if !ok {
		return MountInfo{}, fmt.Errorf("no mount holds %s", path)
	}
	return MountInfo{Point: m.Point, Local: LocalType(m.FSType), Type: m.FSType}, nil
}
