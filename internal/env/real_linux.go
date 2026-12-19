//go:build linux

package env

import (
	"os"
	"path/filepath"
)

// realLayout computes the layout of Linux. It reads user-dirs.dirs from the config folder, and resolves the
// symbolic links of each folder one time. The layout sees the real path of the home folder: on some systems
// /home is a link to /var/home.
func realLayout() Layout {
	in := Inputs{Getenv: resolvedHomeGetenv}
	if cfg := LayoutFor(Linux, in).Folder(Config); cfg != "" {
		if b, err := os.ReadFile(filepath.Join(cfg, "user-dirs.dirs")); err == nil {
			in.UserDirs = string(b)
		}
	}
	return resolveLinks(LayoutFor(Linux, in))
}

// realFixedDrives lists the mount points of /proc/self/mountinfo that FixedMountPoints chooses.
func realFixedDrives(l Layout) []string {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	return FixedMountPoints(ParseMountInfo(string(b)), l)
}
