//go:build darwin

package trash_test

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/trash"
)

// prepareTrash makes ~/.Trash of the fixture (the Finder makes it on a real Mac; Ravager never makes it).
func prepareTrash(t *testing.T, e *env.Fake) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(e.Folder(env.Home), ".Trash"), 0o700); err != nil {
		t.Fatal(err)
	}
}

// TestRealTrashDarwin: the move of a folder to ~/.Trash of the fixture, and a second item with the same name
// ("name 2").
func TestRealTrashDarwin(t *testing.T) {
	e, item := fixtureEnv(t)
	prepareTrash(t, e)
	tr := filepath.Join(e.Folder(env.Home), ".Trash")
	m := recycle.New(trash.New(e))
	if _, err := m.Check(item, 1<<50); err != nil {
		t.Fatalf("check: %v", err)
	}
	out, err := m.Move(item)
	if err != nil {
		t.Fatal(err)
	}
	if out.BinPath != filepath.Join(tr, "ravager-fixture-cache") {
		t.Fatalf("bin path %s", out.BinPath)
	}
	if _, err := os.Stat(filepath.Join(out.BinPath, "sub", "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(item, 0o755); err != nil {
		t.Fatal(err)
	}
	out2, err := m.Move(item)
	if err != nil || out2.BinPath != filepath.Join(tr, "ravager-fixture-cache 2") {
		t.Fatalf("%+v %v", out2, err)
	}
}

// TestRealTrashDarwinWithoutTrash: without ~/.Trash the item stays, and Ravager does not make ~/.Trash.
func TestRealTrashDarwinWithoutTrash(t *testing.T) {
	e, item := fixtureEnv(t)
	_, err := recycle.New(trash.New(e)).Move(item)
	if recycle.WhyOf(err) != recycle.WhyNoBin || recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Lstat(filepath.Join(e.Folder(env.Home), ".Trash")); !os.IsNotExist(err) {
		t.Fatal("Ravager made ~/.Trash")
	}
}
