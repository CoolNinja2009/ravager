//go:build darwin || linux

package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/recycle/trash"
	"ravager/tools/mkfixture/fixture"
)

// TestCleanRealTrash cleans fixture items with the real Trash of macOS and Linux (package recycle/trash, the real
// file operations). The Trash is the one of the fake home folder of the fixture, in the temporary folder, so
// the test never touches the Trash of the user. Items: go-build (it holds a symbolic link to the precious
// folder), the npm cache (it holds a path of more than 260 characters: the Trash has no limit, so no fold) and
// the old installer (a file).
func TestCleanRealTrash(t *testing.T) {
	f, err := fixture.Build(filepath.Join(fixture.Resolve(t.TempDir()), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	if f.JunctionErr != nil {
		t.Skip(f.JunctionErr)
	}
	home := f.Env.Folder(env.Home)
	// The trash folder of the fake home: macOS needs ~/.Trash (Ravager never makes it), Linux the data folder.
	trashDir := filepath.Join(f.Env.Folder(env.Data), "Trash", "files")
	if env.Host == env.Darwin {
		trashDir = filepath.Join(home, ".Trash")
		if err := os.Mkdir(trashDir, 0o700); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	} else if err := os.MkdirAll(f.Env.Folder(env.Data), 0o755); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(f.PreciousFile)
	gb, npm, inst := f.Rel(fixture.GoBuild), f.Rel(fixture.Npm), f.Rel(fixture.Installer)
	lines := pick(t, f, scanLines(t, f), gb, npm, inst)
	res := runClean(t, f, lines, CleanOptions{Review: true}, trash.New(f.Env), nil)
	for _, c := range res.order {
		t.Logf("%s: %s %s %s -> %s", c.Path, c.Result, c.Why, c.Error, c.BinPath)
	}
	if res.sum.Stopped {
		t.Fatalf("stopped: %+v", res.errs)
	}
	for _, rel := range []string{gb, npm, inst} {
		c := res.items[rel]
		if c.Result != out.ResultCleaned || c.Folded != 0 || !strings.HasPrefix(c.BinPath, trashDir+"/") {
			t.Errorf("%s: %+v", rel, c)
			continue
		}
		if exists(fxPath(f.Root).abs(rel)) || !exists(c.BinPath) {
			t.Errorf("%s: the item is not in the Trash", rel)
		}
		if env.Host == env.Linux {
			info := filepath.Join(filepath.Dir(filepath.Dir(c.BinPath)), "info", filepath.Base(c.BinPath)+".trashinfo")
			if b, err := os.ReadFile(info); err != nil || !bytes.HasPrefix(b, []byte("[Trash Info]\nPath=")) {
				t.Errorf("%s: no .trashinfo: %v", rel, err)
			}
		}
	}
	// The link went to the Trash as a link: the precious file behind it is in its place and unchanged.
	after, err := os.ReadFile(f.PreciousFile)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the precious file changed: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(f.Env.Folder(env.Downloads), "*.ravager-hold-*")); len(m) != 0 {
		t.Errorf("hold files left: %v", m)
	}
}
