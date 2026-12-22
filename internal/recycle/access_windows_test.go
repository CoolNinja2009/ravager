//go:build windows

package recycle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func icacls(t *testing.T, args ...string) {
	t.Helper()
	if b, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
		t.Skipf("icacls %v: %v %s", args, err, b)
	}
}

func TestNeedsAdmin(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	item := filepath.Join(parent, "cache")
	if err := os.MkdirAll(item, 0o755); err != nil {
		t.Fatal(err)
	}
	if NeedsAdmin(item) {
		t.Fatal("a folder of the user does not need an administrator")
	}
	if NeedsAdmin(filepath.Join(parent, "missing")) {
		t.Fatal("a missing item is not denied")
	}
	// An open file is in use, not denied.
	f := filepath.Join(item, "a.bin")
	h, err := os.Create(f)
	if err != nil {
		t.Fatal(err)
	}
	if NeedsAdmin(f) || NeedsAdmin(item) {
		t.Fatal("an open file does not need an administrator")
	}
	h.Close()
	// Everyone (S-1-1-0): deny DELETE on the item, and FILE_DELETE_CHILD on the parent.
	t.Cleanup(func() {
		exec.Command("icacls", item, "/remove:d", "*S-1-1-0").Run()
		exec.Command("icacls", parent, "/remove:d", "*S-1-1-0").Run()
	})
	icacls(t, item, "/deny", "*S-1-1-0:(D)")
	if NeedsAdmin(item) {
		t.Fatal("the right on the parent folder is sufficient")
	}
	icacls(t, parent, "/deny", "*S-1-1-0:(DC)")
	if !NeedsAdmin(item) {
		t.Fatal("the item needs an administrator")
	}
}
