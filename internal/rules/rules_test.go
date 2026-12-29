package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ravager/internal/env"
	"ravager/internal/protect"
)

// fakeFor makes a fake environment of a system. It is pure: it does not use the disk, so the tests that use it
// run the same on each host. A path of Windows needs a drive, so its root has one.
func fakeFor(os env.OS) *env.Fake {
	if os == env.Windows {
		return env.NewFakeOS(env.Windows, `C:\fx`)
	}
	return env.NewFakeOS(os, "")
}

func loaderFor(os env.OS) (Loader, *env.Fake) {
	f := fakeFor(os)
	return Loader{Env: f, Guard: protect.New(f)}, f
}

// loader is the loader of a fake Windows environment. Most tests use paths of Windows.
func loader(t *testing.T) (Loader, *env.Fake) {
	t.Helper()
	return loaderFor(env.Windows)
}

// hostLoader is the loader of a fake profile of the host below a folder of the disk. A test that reads or
// writes files uses it.
func hostLoader(t *testing.T) (Loader, *env.Fake) {
	t.Helper()
	f := env.NewFake(t.TempDir())
	return Loader{Env: f, Guard: protect.New(f)}, f
}

// fullEnv is a fake environment of Windows that has every variable that the pack uses.
func fullEnv(t *testing.T) *env.Fake {
	t.Helper()
	f := fakeFor(env.Windows)
	for _, v := range []string{"TEMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "PROGRAMDATA"} {
		if f.Getenv(v) == "" {
			t.Fatalf("the fake environment has no %s", v)
		}
	}
	return f
}

func TestEmbeddedPackLoads(t *testing.T) {
	f := fullEnv(t)
	g := protect.New(f)
	p, err := Loader{Env: f, Guard: g}.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != "2026.12.7" || len(p.Rules) < 40 || len(p.Projects) < 20 || len(p.Projects) > 64 {
		t.Fatalf("version %s rules %d projects %d", p.Version, len(p.Rules), len(p.Projects))
	}
	for _, r := range p.Rules {
		if r.Source == "" {
			t.Errorf("rule %s has no source", r.ID)
		}
		for _, pat := range r.Patterns {
			probe := strings.NewReplacer("*", "x", "?", "x").Replace(pat)
			if res := g.Check(probe, protect.FromRule, protect.Content{}); res.Protected {
				t.Errorf("rule %s: %s is Protected (%s)", r.ID, pat, res.Why)
			}
			if r.Group == "safe" && g.ReviewOnly(probe) {
				t.Errorf("rule %s: safe rule on a review-only path %s", r.ID, pat)
			}
		}
	}
	for _, d := range p.Projects {
		if d.Source == "" {
			t.Errorf("detector %s has no source", d.ID)
		}
	}
}

func TestSourceIsRequiredForEmbeddedPack(t *testing.T) {
	l, _ := loader(t)
	checks := map[string]bool{"known-check": true}
	st := &strict{checks: checks}
	rule := func(src string) string {
		y := "version: 2026.12.2\nrules:\n  - id: a-rule\n    app: App\n    category: shader\n    group: safe\n    regenerable: true\n    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n"
		if src != "" {
			y += "    source: " + src + "\n"
		}
		return y
	}
	cases := []struct{ src, want string }{
		{"", "source is missing"},
		{"http://example.com/a", "must be an https URL"},
		{"example.com", "must be an https URL"},
		{"test:Bad_Id", "must be an https URL"},
		{"test:not-in-the-list", "not in checks.txt"},
		{"test:known-check", ""},
		{"https://docs.example.com/page", ""},
	}
	for _, c := range cases {
		_, err := l.parse([]byte(rule(c.src)), true, st)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%q: %v", c.src, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%q: error %v does not have %q", c.src, err, c.want)
		}
	}
	// A detector too.
	proj := "version: 2026.12.2\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: [x]\n    category: build\n"
	if _, err := l.parse([]byte(proj), true, st); err == nil || !strings.Contains(err.Error(), "source") {
		t.Errorf("detector without source: %v", err)
	}
	// A user file can leave the source out.
	if _, err := l.Parse([]byte(rule("")), false); err != nil {
		t.Errorf("user rule: %v", err)
	}
}

func TestSafeRuleCannotUseReviewOnlyPath(t *testing.T) {
	l, _ := loader(t)
	y := func(group, path string) string {
		return "rules:\n  - id: a-rule\n    app: App\n    category: pkgcache\n    group: " + group + "\n    regenerable: true\n    paths: ['" + path + "']\n"
	}
	v := `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs`
	if _, err := l.Parse([]byte(y("safe", v)), false); err == nil || !strings.Contains(err.Error(), "review") {
		t.Errorf("safe: %v", err)
	}
	if _, err := l.Parse([]byte(y("safe", v+`\*`)), false); err == nil || !strings.Contains(err.Error(), "review") {
		t.Errorf("safe below: %v", err)
	}
	if _, err := l.Parse([]byte(y("review", v)), false); err != nil {
		t.Errorf("review: %v", err)
	}
	if _, err := l.Parse([]byte(y("review", `%LOCALAPPDATA%\pypoetry\Cache`)), false); err == nil || !strings.Contains(err.Error(), "Protected") {
		t.Errorf("the parent must be Protected: %v", err)
	}
}

// checkIDs reads the ids of the table in docs/checks.md.
func docChecks(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "checks.md"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cell := strings.TrimSpace(strings.SplitN(line[2:], "|", 2)[0])
		if cell != "id" && idPattern.MatchString(cell) {
			out[cell] = true
		}
	}
	return out
}

