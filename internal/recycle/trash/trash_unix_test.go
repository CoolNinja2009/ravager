//go:build darwin || linux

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

// These tests use the real file operations, with a fake environment whose home folder is in t.TempDir(). The
// trash folder is in the fixture, so the Trash of the user is never touched.

// fixtureEnv makes a fake environment in a temporary folder and an item in its home folder.
func fixtureEnv(t *testing.T) (*env.Fake, string) {
	t.Helper()
	e := env.NewFake(t.TempDir())
	item := filepath.Join(e.Folder(env.Home), "ravager-fixture-cache")
	if err := os.MkdirAll(filepath.Join(item, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(item, "sub", "a"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e, item
}

// The real environment is not in the list: env.NewReal itself panics in a test.
func TestNewPanicsWithoutAFakeEnvironment(t *testing.T) {
	for _, e := range []env.Env{nil, env.NewFake("/"), env.NewFake(filepath.Dir(filepath.Clean(os.TempDir())))} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%T) did not panic", e)
				}
			}()
			trash.New(e)
		}()
	}
}

// TestRealTrashRefusesALink: a symbolic link is never moved and never followed.
func TestRealTrashRefusesALink(t *testing.T) {
	e, item := fixtureEnv(t)
	prepareTrash(t, e)
	link := filepath.Join(e.Folder(env.Home), "ravager-fixture-link")
	if err := os.Symlink(item, link); err != nil {
		t.Skipf("no symbolic link: %v", err)
	}
	_, err := recycle.New(trash.New(e)).Move(link)
	if recycle.WhyOf(err) != recycle.WhyReparse || recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatal("the link is gone")
	}
	if _, err := os.Stat(filepath.Join(item, "sub", "a")); err != nil {
		t.Fatal("the target changed")
	}
}

// TestRealTrashMovesAFileWithoutAHoldLink: the mover makes no hold link for the Trash.
func TestRealTrashMovesAFileWithoutAHoldLink(t *testing.T) {
	e, _ := fixtureEnv(t)
	prepareTrash(t, e)
	file := filepath.Join(e.Folder(env.Home), "ravager-fixture-setup.bin")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := recycle.New(trash.New(e)).Move(file)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out.BinPath); err != nil || string(b) != "data" {
		t.Fatalf("%s: %v", out.BinPath, err)
	}
	m, _ := filepath.Glob(filepath.Join(e.Folder(env.Home), "*ravager-hold*"))
	if len(m) != 0 {
		t.Fatalf("hold links: %v", m)
	}
	if !strings.HasPrefix(out.BinPath, e.Folder(env.Home)) {
		t.Fatalf("the bin path %s is not in the fixture", out.BinPath)
	}
}
