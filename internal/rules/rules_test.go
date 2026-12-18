package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ravager/internal/env"
	"ravager/internal/protect"
)

func loader(t *testing.T) (Loader, *env.Fake) {
	t.Helper()
	root := t.TempDir()
	f := env.NewFake(root)
	return Loader{Env: f, Guard: protect.New(f)}, f
}

func TestEmbeddedPackLoads(t *testing.T) {
	l, f := loader(t)
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != "2026.12.1" || len(p.Rules) < 10 || len(p.Projects) != 7 {
		t.Fatalf("version %s rules %d projects %d", p.Version, len(p.Rules), len(p.Projects))
	}
	for _, r := range p.Rules {
		for _, pat := range r.Patterns {
			if !strings.HasPrefix(env.Key(pat), env.Key(f.Folder(env.LocalAppData))) &&
				!strings.HasPrefix(env.Key(pat), env.Key(f.Folder(env.AppData))) {
				t.Errorf("rule %s: pattern %s is not under AppData", r.ID, pat)
			}
		}
	}
}

func parse(t *testing.T, y string) error {
	l, _ := loader(t)
	_, err := l.Parse([]byte(y), true)
	return err
}

func TestLoaderRefusals(t *testing.T) {
	head := "version: 2026.12.1\nrules:\n"
	rule := func(extra string) string {
		return head + "  - id: a-rule\n    app: App\n    category: shader\n    group: safe\n    regenerable: true\n" + extra
	}
	cases := []struct {
		name, yaml, want string
	}{
		{"good", rule("    paths: ['%LOCALAPPDATA%\\x']\n"), ""},
		{"unknown key", rule("    paths: ['%LOCALAPPDATA%\\x']\n    colour: red\n"), "colour"},
		{"relative path", rule("    paths: ['x\\y']\n"), "not absolute"},
		{"unknown variable", rule("    paths: ['%NOPE%\\y']\n"), "no value"},
		{"protected documents", rule("    paths: ['%USERPROFILE%\\Documents\\x']\n"), "Protected"},
		{"protected localappdata", rule("    paths: ['%LOCALAPPDATA%']\n"), "Protected"},
		{"protected ssh", rule("    paths: ['%USERPROFILE%\\.ssh']\n"), "Protected"},
		{"protected windows", rule("    paths: ['%SYSTEMROOT%\\Temp']\n"), "Protected"},
		{"protected wildcard", rule("    paths: ['%USERPROFILE%\\*\\.git']\n"), "Protected"},
		{"double star", rule("    paths: ['%LOCALAPPDATA%\\**\\x']\n"), "**"},
		{"dot dot", rule("    paths: ['%LOCALAPPDATA%\\..\\x']\n"), "or .."},
		{"bad group", strings.Replace(rule("    paths: ['%LOCALAPPDATA%\\x']\n"), "group: safe", "group: protected", 1), "group"},
		{"safe not regenerable", strings.Replace(rule("    paths: ['%LOCALAPPDATA%\\x']\n"), "regenerable: true", "regenerable: false", 1), "regenerable"},
		{"bad category", strings.Replace(rule("    paths: ['%LOCALAPPDATA%\\x']\n"), "shader", "magic", 1), "category"},
		{"no paths", rule("    paths: []\n"), "path"},
		{"duplicate id", rule("    paths: ['%LOCALAPPDATA%\\x']\n") + "  - id: a-rule\n    app: App\n    category: shader\n    group: review\n    paths: ['%LOCALAPPDATA%\\y']\n", "duplicate"},
		{"bad version", strings.Replace(rule("    paths: ['%LOCALAPPDATA%\\x']\n"), "2026.12.1", "v1", 1), "version"},
		{"project protected dir", "version: 2026.12.1\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: ['.git']\n    category: build\n", "Protected"},
		{"project no marker", "version: 2026.12.1\nprojects:\n  - id: p\n    dirs: [x]\n    category: build\n", "marker"},
		{"project path in dirs", "version: 2026.12.1\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: ['a\\b']\n    category: build\n", "plain name"},
		{"project unknown under", "version: 2026.12.1\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: [x]\n    under: nope\n    category: build\n", ""},
	}
	for _, c := range cases {
		err := parse(t, c.yaml)
		switch {
		case c.want == "" && err != nil && c.name != "project unknown under":
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error %v does not have %q", c.name, err, c.want)
		}
	}
}

func TestUnknownUnderIsRefusedByPack(t *testing.T) {
	l, _ := loader(t)
	fsys := fstest.MapFS{"p/a.yaml": {Data: []byte("version: 2026.12.1\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: [x]\n    under: nope\n    category: build\n")}}
	if _, err := l.LoadFS(fsys, "p", true); err == nil || !strings.Contains(err.Error(), "under") {
		t.Fatalf("err = %v", err)
	}
}

func TestDuplicateAcrossFilesAndVersions(t *testing.T) {
	l, _ := loader(t)
	one := "version: 2026.12.1\nrules:\n  - id: r\n    app: A\n    category: shader\n    group: review\n    paths: ['%LOCALAPPDATA%\\x']\n"
	fsys := fstest.MapFS{"p/a.yaml": {Data: []byte(one)}, "p/b.yaml": {Data: []byte(one)}}
	if _, err := l.LoadFS(fsys, "p", true); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("err = %v", err)
	}
	fsys = fstest.MapFS{"p/a.yaml": {Data: []byte(one)}, "p/b.yaml": {Data: []byte(strings.Replace(one, "id: r", "id: r2", 1) + "")}}
	fsys["p/b.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(strings.Replace(one, "id: r", "id: r2", 1), "2026.12.1", "2026.12.2", 1))}
	if _, err := l.LoadFS(fsys, "p", true); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("err = %v", err)
	}
}

func TestUserRulesCannotUseProtectedPath(t *testing.T) {
	l, f := loader(t)
	dir := filepath.Join(f.Folder(env.DataDir), "rules.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	good := "rules:\n  - id: mine\n    app: Mine\n    category: leftover\n    group: review\n    paths: ['%LOCALAPPDATA%\\Mine']\n"
	bad := "rules:\n  - id: evil\n    app: Evil\n    category: leftover\n    group: review\n    paths: ['%USERPROFILE%\\Documents']\n"
	os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(good), 0o644)
	os.WriteFile(filepath.Join(dir, "b.yaml"), []byte(bad), 0o644)
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	n := len(p.Rules)
	errs := l.LoadUser(p)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "Protected") {
		t.Fatalf("errs = %v", errs)
	}
	if len(p.Rules) != n+1 || p.Rules[n].ID != "mine" {
		t.Fatalf("rules = %d", len(p.Rules))
	}
}

func TestExpandWildcardAndMissing(t *testing.T) {
	l, f := loader(t)
	app := f.Folder(env.AppData)
	for _, d := range []string{"A\\Cache", "B\\Cache", "C\\Other", "D"} {
		if err := os.MkdirAll(filepath.Join(app, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(app, "E"), []byte("x"), 0o644) // a file: not a match
	_ = l
	got := Expand(app+`\*\Cache`, nil)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if len(Expand(app+`\Z\Cache`, nil)) != 0 {
		t.Fatal("a missing path matched")
	}
	if !MatchPath(app+`\*\Cache`, app+`\q\cache`) || MatchPath(app+`\*\Cache`, app+`\q\r\cache`) {
		t.Fatal("MatchPath")
	}
}