func TestChecksListMatchesDocument(t *testing.T) {
	list, err := ReadChecks(embedded, "pack/checks.txt")
	if err != nil {
		t.Fatal(err)
	}
	doc := docChecks(t)
	for id := range list {
		if !doc[id] {
			t.Errorf("check %s is in checks.txt and has no row in docs/checks.md", id)
		}
	}
	for id := range doc {
		if !list[id] {
			t.Errorf("check %s has a row in docs/checks.md and is not in checks.txt", id)
		}
	}
	// Each check is used by a rule.
	l, f := loader(t)
	_ = f
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, r := range p.Rules {
		used[strings.TrimPrefix(r.Source, "test:")] = true
	}
	for id := range list {
		if !used[id] {
			t.Errorf("check %s is not used by a rule", id)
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
	l, f := hostLoader(t)
	dir := filepath.Join(f.Folder(env.DataDir), "rules.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	head := "rules:\n  - id: %s\n    app: App\n    category: leftover\n    group: review\n    paths:\n"
	good := fmt.Sprintf(head, "mine") + "      windows: ['%LOCALAPPDATA%\\Mine']\n      unix: ['%HOME%/.mine']\n"
	bad := fmt.Sprintf(head, "evil") + "      windows: ['%USERPROFILE%\\Documents']\n      unix: ['%HOME%/Documents']\n"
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
	if len(p.Rules[n].Paths) != 1 {
		t.Fatalf("the rule has the paths of one system: %v", p.Rules[n].Paths)
	}
}

func TestExpandWildcardAndMissing(t *testing.T) {
	app, err := filepath.EvalSymlinks(t.TempDir()) // the temporary folder of macOS is below the link /var
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"A/Cache", "B/Cache", "C/Other", "D"} {
		if err := os.MkdirAll(filepath.Join(app, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(app, "E"), []byte("x"), 0o644) // a file: not a match
	sep := string(filepath.Separator)
	got := Expand(app+sep+"*"+sep+"Cache", nil)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if len(Expand(app+sep+"Z"+sep+"Cache", nil)) != 0 {
		t.Fatal("a missing path matched")
	}
	if !MatchPath(app+sep+"*"+sep+"Cache", app+sep+"q"+sep+"Cache") || MatchPath(app+sep+"*"+sep+"Cache", app+sep+"q"+sep+"r"+sep+"Cache") {
		t.Fatal("MatchPath")
	}
}

func TestPackagesOnlyInEmbeddedPackAndProofChecks(t *testing.T) {
	l, _ := loader(t)
	y := "rules:\n  - id: a-rule\n    app: App\n    category: pkgcache\n    group: review\n    paths: ['%LOCALAPPDATA%\\x']\n"
	if _, err := l.Parse([]byte(y+"    packages: true\n"), false); err == nil || !strings.Contains(err.Error(), "packages") {
		t.Errorf("a user file with packages: %v", err)
	}
	if _, err := l.Parse([]byte(y+"    packages: false\n"), false); err != nil {
		t.Errorf("packages false: %v", err)
	}
	if _, err := l.Parse([]byte(y+"    proof: [Cache_Data, 'data_*']\n"), false); err != nil {
		t.Errorf("proof: %v", err)
	}
	if _, err := l.Parse([]byte(y+"    proof: ['a\\\\b']\n"), false); err == nil || !strings.Contains(err.Error(), "proof") {
		t.Errorf("a proof with a path: %v", err)
	}
	st := &strict{checks: map[string]bool{}}
	ym := "rules:\n  - id: a-rule\n    app: App\n    category: pkgcache\n    group: review\n    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n"
	if _, err := l.parse([]byte(ym+"    packages: true\n    source: https://example.com/a\n"), false, st); err != nil {
		t.Errorf("embedded packages: %v", err)
	}
	// The embedded pack sets packages on the package caches only.
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range p.Rules {
		if r.Packages {
			n++
		}
	}
	if n != 17 {
		t.Errorf("%d rules have packages: true, want 17", n)
	}
}

func TestLinksAndRunningAppKeys(t *testing.T) {
	l, _ := loader(t)
	y := "rules:\n  - id: a-rule\n    app: App\n    category: appcache\n    group: review\n    paths: ['%APPDATA%\\*\\x']\n    links: true\n    running_app: true\nprojects:\n  - id: p\n    marker: a.txt\n    dirs: [x]\n    category: build\n    links: true\n"
	p, err := l.Parse([]byte(y), false)
	if err != nil {
		t.Fatalf("a user file with links and running_app: %v", err)
	}
	if !p.Rules[0].Links || !p.Rules[0].RunningApp || !p.Projects[0].Links {
		t.Fatalf("%+v %+v", p.Rules[0], p.Projects[0])
	}
	// The embedded pack sets the keys on the named rules and detectors only.
	e, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	var links, apps []string
	for _, r := range e.Rules {
		if r.Links {
			links = append(links, r.ID)
		}
		if r.RunningApp {
			apps = append(apps, r.ID)
		}
	}
	for _, d := range e.Projects {
		if d.Links {
			links = append(links, d.ID)
		}
		for _, m := range d.Marker {
			if m == "*.vcxproj" {
				t.Errorf("%s has the marker *.vcxproj", d.ID)
			}
		}
	}
	if strings.Join(links, ",") != "uv-cache,bun-cache,pnpm-store,conda-pkgs,node,python-env" {
		t.Errorf("links: %v", links)
	}
	if strings.Join(apps, ",") != "electron-cache,electron-code-cache,electron-gpu-cache,app-logs" {
		t.Errorf("running_app: %v", apps)
	}
}
