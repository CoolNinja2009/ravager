package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/tools/mkfixture/fixture"
)

// TestCleanChangesAfterTheScanWindows changes the fixture between the scan and the clean.
func TestCleanChangesAfterTheScanWindows(t *testing.T) {
	f := build(t)
	lines := scanLines(t, f)
	la := fxPath(f.Root).abs("Users/u/AppData/Local")
	ra := fxPath(f.Root).abs("Users/u/AppData/Roaming")
	rel := func(p string) string { r, _ := filepath.Rel(f.Root, p); return filepath.ToSlash(r) }
	line := func(rels ...string) []string { return pick(t, f, lines, rels...) }
	idLine := func(p, id string) string {
		b, _ := json.Marshal(map[string]string{"id": id, "path": p})
		return string(b)
	}
	var input []string
	want := map[string]string{} // relative path -> why

	// A secret file was added to a rule candidate.
	put(t, filepath.Join(la, "NuGet", "v3-cache", "id_rsa"), 10)
	input = append(input, line("Users/u/AppData/Local/NuGet/v3-cache")...)
	want["Users/u/AppData/Local/NuGet/v3-cache"] = "contains_secret"
	// The item became a junction.
	d3d := filepath.Join(la, "D3DSCache")
	if err := os.RemoveAll(d3d); err != nil {
		t.Fatal(err)
	}
	mklink(t, d3d, f.Precious)
	input = append(input, line(f.Rel(fixture.OldSafe))...)
	want[f.Rel(fixture.OldSafe)] = WhyReparse
	// A parent became a junction.
	amd := filepath.Join(la, "AMD")
	if err := os.Rename(amd, filepath.Join(f.Root, "AMD-real")); err != nil {
		t.Fatal(err)
	}
	mklink(t, amd, filepath.Join(f.Root, "AMD-real"))
	input = append(input, line("Users/u/AppData/Local/AMD/DxCache")...)
	want["Users/u/AppData/Local/AMD/DxCache"] = WhyReparse
	// A process of the rule runs (running_app: the folder above the cache is the app).
	input = append(input, line("Users/u/AppData/Roaming/SlackLike/Cache")...)
	want["Users/u/AppData/Roaming/SlackLike/Cache"] = WhyBlocked
	// The group changed (the file says review, the item is safe now), and the rule changed.
	var c map[string]any
	json.Unmarshal([]byte(line("Users/u/AppData/Local/NVIDIA/DXCache")[0]), &c)
	c["group"] = "review"
	b, _ := json.Marshal(c)
	input = append(input, string(b))
	want["Users/u/AppData/Local/NVIDIA/DXCache"] = WhyGroupChanged
	json.Unmarshal([]byte(line("Users/u/AppData/Local/NVIDIA/GLCache")[0]), &c)
	c["rule"] = "amd-shader-cache"
	b, _ = json.Marshal(c)
	input = append(input, string(b))
	want["Users/u/AppData/Local/NVIDIA/GLCache"] = WhyRuleChanged
	// A Protected path, a path that is not a candidate, a wrong id, a missing item.
	docs := f.Env.Folder(env.Documents)
	input = append(input, idLine(docs, idOf(docs)))
	want[rel(docs)] = "user_work"
	plain := filepath.Join(ra, "PlainApp", "Cache")
	input = append(input, idLine(plain, idOf(plain)))
	want[rel(plain)] = "no_proof"
	input = append(input, idLine(f.Precious, idOf(f.Precious)))
	want[rel(f.Precious)] = WhyNotCandidate
	pip := filepath.Join(la, "pip", "Cache")
	input = append(input, idLine(pip, "c000000000000"))
	want[rel(pip)] = WhyIDMismatch
	uv := filepath.Join(la, "uv", "cache")
	input = append(input, line("Users/u/AppData/Local/uv/cache")...)
	if err := os.RemoveAll(uv); err != nil {
		t.Fatal(err)
	}
	want[rel(uv)] = WhyMissing
	// An item inside another listed item, and a line two times.
	gb := filepath.Join(la, "go-build")
	inner := filepath.Join(gb, "ab")
	input = append(input, idLine(inner, idOf(inner)))
	want[rel(inner)] = WhyInsideOther
	input = append(input, line(f.Rel(fixture.GoBuild))...)
	input = append(input, line(f.Rel(fixture.GoBuild))...)
	want[rel(gb)] = out.ResultCleaned

	bin := newBin(t)
	res := runClean(t, f, input, CleanOptions{Review: true}, bin, func(e *Engine) {
		e.Procs = func() []string { return []string{"explorer.exe", "SlackLike.exe"} }
	})
	if len(res.order) != len(want) {
		t.Errorf("%d lines, want %d", len(res.order), len(want))
	}
	for r, why := range want {
		c, ok := res.items[r]
		switch {
		case !ok:
			t.Errorf("no line for %s", r)
		case why == out.ResultCleaned:
			if c.Result != why {
				t.Errorf("%s: %+v", r, c)
			}
		case c.Result != out.ResultKept || c.Why != why:
			t.Errorf("%s: %s %s (%s), want kept %s", r, c.Result, c.Why, c.Error, why)
		}
	}
	if c := res.items["Users/u/AppData/Roaming/SlackLike/Cache"]; strings.Join(c.BlockedBy, ",") != "SlackLike.exe" {
		t.Errorf("blocked_by: %+v", c)
	}
	// Only go-build moved. The kept items are all there.
	if m := bin.Moved(); len(m) != 1 || env.Key(m[0]) != env.Key(gb) {
		t.Fatalf("moved: %v", m)
	}
	for r := range want {
		if r != rel(gb) && r != rel(uv) && r != rel(inner) && !exists(fxPath(f.Root).abs(r)) {
			t.Errorf("%s is gone", r)
		}
	}
	if !exists(f.PreciousFile) {
		t.Fatal("the precious file is gone")
	}
}
