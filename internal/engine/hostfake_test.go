package engine

import (
	"os"
	"os/exec"
	"testing"

	"ravager/internal/apps"
	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/internal/scan"
	"ravager/tools/mkfixture/fixtime"
	"ravager/tools/mkfixture/fixture"
)

// hostFake makes the fake profile of the host under root. The links in root are resolved, because the exact
// reader of macOS and Linux refuses a link in the path of a folder (and /var is a link on macOS).
func hostFake(t *testing.T, root string) *env.Fake {
	t.Helper()
	return env.NewFake(fixture.Resolve(root))
}

// hostReader is the reader of the engine in a test that must keep the default reader. On Windows it is the fast
// reader, as the engine uses it. On macOS and Linux it is the exact reader with the creation times and the
// access times that the test gave (fixtime.Hook): those systems cannot set the creation time of a file, and the
// access time of a volume is often not a sign of use.
func hostReader() func(string) ([]scan.Entry, error) {
	if !fixtime.Hook() {
		return scan.ReadDir
	}
	return func(dir string) ([]scan.Entry, error) {
		es, err := scan.ReadDirExact(dir)
		for i := range es {
			p := env.Join(dir, es[i].Name)
			if c, ok := fixtime.Default.Created(p); ok {
				es[i].Created = c
			}
			if a, ok := fixtime.Default.Access(p); ok {
				es[i].Access = a
			}
		}
		return es, err
	}
}

// engineReader is the reader that newEngine gives to each engine: nil on Windows (the engine has its own
// readers), else hostReader.
func engineReader() func(string) ([]scan.Entry, error) {
	if !fixtime.Hook() {
		return nil
	}
	return hostReader()
}

// engineStat is the reader of one entry, with the creation times of the fixture as in hostReader.
func engineStat() func(string) (scan.Entry, error) {
	if !fixtime.Hook() {
		return nil
	}
	return func(p string) (scan.Entry, error) {
		e, err := scan.Stat(p)
		if c, ok := fixtime.Default.Created(p); ok {
			e.Created = c
		}
		return e, err
	}
}

// evidenceFor gives the evidence of the installed apps of a test: on Windows only the folders of the fake
// profile, as before. On macOS and Linux the folders of the set apps of the fake profile (the real system is
// never read), so the evidence is reliable when the fixture has an installed app.
func evidenceFor(e env.Env, procs []string) *apps.Evidence {
	s := apps.Sources{}
	if e.OS() != env.Windows {
		s.Roots = &apps.Roots{OS: e.OS(), AppFolders: e.Folders(env.SetApps)}
	}
	return apps.Build(s, e, procs)
}

// rulePath gives the path of a rule of the pack for the host (the first path, or the path number i).
func rulePath(t *testing.T, e env.Env, id string, i int) string {
	t.Helper()
	l := rules.Loader{Env: e, Guard: protect.New(e)}
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rules {
		if r.ID == id && i < len(r.Patterns) {
			return r.Patterns[i]
		}
	}
	t.Fatalf("the rule %s has no path number %d on %s", id, i, e.OS())
	return ""
}

// mklink makes a link that the scanner takes as a reparse point: a junction on Windows, a symbolic link on
// macOS and Linux. The test is skipped when the link cannot be made.
func mklink(t *testing.T, link, target string) {
	t.Helper()
	if env.Host == env.Windows {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("no junction: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic link: %v", err)
	}
}
