//go:build darwin

package scan

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// These tests need a real macOS system.

// TestFinalPathMacOSPrivateVar: t.TempDir() is below /var/folders, and /var is a link to /private/var. The final
// path is the canonical path, which has the same key as the path with the links of its parents resolved.
func TestFinalPathMacOSPrivateVar(t *testing.T) {
	raw := t.TempDir()
	p := filepath.Join(raw, "a.bin")
	write(t, p, 10)
	fp, err := FinalPath(p)
	if err != nil {
		t.Fatal(err)
	}
	canon, err := env.Canonical(p)
	if err != nil {
		t.Fatal(err)
	}
	if env.Key(fp) != env.Key(canon) {
		t.Errorf("FinalPath %s, Canonical %s", fp, canon)
	}
	if strings.HasPrefix(raw, "/var/") && env.Key(fp) == env.Key(p) {
		t.Errorf("a path through the link /var has the key of its final path: %s", fp)
	}
}

// TestLastUsedAttribute: the exact reader takes the time of com.apple.lastuseddate#PS when it is newer than
// the access time.
func TestLastUsedAttribute(t *testing.T) {
	root := tempRoot(t)
	p := filepath.Join(root, "doc.pdf")
	write(t, p, 100)
	old := time.Now().Add(-400 * 24 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	used := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	v := make([]byte, 16)
	binary.LittleEndian.PutUint64(v, uint64(used.Unix()))
	if err := unix.Lsetxattr(p, lastUsedAttr, v, 0); err != nil {
		t.Skipf("cannot set the attribute: %v", err)
	}
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	if a := byName(es)["doc.pdf"].Access; !a.Equal(used) {
		t.Errorf("access %v, want %v", a, used)
	}
}

// TestVolumeAtimeMacOS compares the decision of the reader with the flags of the volume.
func TestVolumeAtimeMacOS(t *testing.T) {
	root := tempRoot(t)
	fd, err := openFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	var sf unix.Statfs_t
	if err := unix.Fstatfs(fd, &sf); err != nil {
		t.Fatal(err)
	}
	dir, err := fstatInfo(fd)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := volumeAtime(fd, dir, root), atimeUsableMac(sf.Flags); got != want {
		t.Errorf("volumeAtime = %v, want %v (flags %#x)", got, want, sf.Flags)
	}
}

// TestDataVolumeIsAMountPoint: /System/Volumes/Data is the mount point of the data volume on macOS 10.15 and
// later.
func TestDataVolumeIsAMountPoint(t *testing.T) {
	if _, err := os.Lstat("/System/Volumes/Data"); err != nil {
		t.Skip("no /System/Volumes/Data")
	}
	es, _ := ReadDir("/System/Volumes")
	if d, ok := byName(es)["Data"]; !ok || !d.Mount {
		t.Errorf("Data = %+v", d)
	}
}
