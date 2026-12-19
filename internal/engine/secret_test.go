package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

func put(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), n), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scanFake scans a fake profile and returns the candidates by path.
func scanFake(t *testing.T, f *env.Fake, opts Options) (map[string]out.Detail, Summary) {
	t.Helper()
	var buf bytes.Buffer
	eng := newEngine(t, f, out.NewJSON(&buf, nil))
	eng.Workers = 2
	sum := eng.Scan(context.Background(), opts)
	got := map[string]out.Detail{}
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var c out.Candidate
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			t.Fatal(err)
		}
		if c.Type == "candidate" {
			got[strings.ToLower(c.Path)] = c.Detail
		}
	}
	return got, sum
}

func TestRuleCandidateWithSecretIsProtected(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	la := f.Folder(env.LocalAppData)
	// Three rule folders: each holds a secret name. One more is clean.
	put(t, filepath.Join(la, "D3DSCache", "a", "Login Data"), 10)
	put(t, filepath.Join(la, "go-build", "x", ".ssh", "k"), 10)
	put(t, filepath.Join(la, "NuGet", "v3-cache", "deep", "server.pem"), 10)
	put(t, filepath.Join(la, "uv", "cache", "ok.bin"), 10)
	got, sum := scanFake(t, f, Options{})
	for _, p := range []string{"d3dscache", `go-build`, `nuget\v3-cache`} {
		if _, ok := got[strings.ToLower(filepath.Join(la, p))]; ok {
			t.Errorf("%s was published", p)
		}
	}
	if _, ok := got[strings.ToLower(filepath.Join(la, "uv", "cache"))]; !ok {
		t.Errorf("the clean folder is not a candidate: %v", got)
	}
	if sum.Protected != 3 {
		t.Errorf("Protected = %d, want 3", sum.Protected)
	}
	// explain gives the code.
	eng := newEngine(t, f, out.Discard{})
	ex := eng.Explain(context.Background(), filepath.Join(la, "D3DSCache"))
	if !ex.Protected || ex.Why != "contains_secret" {
		t.Errorf("explain: %+v", ex)
	}
}

func TestProjectFolderWithSecretNameStaysCandidate(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	proj := filepath.Join(f.Folder(env.Home), "source", "web")
	put(t, filepath.Join(proj, "package.json"), 5)
	put(t, filepath.Join(proj, "node_modules", "cookies", "index.js"), 10)
	put(t, filepath.Join(proj, "node_modules", "tls", "server.pem"), 10)
	got, _ := scanFake(t, f, Options{Paths: []string{f.Folder(env.Home)}})
	d, ok := got[strings.ToLower(filepath.Join(proj, "node_modules"))]
	if !ok {
		t.Fatalf("node_modules is not a candidate: %v", got)
	}
	if d.Project != proj {
		t.Errorf("project = %q, want %q", d.Project, proj)
	}
	if d.Rule != "node" {
		t.Errorf("rule = %s", d.Rule)
	}
}

func TestPoetryVirtualenvsAreReviewOnly(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	la := f.Folder(env.LocalAppData)
	put(t, filepath.Join(la, "pypoetry", "Cache", "virtualenvs", "proj-py3.12", "a.bin"), 10)
	put(t, filepath.Join(la, "pypoetry", "Cache", "artifacts", "b.bin"), 10)
	got, _ := scanFake(t, f, Options{})
	d, ok := got[strings.ToLower(filepath.Join(la, "pypoetry", "Cache", "virtualenvs"))]
	if !ok || d.Group != "review" {
		t.Fatalf("virtualenvs: %+v %v", d, ok)
	}
	found := false
	for _, r := range d.Reasons {
		found = found || r == "review_only"
	}
	if !found {
		t.Errorf("no review_only reason: %v", d.Reasons)
	}
	// The cache folder itself is never offered.
	if _, ok := got[strings.ToLower(filepath.Join(la, "pypoetry", "Cache"))]; ok {
		t.Error("the parent folder was offered")
	}
}

