package engine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
)

// These tests need things that only Windows has: the folder %TEMP% with the rules nuget-scratch and temp-old, and
// the Electron rules with proof names.

func TestExactRuleWinsOverTempWildcard(t *testing.T) {
	f := env.NewFake(t.TempDir())
	tmp := f.Getenv("TEMP")
	put(t, filepath.Join(tmp, "NuGetScratch", "a"), 10)
	put(t, filepath.Join(tmp, "other", "b"), 10)
	f.Clock = f.Clock.AddDate(0, 0, 30)
	got, _ := scanFake(t, f, Options{})
	d := got[strings.ToLower(filepath.Join(tmp, "NuGetScratch"))]
	if d.Rule != "nuget-scratch" || d.Group != "safe" {
		t.Errorf("NuGetScratch: %+v", d)
	}
	o := got[strings.ToLower(filepath.Join(tmp, "other"))]
	if o.Rule != "temp-old" || o.Group != "review" {
		t.Errorf("other: %+v", o)
	}
}

func TestRuleProof(t *testing.T) {
	f := env.NewFake(t.TempDir())
	ap := f.Folder(env.AppData)
	put(t, filepath.Join(ap, "Real", "Cache", "Cache_Data", "f_000001"), 10)
	put(t, filepath.Join(ap, "Plain", "Cache", "pipelines", "x"), 10)
	put(t, filepath.Join(ap, "Plain", "GPUCache", "index"), 10)
	put(t, filepath.Join(ap, "Odd", "GPUCache", "other.bin"), 10)
	got, eng := scanWith(t, f, Options{}, func(*Engine) {})
	if d := got[strings.ToLower(filepath.Join(ap, "Real", "Cache"))]; d.Rule != "electron-cache" {
		t.Errorf("Real\\Cache: %+v", d)
	}
	if d := got[strings.ToLower(filepath.Join(ap, "Plain", "GPUCache"))]; d.Rule != "electron-gpu-cache" {
		t.Errorf("Plain\\GPUCache: %+v", d)
	}
	for _, p := range []string{`Plain\Cache`, `Odd\GPUCache`} {
		if _, ok := got[strings.ToLower(filepath.Join(ap, p))]; ok {
			t.Errorf("%s is a candidate", p)
		}
		ex := eng.Explain(context.Background(), filepath.Join(ap, p))
		if ex.Candidate || ex.Why != "no_proof" {
			t.Errorf("explain %s: %+v", p, ex)
		}
	}
	if ex := eng.Explain(context.Background(), filepath.Join(ap, "Real", "Cache")); !ex.Candidate {
		t.Errorf("explain Real\\Cache: %+v", ex)
	}
}

func TestFindUsesTheSameOrderAsScan(t *testing.T) {
	f := env.NewFake(t.TempDir())
	eng := newEngine(t, f, out.Discard{})
	if r := eng.Pack.Find(filepath.Join(f.Getenv("TEMP"), "NuGetScratch")); r == nil || r.ID != "nuget-scratch" {
		t.Errorf("Find = %+v", r)
	}
	if r := eng.Pack.Find(filepath.Join(f.Getenv("TEMP"), "other")); r == nil || r.ID != "temp-old" {
		t.Errorf("Find = %+v", r)
	}
}
