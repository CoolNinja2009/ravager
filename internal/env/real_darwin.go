//go:build darwin

package env

import (
	"strings"

	"golang.org/x/sys/unix"
)

// realLayout computes the layout of macOS, and resolves the symbolic links of each folder one time (for
// example /tmp is /private/tmp).
func realLayout() Layout {
	return resolveLinks(LayoutFor(Darwin, Inputs{Getenv: resolvedHomeGetenv}))
}

// realFixedDrives lists the local volumes below /Volumes that are not read-only.
func realFixedDrives(_ Layout) []string {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || n <= 0 {
		return nil
	}
	buf := make([]unix.Statfs_t, n)
	n, err = unix.Getfsstat(buf, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range buf[:n] {
		if s.Flags&unix.MNT_LOCAL == 0 || s.Flags&unix.MNT_RDONLY != 0 {
			continue
		}
		p := unix.ByteSliceToString(s.Mntonname[:])
		if strings.HasPrefix(p, "/Volumes/") {
			out = append(out, p)
		}
	}
	return out
}
