//go:build windows

package recycle_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("no junction: %v %s", err, out)
	}
}

// TestFoldDoesNotEnterAJunction: the item holds a junction to a precious folder with a deep path. The plan
// does not enter the junction, and the precious folder does not change.
func TestFoldDoesNotEnterAJunction(t *testing.T) {
	base := t.TempDir()
	precious := filepath.Join(base, "Precious")
	put(t, filepath.Join(append(append([]string{precious}, chain(4, 40)...), "important.dat")...), "important")
	ageAll(t, precious)
	item := filepath.Join(base, "item")
	put(t, filepath.Join(item, "x"), "x")
	junction(t, filepath.Join(item, "jlink"), precious)
	pBefore := tree(t, precious)
	// The paths behind the junction are long, but the junction is one entry of 5 characters.
	p, err := recycle.PlanFold(item, 60)
	if err != nil || len(p.Parts) != 0 {
		t.Fatalf("the plan entered the junction: %+v %v", p, err)
	}
	// A deep path in the item: the fold and the move do not change the precious folder.
	put(t, filepath.Join(append(append([]string{item}, chain(3, 30)...), "deep.bin")...), "deep")
	b := fakebin.New(filepath.Join(base, "bin"))
	b.Limit = 60
	out, err := recycle.New(b).Move(item)
	if err != nil || out.Folded == 0 {
		t.Fatalf("%+v %v", out, err)
	}
	same(t, "precious", pBefore, tree(t, precious))
}

// TestFoldRenameFailsInTheMiddle: a file in the second part is open, so the rename of that part fails. The
// fold is undone, and the item is kept as in_use, as before.
func TestFoldRenameFailsInTheMiddle(t *testing.T) {
	item := filepath.Join(t.TempDir(), "item")
	put(t, filepath.Join(item, strings.Repeat("a", 50), strings.Repeat("c", 30), "f.txt"), "f")
	locked := filepath.Join(item, strings.Repeat("b", 50), strings.Repeat("d", 30), "g.txt")
	put(t, locked, "g")
	put(t, filepath.Join(item, "short.txt"), "s")
	ageAll(t, item)
	before := tree(t, item)
	p, err := recycle.PlanFold(item, 60)
	if err != nil || len(p.Parts) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	// os.Open does not give FILE_SHARE_DELETE: Windows cannot rename the folder above the open file.
	f, err := os.Open(env.Long(locked))
	if err != nil {
		t.Fatal(err)
	}
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	b.Limit = 60
	_, err = recycle.New(b).Move(item)
	f.Close()
	if recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyInUse || len(b.Moved()) != 0 {
		t.Fatalf("%v", err)
	}
	same(t, "rename failure", before, tree(t, item))
}

// TestUnfoldRefusesLinks: Unfold refuses a folder that is a junction and a fold folder that is a junction,
// and it does not put a part through a junction in the chain of the original path.
func TestUnfoldRefusesLinks(t *testing.T) {
	base := t.TempDir()
	real := writeManifest(t, `{"v":1,"type":"fold"}`, `{"type":"part","n":1,"path":["x"]}`)
	link := filepath.Join(base, "link")
	junction(t, link, real)
	if _, err := recycle.Unfold(link); recycle.WhyOf(err) != recycle.WhyReparse {
		t.Fatalf("a folder that is a junction: %v", err)
	}
	// The fold folder is a junction.
	item := filepath.Join(base, "item")
	os.MkdirAll(item, 0o755)
	junction(t, filepath.Join(item, recycle.FoldDir), filepath.Join(real, recycle.FoldDir))
	if _, err := recycle.Unfold(item); recycle.WhyOf(err) != recycle.WhyReparse {
		t.Fatalf("a fold folder that is a junction: %v", err)
	}
	// A junction in the chain of the target.
	outside := filepath.Join(base, "outside")
	os.MkdirAll(outside, 0o755)
	dir := writeManifest(t, `{"v":1,"type":"fold"}`, `{"type":"part","n":1,"path":["j","x"]}`)
	junction(t, filepath.Join(dir, "j"), outside)
	res, err := recycle.Unfold(dir)
	if err != nil || len(res.Parts) != 1 || res.Parts[0].Why != recycle.WhyReparse || res.Removed {
		t.Fatalf("%+v %v", res, err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("unfold put a part through a junction")
	}
}

// TestUnfoldRefusesAJunctionAbove: a folded item is in a folder that a junction shows. Unfold through the
// junction refuses (reparse) and changes nothing. Unfold of the real path works.
func TestUnfoldRefusesAJunctionAbove(t *testing.T) {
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
	link := filepath.Join(base, "jlink")
	junction(t, link, realDir)
	rel, err := filepath.Rel(realDir, moved.BinPath)
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, moved.BinPath)
	_, err = recycle.Unfold(filepath.Join(link, rel))
	if err == nil || recycle.WhyOf(err) != recycle.WhyReparse || !strings.Contains(err.Error(), "jlink") {
		t.Fatalf("unfold through the junction: %v", err)
	}
	same(t, "refused unfold", before, tree(t, moved.BinPath))
	if res, err := recycle.Unfold(moved.BinPath); err != nil || !res.Removed {
		t.Fatalf("unfold of the real path: %+v %v", res, err)
	}
}
