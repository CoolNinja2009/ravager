package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/scan"
)

// The tests of mount points (DESIGN.md section 13.6) run on Windows with a fake reader: Windows has no entry
// with Mount set, so the reader of the test sets it.

// mountReader is the reader of the engine with the entry name of the folder dir marked as a mount point.
func mountReader(dir, name string) func(string) ([]scan.Entry, error) {
	return func(p string) ([]scan.Entry, error) {
		es, err := scan.ReadDir(p)
		if env.Key(p) == env.Key(dir) {
			for i := range es {
				if strings.EqualFold(es[i].Name, name) {
					es[i].Mount = true
				}
			}
		}
		return es, err
	}
}

// mountStat is scan.Stat with the path marked as a mount point.
func mountStat(path string) func(string) (scan.Entry, error) {
	return func(p string) (scan.Entry, error) {
		e, err := scan.Stat(p)
		if env.Key(p) == env.Key(path) {
			e.Mount = true
		}
		return e, err
	}
}

func TestMountInsideACandidate(t *testing.T) {
	f := build(t)
	gb := fxPath(f.Root).abs("Users/u/AppData/Local/go-build")
	put(t, filepath.Join(gb, "mnt", "other.bin"), 7000)
	base := runScan(t, f, f.Env, Options{}, nil)
	res := runScan(t, f, f.Env, Options{}, func(e *Engine) { e.ReadDir = mountReader(gb, "mnt") })
	rel := "Users/u/AppData/Local/go-build"
	b, c := base.cands[rel], res.cands[rel]
	if c.Group != "review" || !has(c.Reasons, ReasonMountInside) || has(b.Reasons, ReasonMountInside) {
		t.Errorf("go-build: %+v", c)
	}
	if c.Files != b.Files-1 || c.Size >= b.Size {
		t.Errorf("the mount point was measured: files %d (before %d), size %d (before %d)", c.Files, b.Files, c.Size, b.Size)
	}
	if !strings.Contains(c.Text, "Another file system is mounted inside") {
		t.Errorf("text: %s", c.Text)
	}
	found := false
	for _, s := range res.skipped {
		if env.Key(s.Path) == env.Key(filepath.Join(gb, "mnt")) && s.Why == "mount" {
			found = true
		}
	}
	if !found {
		t.Errorf("no skipped line with the why mount: %+v", res.skipped)
	}
	// A mount point is expected: it does not change the exit code.
	if res.sum.ReadErrors != base.sum.ReadErrors {
		t.Errorf("read errors: %d, before %d", res.sum.ReadErrors, base.sum.ReadErrors)
	}
	// Explain gives the same.
	eng := newEngine(t, f.Env, out.Discard{})
	eng.ReadDir = mountReader(gb, "mnt")
	ex := eng.Explain(context.Background(), gb)
	if !ex.Candidate || ex.Item == nil || !has(ex.Item.Reasons, ReasonMountInside) || ex.Item.Group != "review" {
		t.Errorf("explain: %+v", ex)
	}
}

func TestMountInsideABuiltinCandidate(t *testing.T) {
	f := build(t)
	old := fxPath(f.Root).abs("Users/u/AppData/Roaming/OldTool")
	if _, err := os.Stat(old); err != nil {
		t.Skip("the fixture has no OldTool")
	}
	put(t, filepath.Join(old, "mnt", "x.bin"), 10)
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, func(e *Engine) { e.ReadDir = mountReader(old, "mnt") })
	c, ok := res.cands["Users/u/AppData/Roaming/OldTool"]
	if !ok || !has(c.Reasons, ReasonMountInside) || c.Group != "review" {
		t.Errorf("OldTool: %+v", c)
	}
}

func TestAMountPointIsNotACandidate(t *testing.T) {
	f := build(t)
	gb := fxPath(f.Root).abs("Users/u/AppData/Local/go-build")
	old := fxPath(f.Root).abs("Users/u/AppData/Roaming/OldTool")
	dl := fxPath(f.Root).abs("Users/u/Downloads")
	inst := filepath.Join(dl, "LiveApp-Setup-2.3.1.exe")
	stat := func(p string) (scan.Entry, error) {
		e, err := scan.Stat(p)
		if k := env.Key(p); k == env.Key(gb) || k == env.Key(old) {
			e.Mount = true
		}
		return e, err
	}
	tweak := func(e *Engine) {
		e.Stat = stat
		e.ReadDir = mountReader(dl, filepath.Base(inst))
	}
	base := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, nil)
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, tweak)
	for _, rel := range []string{"Users/u/AppData/Local/go-build", "Users/u/AppData/Roaming/OldTool",
		"Users/u/Downloads/LiveApp-Setup-2.3.1.exe"} {
		if _, ok := base.cands[rel]; !ok {
			t.Fatalf("%s is not a candidate without the mount point", rel)
		}
		if c, ok := res.cands[rel]; ok {
			t.Errorf("a mount point is a candidate: %+v", c)
		}
	}
	if len(res.cands) != len(base.cands)-3 {
		t.Errorf("%d candidates, before %d", len(res.cands), len(base.cands))
	}
	eng := newEngine(t, f.Env, out.Discard{})
	tweak(eng)
	for _, p := range []string{gb, old, inst} {
		ex := eng.ExplainWith(context.Background(), p, Options{Limits: fxLimits(t, f)})
		if ex.Candidate || ex.Why != "mount" || !ex.Exists {
			t.Errorf("explain %s: %+v", p, ex)
		}
	}
}

func TestCleanKeepsAMountPoint(t *testing.T) {
	f := build(t)
	gb := fxPath(f.Root).abs("Users/u/AppData/Local/go-build")
	lines := pick(t, f, scanLines(t, f), "Users/u/AppData/Local/go-build")
	// A mount point inside the item came after the scan. The item is kept also with --review.
	put(t, filepath.Join(gb, "mnt", "other.bin"), 10)
	bin := newBin(t)
	res := runClean(t, f, lines, CleanOptions{Review: true}, bin, func(e *Engine) { e.ReadDir = mountReader(gb, "mnt") })
	c := res.items["Users/u/AppData/Local/go-build"]
	if c.Result != out.ResultKept || c.Why != WhyMount || !exists(gb) || len(bin.Moved()) != 0 {
		t.Errorf("mount inside: %+v", c)
	}
	// The item became a mount point itself.
	res = runClean(t, f, lines, CleanOptions{Review: true}, bin, func(e *Engine) { e.Stat = mountStat(gb) })
	c = res.items["Users/u/AppData/Local/go-build"]
	if c.Result != out.ResultKept || c.Why != WhyMount || !exists(gb) || len(bin.Moved()) != 0 {
		t.Errorf("mount point: %+v", c)
	}
	// Without the mount point, the same line moves.
	res = runClean(t, f, lines, CleanOptions{Review: true}, bin, nil)
	if c := res.items["Users/u/AppData/Local/go-build"]; c.Result != out.ResultCleaned {
		t.Errorf("without a mount point: %+v", c)
	}
}
