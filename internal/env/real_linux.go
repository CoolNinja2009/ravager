//go:build linux

package env

import (
	"os"
	"path/filepath"
	"strings"
)

// realLayout computes the layout of Linux. It reads user-dirs.dirs from the config folder, and resolves the
// symbolic links of each folder one time.
func realLayout() Layout {
	in := Inputs{Getenv: getenv}
	if cfg := LayoutFor(Linux, in).Folder(Config); cfg != "" {
		if b, err := os.ReadFile(filepath.Join(cfg, "user-dirs.dirs")); err == nil {
			in.UserDirs = string(b)
		}
	}
	return resolveLinks(LayoutFor(Linux, in))
}

// realFixedDrives lists the mount points of /proc/self/mountinfo whose source is a block device (/dev/...) and
// whose file system type is not squashfs.
func realFixedDrives() []string {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range ParseMountInfo(string(b)) {
		if !strings.HasPrefix(m.Source, "/dev/") || m.FSType == "squashfs" || seen[m.Point] {
			continue
		}
		seen[m.Point] = true
		out = append(out, m.Point)
	}
	return out
}
