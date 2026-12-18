package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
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
	f := env.NewFake(t.TempDir())
	la := f.Folder(env.LocalAppData)
	// Three rule folders: each holds a secret name. One more is clean.
	put(t, filepath.Join(la, "D3DSCache", "a", "Login Data"), 10)
	put(t, filepath.Join(la, "go-build", "x", ".ssh", "k"), 10)
	put(t, filepath.Join(la, "pip", "Cache", "deep", "server.pem"), 10)
	put(t, filepath.Join(la, "uv", "cache", "ok.bin"), 10)
	got, sum := scanFake(t, f, Options{})
	for _, p := range []string{"d3dscache", `go-build`, `pip\cache`} {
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
	f := env.NewFake(t.TempDir())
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
	f := env.NewFake(t.TempDir())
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
