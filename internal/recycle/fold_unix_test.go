//go:build darwin || linux

package recycle_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

// TestUnfoldRefusesASymbolicLinkAbove: a folded item is in a folder that a symbolic link shows. Unfold through
// the link refuses (reparse) and changes nothing.
func TestUnfoldRefusesASymbolicLinkAbove(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	item := filepath.Join(realDir, "item")
	put(t, filepath.Join(append(append([]string{item}, chain(3, 30)...), "deep.bin")...), "deep")
	b := fakebin.New(filepath.Join(realDir, "bin"))
	b.Limit = 60
	moved, err := recycle.New(b).Move(item)
	if err != nil || moved.Folded == 0 {
		t.Fatalf("%+v %v", moved, err)
	}
	link := filepath.Join(base, "slink")
	if err := os.Symlink(realDir, link); err != nil {
		t.Skipf("no symbolic link: %v", err)
	}
	rel, err := filepath.Rel(realDir, moved.BinPath)
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, moved.BinPath)
	_, err = recycle.Unfold(filepath.Join(link, rel))
	if err == nil || recycle.WhyOf(err) != recycle.WhyReparse || !strings.Contains(err.Error(), "slink") {
		t.Fatalf("unfold through the link: %v", err)
	}
	same(t, "refused unfold", before, tree(t, moved.BinPath))
}
