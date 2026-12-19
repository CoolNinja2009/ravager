package fixture

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rules"
)

// outsideTemp gives folders that the fixture maker must refuse on the host.
func outsideTemp() []string {
	home, _ := os.UserHomeDir()
	root := string(filepath.Separator)
	if env.Host == env.Windows {
		root = `C:\`
	}
	return []string{home, filepath.Join(home, "Documents", "fx"), root, filepath.Join(root, "fx-not-temp"), os.TempDir()}
}

func TestRefusesFolderOutsideTemp(t *testing.T) {
	for _, p := range outsideTemp() {
		if err := CheckRoot(p); err == nil {
			t.Errorf("CheckRoot(%s) accepted the folder", p)
		}
		if _, err := Build(p); err == nil {
			t.Errorf("Build(%s) accepted the folder", p)
		}
		if _, err := BuildProtected(p); err == nil {
			t.Errorf("BuildProtected(%s) accepted the folder", p)
		}
	}
}

func TestRefusesNotEmptyFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fx")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckRoot(root); err != nil {
		t.Fatalf("an empty folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(root); err == nil {
		t.Fatal("Build wrote into a folder that is not empty")
	}
	if _, err := BuildProtected(root); err == nil {
		t.Fatal("BuildProtected wrote into a folder that is not empty")
	}
}

func TestBuildWritesExpected(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.Root, "expected.json")); err != nil {
		t.Fatal(err)
	}
	if len(f.LongPath) <= 260 || len(f.Expected.Candidates) < 30 {
		t.Fatalf("long %d candidates %d", len(f.LongPath), len(f.Expected.Candidates))
	}
	if _, err := os.Stat(env.Long(f.LongPath)); err != nil {
		t.Fatalf("the long path file: %v", err)
	}
	if f.Env.OS() != env.Host {
		t.Fatalf("the fixture is for %s, the host is %s", f.Env.OS(), env.Host)
	}
}

// TestFixtureIsInsideTheFakeProfile: the profile folders come from the fake environment, and everything is below
// the root. The home folder has the name of the system.
func TestFixtureIsInsideTheFakeProfile(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[env.OS]string{env.Windows: "Users/u", env.Darwin: "Users/u", env.Linux: "home/u"}[env.Host]
	if f.HomeRel != want || f.Abs(f.HomeRel) != f.Env.Folder(env.Home) {
		t.Fatalf("home %q (%s), want %q", f.HomeRel, f.Env.Folder(env.Home), want)
	}
	for _, c := range f.Expected.Candidates {
		if !env.Within(f.Abs(c.Path), f.Root) {
			t.Errorf("%s is outside the root", c.Path)
		}
	}
	for name, rel := range f.Names {
		if _, err := os.Lstat(env.Long(f.Abs(rel))); err != nil {
			t.Errorf("the seed %s: %v", name, err)
		}
	}
	for _, name := range []string{GoBuild, Npm, Pip, Uv, Nuget, OldSafe, ReviewRule, Orphan, LiveData, StaleFile, Installer,
		DownloadsNote, DocsProject} {
		if !f.Has(name) {
			t.Errorf("no seed %s", name)
		}
	}
}

// TestLinkToPreciousFolder: the link is in the build cache. It is a junction on Windows and a symbolic link on
// macOS and Linux. The precious file is behind it.
func TestLinkToPreciousFolder(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	if f.JunctionErr != nil {
		t.Skip(f.JunctionErr)
	}
	link := filepath.Join(f.Abs(f.Rel(GoBuild)), LinkName)
	fi, err := os.Lstat(env.Long(link))
	if err != nil {
		t.Fatal(err)
	}
	if env.Host != env.Windows && fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link is %v, want a symbolic link", fi.Mode())
	}
	if _, err := os.Stat(filepath.Join(link, "important.dat")); err != nil {
		t.Fatalf("the file behind the link: %v", err)
	}
}

// TestSeedsFollowThePack: each seed of a rule has the path of that rule in the embedded pack, for the host.
func TestSeedsFollowThePack(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	l := rules.Loader{Env: f.Env, Guard: protect.New(f.Env)}
	pack, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]bool{}
	for _, r := range pack.Rules {
		byID[r.ID] = true
	}
	ruleSeeds := 0
	for _, c := range f.Expected.Candidates {
		if !byID[c.Rule] {
			continue // a project detector or a built-in detector
		}
		ruleSeeds++
		r := pack.Find(f.Abs(c.Path))
		if r == nil || r.ID != c.Rule {
			t.Errorf("%s: the pack gives %v, the fixture says %s", c.Path, r, c.Rule)
		}
	}
	if ruleSeeds < 6 {
		t.Errorf("only %d rule seeds", ruleSeeds)
	}
}

// TestSeedKinds: each system has at least a package cache, a build cache, a folder of an AI tool (macOS and
// Linux), a review rule and the items of the built-in detectors.
func TestSeedKinds(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	has := func(group, category string) bool {
		for _, c := range f.Expected.Candidates {
			if c.Group == group && c.Category == category {
				return true
			}
		}
		return false
	}
	need := [][2]string{{"safe", "pkgcache"}, {"safe", "build"}, {"review", "pkgcache"}, {"review", "orphan"},
		{"review", "stale"}, {"review", "leftover"}}
	if env.Host != env.Windows {
		need = append(need, [2]string{"safe", "ai"}, [2]string{"review", "ai"})
	}
	for _, n := range need {
		if env.Host == env.Windows && n == [2]string{"review", "pkgcache"} {
			continue // Windows has the review rule CrashDumps (category leftover)
		}
		if !has(n[0], n[1]) {
			t.Errorf("no seed %s %s", n[0], n[1])
		}
	}
}

// TestProtectedFixture: the Protected fixture has files for the names of the sets, and no candidate.
func TestProtectedFixture(t *testing.T) {
	f, err := BuildProtected(filepath.Join(t.TempDir(), "p"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Expected.Candidates) != 0 || len(f.Expected.NotCandidates) < 20 {
		t.Fatalf("candidates %d, not candidates %d", len(f.Expected.Candidates), len(f.Expected.NotCandidates))
	}
	for _, rel := range f.Expected.NotCandidates {
		if _, err := os.Stat(env.Long(f.Abs(rel))); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
	if env.Host != env.Windows {
		// A file in each folder of the sets user_work and private that the fake profile has.
		for _, set := range []env.Set{env.SetUserWork, env.SetPrivate} {
			for _, p := range f.Env.Folders(set) {
				if _, err := os.Stat(filepath.Join(p, "a.bin")); err != nil {
					t.Errorf("set %s: %v", set, err)
				}
			}
		}
	}
}
