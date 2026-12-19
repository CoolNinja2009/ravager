package scan

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"ravager/internal/env"
)

func TestNeverEnterNames(t *testing.T) {
	for name, want := range map[string]bool{
		".Trash": true, ".trash": true, ".Trashes": true, ".Trash-1000": true, ".trash-0": true,
		"lost+found": true, "Lost+Found": true, "$Recycle.Bin": true, "$RECYCLE.BIN": true,
		"System Volume Information": true, "system volume information": true,
		".Trash-": false, ".Trash-x": false, ".Trash1": false, "Trash": false, "found": false, ".git": false,
	} {
		if NeverEnter(name) != want {
			t.Errorf("NeverEnter(%q) = %v", name, !want)
		}
	}
}

// walkFiles walks a folder with the given config and returns the paths of the files that the walker saw.
func walkFiles(t *testing.T, root string, cfg Config) map[string]bool {
	t.Helper()
	var mu sync.Mutex
	seen := map[string]bool{}
	cfg.Visit = func(d *Dir) Decision {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range d.Entries {
			if !e.Dir {
				seen[filepath.Base(d.Path)+"/"+e.Name] = true
			}
		}
		return Decision{}
	}
	if err := Walk(context.Background(), []string{root}, cfg); err != nil {
		t.Fatal(err)
	}
	return seen
}

func TestWalkerNeverEntersTrashAndSystemFolders(t *testing.T) {
	root := t.TempDir()
	never := []string{".Trash", ".Trashes", ".Trash-1000", "lost+found", "$Recycle.Bin",
		"System Volume Information"}
	for _, n := range never {
		write(t, filepath.Join(root, n, "x"), 1)
	}
	write(t, filepath.Join(root, "keep", "k"), 1)
	write(t, filepath.Join(root, ".Trash-abc", "k"), 1)
	seen := walkFiles(t, root, Config{})
	for _, n := range never {
		if seen[n+"/x"] {
			t.Errorf("the walker entered %s", n)
		}
	}
	if !seen["keep/k"] || !seen[".Trash-abc/k"] {
		t.Errorf("the walker did not enter a normal folder: %v", seen)
	}
	// A measure of a candidate sees the whole tree.
	rec, err := Measure(context.Background(), root, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Files != int64(len(never))+2 {
		t.Errorf("Measure counted %d files, want %d", rec.Files, len(never)+2)
	}
}

func TestProtectiveSkipNamesIgnoreTheCaseOnEachSystem(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".GIT", "x"), 1)
	write(t, filepath.Join(root, "Build-Out", "x"), 1)
	write(t, filepath.Join(root, "keep", "k"), 1)
	seen := walkFiles(t, root, Config{SkipNames: []string{".git", "build-*"}})
	if seen[".GIT/x"] || seen["Build-Out/x"] || !seen["keep/k"] {
		t.Errorf("seen = %v", seen)
	}
}

// A name of a rule or a detector has the form of env.NameKey: exact case on Linux, lower case elsewhere.
func TestDecisionSkipUsesNameKey(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "Skip", "x"), 1)
	write(t, filepath.Join(root, "keep", "k"), 1)
	seen := walkFiles(t, root, Config{})
	if !seen["Skip/x"] {
		t.Fatal("no skip: the walker must enter the folder")
	}
	var mu sync.Mutex
	got := map[string]bool{}
	cfg := Config{Visit: func(d *Dir) Decision {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range d.Entries {
			if !e.Dir {
				got[e.Name] = true
			}
		}
		return Decision{Skip: map[string]bool{env.NameKey("Skip"): true}}
	}}
	if err := Walk(context.Background(), []string{root}, cfg); err != nil {
		t.Fatal(err)
	}
	if got["x"] || !got["k"] {
		t.Errorf("files seen with a skip: %v", got)
	}
}
