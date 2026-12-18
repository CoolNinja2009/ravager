//go:build windows

package engine

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/recycle"
	"ravager/internal/recycle/shell"
	"ravager/tools/mkfixture/fixture"
)

// TestCleanRealBin cleans fixture items with the REAL Recycle Bin. It runs only with the opt-in
// RAVAGER_REAL_BIN=1. The fixture root is ravager-fixture-clean-<random> in the system temporary folder, so
// the owner can recognise the items in the bin. Items: go-build (it holds the junction to the precious
// folder), the npm cache (it holds a path of more than 260 characters) and the old installer (a file).
func TestCleanRealBin(t *testing.T) {
	if os.Getenv("RAVAGER_REAL_BIN") != "1" {
		t.Skip("set RAVAGER_REAL_BIN=1 to use the real Recycle Bin")
	}
	shell.AllowInTests()
	b := make([]byte, 4)
	rand.Read(b)
	root := filepath.Join(os.TempDir(), "ravager-fixture-clean-"+hex.EncodeToString(b))
	t.Cleanup(func() { os.RemoveAll(env.Long(root)) })
	f, err := fixture.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if f.JunctionErr != nil {
		t.Skip(f.JunctionErr)
	}
	before, _ := os.ReadFile(f.PreciousFile)
	lines := pick(t, f, scanLines(t, f), "Users/u/AppData/Local/go-build", "Users/u/AppData/Local/npm-cache/_cacache",
		"Users/u/Downloads/LiveApp-Setup-2.3.1.exe")
	res := runClean(t, f, lines, CleanOptions{Review: true}, shell.New(), nil)
	for _, c := range res.order {
		t.Logf("%s: %s %s %s", c.Path, c.Result, c.Why, c.Error)
	}
	if res.sum.Stopped {
		t.Fatalf("stopped: %+v", res.errs)
	}
	if c := res.items["Users/u/AppData/Local/go-build"]; c.Result != out.ResultCleaned {
		t.Errorf("go-build: %+v", c)
	}
	if c := res.items["Users/u/Downloads/LiveApp-Setup-2.3.1.exe"]; c.Result != out.ResultCleaned {
		t.Errorf("installer: %+v", c)
	}
	if m, _ := filepath.Glob(filepath.Join(f.Root, `Users\u\Downloads\*.ravager-hold-*`)); len(m) != 0 {
		t.Errorf("hold files left: %v", m)
	}
	after, err := os.ReadFile(f.PreciousFile)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the precious file changed: %v", err)
	}
	// The npm cache: moved as a whole, or kept as a whole.
	npm := filepath.Join(f.Root, `Users\u\AppData\Local\npm-cache\_cacache`)
	c := res.items["Users/u/AppData/Local/npm-cache/_cacache"]
	switch c.Result {
	case out.ResultCleaned:
		if exists(npm) {
			t.Error("the npm cache is still there")
		}
	case out.ResultKept:
		if !exists(f.LongPath) || !exists(filepath.Join(npm, "content-v2", "x")) {
			t.Error("a part of the kept npm cache is gone")
		}
		if c.Why != recycle.WhyPermanent && c.Why != recycle.WhyPathTooLong {
			t.Errorf("npm cache: %+v", c)
		}
	}
}
