package detect

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

func matcher(t *testing.T) *Matcher {
	t.Helper()
	f := env.NewFake(t.TempDir())
	p, err := rules.Loader{Env: f, Guard: protect.New(f)}.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	return NewMatcher(p.Projects)
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// walkAll runs the matcher over a tree, as the engine does.
func walkAll(t *testing.T, m *Matcher, root string) []Hit {
	t.Helper()
	var hits []Hit
	var rec func(dir string, anc *Anc)
	rec = func(dir string, anc *Anc) {
		es, _ := scan.ReadDir(dir)
		h, child := m.Examine(dir, es, anc)
		hits = append(hits, h...)
		for _, e := range es {
			if e.Dir && !e.Reparse {
				rec(filepath.Join(dir, e.Name), child)
			}
		}
	}
	rec(root, nil)
	return hits
}

func names(hits []Hit, root string) map[string]string {
	out := map[string]string{}
	for _, h := range hits {
		r, _ := filepath.Rel(root, h.Path)
		out[filepath.ToSlash(r)] = h.Project.ID
	}
	return out
}

func TestDetectors(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "rs", "Cargo.toml"))
	touch(t, filepath.Join(root, "rs", "target", "x"))
	touch(t, filepath.Join(root, "web", "package.json"))
	touch(t, filepath.Join(root, "web", "node_modules", "x"))
	touch(t, filepath.Join(root, "web", ".next", "x"))
	touch(t, filepath.Join(root, "nomarker", "node_modules", "x"))
	touch(t, filepath.Join(root, "cm", "CMakeLists.txt"))
	touch(t, filepath.Join(root, "cm", "build", "CMakeCache.txt"))
	touch(t, filepath.Join(root, "cm", "build-rel", "CMakeCache.txt"))
	touch(t, filepath.Join(root, "cm", "build-nocache", "x"))
	touch(t, filepath.Join(root, "sol", "a.sln"))
	touch(t, filepath.Join(root, "sol", ".vs", "x"))
	touch(t, filepath.Join(root, "sol", "App", "App.csproj"))
	touch(t, filepath.Join(root, "sol", "App", "bin", "x"))
	touch(t, filepath.Join(root, "sol", "App", "obj", "x"))
	touch(t, filepath.Join(root, "sol", "Other", "bin", "x"))
	touch(t, filepath.Join(root, "nosol", "App.csproj"))
	touch(t, filepath.Join(root, "nosol", "bin", "x"))
	touch(t, filepath.Join(root, "py", "pyproject.toml"))
	touch(t, filepath.Join(root, "py", ".venv", "x"))
	touch(t, filepath.Join(root, "py", "pkg", "__pycache__", "x"))
	touch(t, filepath.Join(root, "nopy", "pkg", "__pycache__", "x"))
	touch(t, filepath.Join(root, "gr", "build.gradle.kts"))
	touch(t, filepath.Join(root, "gr", "build", "x"))
	touch(t, filepath.Join(root, "gr", ".gradle", "x"))
	touch(t, filepath.Join(root, "go", "go.mod"))
	touch(t, filepath.Join(root, "go", "bin", "x"))
	got := names(walkAll(t, matcher(t), root), root)
	want := map[string]string{
		"rs/target": "rust-cargo", "web/node_modules": "node", "web/.next": "node-framework-output",
		"cm/build": "cmake", "cm/build-rel": "cmake", "sol/.vs": "dotnet-solution",
		"sol/App/bin": "dotnet-project", "sol/App/obj": "dotnet-project",
		"py/.venv": "python-env", "py/pkg/__pycache__": "python", "gr/build": "gradle", "gr/.gradle": "gradle",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("missing %s (%s)", k, v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected hit %s", k)
		}
	}
}

func TestCMakeProofIsReported(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "CMakeLists.txt"))
	touch(t, filepath.Join(root, "build", "CMakeCache.txt"))
	hits := walkAll(t, matcher(t), root)
	if len(hits) != 1 || hits[0].Proof != "CMakeCache.txt" || hits[0].Marker != "CMakeLists.txt" {
		t.Fatalf("hits = %+v", hits)
	}
}
