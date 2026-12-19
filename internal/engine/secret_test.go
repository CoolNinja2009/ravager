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
	f := hostFake(t, t.TempDir())
	// Three rule folders: each holds a secret name. One more is clean. The folder A is a rule folder that has no
	// packages key (the cache of the shaders on Windows, the snapshots of an AI tool on macOS and Linux).
	a := hostSafeRule(t, f)
	if f.OS() != env.Windows {
		a = rulePath(t, f, "claude-shell-snapshots", 0)
	}
	gb, nuget, uv := rulePath(t, f, "go-build-cache", 0), rulePath(t, f, "nuget-v3-cache", 0), rulePath(t, f, "uv-cache", 0)
	put(t, filepath.Join(a, "a", "Login Data"), 10)
	put(t, filepath.Join(gb, "x", ".ssh", "k"), 10)
	put(t, filepath.Join(nuget, "deep", "server.pem"), 10)
	put(t, filepath.Join(uv, "ok.bin"), 10)
	got, sum := scanFake(t, f, Options{})
	for _, p := range []string{a, gb, nuget} {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("%s was published", p)
		}
	}
	if _, ok := got[strings.ToLower(uv)]; !ok {
		t.Errorf("the clean folder is not a candidate: %v", got)
	}
	if sum.Protected != 3 {
		t.Errorf("Protected = %d, want 3", sum.Protected)
	}
	// explain gives the code.
	eng := newEngine(t, f, out.Discard{})
	ex := eng.Explain(context.Background(), a)
	if !ex.Protected || ex.Why != "contains_secret" {
		t.Errorf("explain: %+v", ex)
	}
}

func TestProjectFolderWithSecretNameStaysCandidate(t *testing.T) {
	f := hostFake(t, t.TempDir())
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
	f := hostFake(t, t.TempDir())
	venvs := rulePath(t, f, "poetry-virtualenvs", 0)
	cacheDir := filepath.Dir(venvs)
	put(t, filepath.Join(venvs, "proj-py3.12", "a.bin"), 10)
	put(t, filepath.Join(cacheDir, "artifacts", "b.bin"), 10)
	got, _ := scanFake(t, f, Options{})
	d, ok := got[strings.ToLower(venvs)]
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
	if _, ok := got[strings.ToLower(cacheDir)]; ok {
		t.Error("the parent folder was offered")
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
	f := hostFake(t, t.TempDir())
	la := cacheBase(f)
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

func TestUnreadPartGivesReview(t *testing.T) {
	f := hostFake(t, t.TempDir())
	gb, uv := rulePath(t, f, "go-build-cache", 0), rulePath(t, f, "uv-cache", 0)
	put(t, filepath.Join(gb, "ok", "a"), 10)
	put(t, filepath.Join(gb, "bad", "b"), 10)
	put(t, filepath.Join(uv, "ok", "a"), 10)
	got, _ := scanWith(t, f, Options{}, func(e *Engine) {
		e.ReadDir = func(p string) ([]scan.Entry, error) {
			if strings.HasSuffix(strings.ToLower(p), strings.ToLower(filepath.Join(filepath.Base(gb), "bad"))) {
				return nil, fs.ErrPermission
			}
			return hostReader()(p)
		}
	})
	d := got[strings.ToLower(gb)]
	if d.Group != "review" || !has(d.Reasons, "unread_part") {
		t.Errorf("go-build: %+v", d)
	}
	if d := got[strings.ToLower(uv)]; d.Group != "safe" || has(d.Reasons, "unread_part") {
		t.Errorf("uv: %+v", d)
	}
}

// cacheBase gives a folder of the fake profile where a test can put a folder of its own rule: the folder
// LocalAppData on Windows, the cache folder on macOS and Linux.
func cacheBase(f *env.Fake) string {
	if f.OS() == env.Windows {
		return f.Folder(env.LocalAppData)
	}
	return f.Folder(env.Cache)
}
