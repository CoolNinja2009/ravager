//go:build linux

package trash_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/trash"
)

// prepareTrash makes the data folder of the fixture. The home trash is made by the move.
func prepareTrash(t *testing.T, e *env.Fake) {
	t.Helper()
	if err := os.MkdirAll(e.Folder(env.Data), 0o700); err != nil {
		t.Fatal(err)
	}
}

// TestRealTrashLinux: the move of a folder to the home trash of the fixture, the .trashinfo file, a second
// item with the same name (name.2), and the check after the move.
func TestRealTrashLinux(t *testing.T) {
	e, item := fixtureEnv(t)
	prepareTrash(t, e)
	home := filepath.Join(e.Folder(env.Data), "Trash")
	m := recycle.New(trash.New(e))
	if _, err := m.Check(item, 1<<50); err != nil {
		t.Fatalf("check: %v", err)
	}
	if _, err := os.Lstat(home); !os.IsNotExist(err) {
		t.Fatal("Check made the trash folder")
	}
	out, err := m.Move(item)
	if err != nil {
		t.Fatal(err)
	}
	if out.BinPath != filepath.Join(home, "files", "ravager-fixture-cache") {
		t.Fatalf("bin path %s", out.BinPath)
	}
	for _, d := range []string{home, filepath.Join(home, "files"), filepath.Join(home, "info")} {
		fi, err := os.Lstat(d)
		if err != nil || !fi.IsDir() || fi.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: %v %v", d, fi.Mode(), err)
		}
	}
	b, err := os.ReadFile(filepath.Join(home, "info", "ravager-fixture-cache.trashinfo"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	if lines[0] != "[Trash Info]" || lines[1] != "Path="+trash.EncodePath(item) || !strings.HasPrefix(lines[2], "DeletionDate=") {
		t.Fatalf("info:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(out.BinPath, "sub", "a")); err != nil {
		t.Fatal(err)
	}
	// The same name again: name.2.
	if err := os.MkdirAll(item, 0o755); err != nil {
		t.Fatal(err)
	}
	out2, err := m.Move(item)
	if err != nil || out2.BinPath != out.BinPath+".2" {
		t.Fatalf("%+v %v", out2, err)
	}
	if _, err := os.Stat(filepath.Join(home, "info", "ravager-fixture-cache.2.trashinfo")); err != nil {
		t.Fatal(err)
	}
}

// TestRealTrashLinuxRefusesALinkedTrash: a trash folder that is a symbolic link is not used.
func TestRealTrashLinuxRefusesALinkedTrash(t *testing.T) {
	e, item := fixtureEnv(t)
	prepareTrash(t, e)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	os.MkdirAll(elsewhere, 0o700)
	if err := os.Symlink(elsewhere, filepath.Join(e.Folder(env.Data), "Trash")); err != nil {
		t.Skipf("no symbolic link: %v", err)
	}
	_, err := recycle.New(trash.New(e)).Move(item)
	if recycle.WhyOf(err) != recycle.WhyNoBin || recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(item, "sub", "a")); err != nil {
		t.Fatal("the item moved")
	}
	if m, _ := os.ReadDir(elsewhere); len(m) != 0 {
		t.Fatal("the link was followed")
	}
}