func TestExactRuleWinsOverTempWildcard(t *testing.T) {
	f := windowsFake(t, t.TempDir())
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

// scanWith scans a fake profile with a changed engine.
func scanWith(t *testing.T, f *env.Fake, opts Options, tweak func(*Engine)) (map[string]out.Detail, *Engine) {
	t.Helper()
	var buf bytes.Buffer
	eng := newEngine(t, f, out.NewJSON(&buf, nil))
	eng.Workers = 2
	tweak(eng)
	eng.Scan(context.Background(), opts)
	got := map[string]out.Detail{}
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var c out.Candidate
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			t.Fatal(err)
		}
		if c.Type == "candidate" {
			got[strings.ToLower(c.Path)] = c.Detail
		}
	}
	return got, eng
}

func TestPackagesRuleSkipsTheSecretCount(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	la := f.Folder(env.LocalAppData)
	for _, n := range []string{"pk", "np"} {
		put(t, filepath.Join(la, n, "cookies-1.0", "a.txt"), 10)
		put(t, filepath.Join(la, n, "test.pem"), 10)
	}
	mk := func(n string, packages bool) rules.Rule {
		return rules.Rule{ID: "t-" + n, App: "Test", Category: "pkgcache", Group: "safe", Regenerable: true,
			Patterns: []string{filepath.Join(la, n)}, Packages: packages}
	}
	got, eng := scanWith(t, f, Options{}, func(e *Engine) {
		e.Pack.Rules = append(e.Pack.Rules, mk("pk", true), mk("np", false))
	})
	d, ok := got[strings.ToLower(filepath.Join(la, "pk"))]
	if !ok || !has(d.Reasons, "packages") {
		t.Errorf("pk: %+v %v", d, ok)
	}
	if _, ok := got[strings.ToLower(filepath.Join(la, "np"))]; ok {
		t.Error("np is a candidate")
	}
	// explain gives the same answers.
	if ex := eng.Explain(context.Background(), filepath.Join(la, "pk")); !ex.Candidate {
		t.Errorf("explain pk: %+v", ex)
	}
	if ex := eng.Explain(context.Background(), filepath.Join(la, "np")); !ex.Protected || ex.Why != "contains_secret" {
		t.Errorf("explain np: %+v", ex)
	}
	// The path names are still checked.
	put(t, filepath.Join(la, "pk2", "x"), 5)
	if r := eng.Guard.Check(filepath.Join(la, "pk2", ".ssh"), protect.FromRule, protect.Content{}); !r.Protected {
		t.Error("the name check is off")
	}
}

func TestRuleProof(t *testing.T) {
	f := windowsFake(t, t.TempDir())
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

func TestUnreadPartGivesReview(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	la := f.Folder(env.LocalAppData)
	put(t, filepath.Join(la, "go-build", "ok", "a"), 10)
	put(t, filepath.Join(la, "go-build", "bad", "b"), 10)
	put(t, filepath.Join(la, "uv", "cache", "ok", "a"), 10)
	got, _ := scanWith(t, f, Options{}, func(e *Engine) {
		e.ReadDir = func(p string) ([]scan.Entry, error) {
			if strings.HasSuffix(strings.ToLower(p), `go-build\bad`) {
				return nil, fs.ErrPermission
			}
			return scan.ReadDir(p)
		}
	})
	d := got[strings.ToLower(filepath.Join(la, "go-build"))]
	if d.Group != "review" || !has(d.Reasons, "unread_part") {
		t.Errorf("go-build: %+v", d)
	}
	if d := got[strings.ToLower(filepath.Join(la, "uv", "cache"))]; d.Group != "safe" || has(d.Reasons, "unread_part") {
		t.Errorf("uv: %+v", d)
	}
}

func TestFindUsesTheSameOrderAsScan(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	eng := newEngine(t, f, out.Discard{})
	if r := eng.Pack.Find(filepath.Join(f.Getenv("TEMP"), "NuGetScratch")); r == nil || r.ID != "nuget-scratch" {
		t.Errorf("Find = %+v", r)
	}
	if r := eng.Pack.Find(filepath.Join(f.Getenv("TEMP"), "other")); r == nil || r.ID != "temp-old" {
		t.Errorf("Find = %+v", r)
	}
}
