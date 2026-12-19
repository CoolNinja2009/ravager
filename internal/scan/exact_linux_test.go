//go:build linux

package scan

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// These tests need a real Linux system.

// TestProcIsAMountPoint: /proc is a mount point below "/" on each normal Linux system. The fast and the exact
// reader of "/" mark it, and a walk of "/" would not enter it.
func TestProcIsAMountPoint(t *testing.T) {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Skip("no /proc/self/mountinfo")
	}
	found := false
	for _, m := range env.ParseMountInfo(string(b)) {
		if m.Point == "/proc" {
			found = true
		}
	}
	if !found {
		t.Skip("/proc is not a mount point here")
	}
	for name, read := range map[string]func(string) ([]Entry, error){"fast": ReadDir, "exact": ReadDirExact} {
		es, _ := read("/")
		if p, ok := byName(es)["proc"]; !ok || !p.Mount || !p.Dir {
			t.Errorf("%s reader: /proc = %+v", name, p)
		}
	}
	if e, err := Stat("/proc"); err != nil || !e.Mount {
		t.Errorf("Stat(/proc) = %+v, %v", e, err)
	}
}

// TestVolumeAtimeLinux compares the decision of the reader with the mount options of the temp folder.
func TestVolumeAtimeLinux(t *testing.T) {
	root := tempRoot(t)
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Skip("no /proc/self/mountinfo")
	}
	want := atimeUsableLinux(env.ParseMountInfo(string(b)), root)
	fd, err := openFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	dir, err := fstatInfo(fd)
	if err != nil {
		t.Fatal(err)
	}
	if got := volumeAtime(fd, dir, root); got != want {
		t.Errorf("volumeAtime = %v, want %v", got, want)
	}
	write(t, filepath.Join(root, "a.bin"), 10)
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	if a := byName(es)["a.bin"].Access; a.IsZero() == want {
		t.Errorf("access time %v with a usable volume %v", a, want)
	}
}

// TestFinalPathLinuxMatchesEvalSymlinks: the link of /proc/self/fd gives the same path as EvalSymlinks.
func TestFinalPathLinuxMatchesEvalSymlinks(t *testing.T) {
	root := tempRoot(t)
	p := filepath.Join(root, "x")
	write(t, p, 1)
	fp, err := FinalPath(p)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := filepath.EvalSymlinks(p)
	if err != nil || fp != ev {
		t.Errorf("FinalPath %s, EvalSymlinks %s (%v)", fp, ev, err)
	}
}
