package engine

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
)

// TestLinksKeyMovesOutsideLinksToShared: a file of the bun cache has a hard link in a project. The bytes of the
// file are shared, so they are not in the size of the candidates (a hard link works on each system).
func TestLinksKeyMovesOutsideLinksToShared(t *testing.T) {
	f := hostFake(t, t.TempDir())
	home := f.Folder(env.Home)
	bun := rulePath(t, f, "bun-cache", 0)
	put(t, filepath.Join(bun, "pkg", "own.js"), 5000)
	store := filepath.Join(bun, "pkg", "linked.js")
	put(t, store, 20000)
	nm := project(t, filepath.Join(home, "src", "web"))
	if err := os.Link(store, filepath.Join(nm, "x", "linked.js")); err != nil {
		t.Skipf("no hard link: %v", err)
	}
	got, done := scanSum(t, f, Options{}, nil)
	b := get(t, got, bun)
	n := get(t, got, nm)
	if b.Shared < 20000 || !has(b.Reasons, "shared_links") || b.Size >= 20000 || b.Files != 2 {
		t.Errorf("bun-cache: %+v", b)
	}
	if n.Shared < 20000 || !has(n.Reasons, "shared_links") || n.Size >= 20000 || n.Files != 2 {
		t.Errorf("node: %+v", n)
	}
	if done.BytesSafe+done.BytesReview != b.Size+n.Size {
		t.Errorf("the sums use the size without shared: %+v", done)
	}
	// Without the key, the file stays in the size.
	got, _ = scanSum(t, f, Options{}, func(e *Engine) {
		for i := range e.Pack.Rules {
			e.Pack.Rules[i].Links = false
		}
	})
	b2 := get(t, got, bun)
	if b2.Shared != 0 || has(b2.Reasons, "shared_links") || b2.Size != b.Size+b.Shared {
		t.Errorf("without links: %+v (with links: size %d shared %d)", b2, b.Size, b.Shared)
	}
}
