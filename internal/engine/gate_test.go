package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/scan"
	"ravager/tools/mkfixture/fixture"
)

// These tests use a fake profile of the host. They run on each host.

func TestGateSkipLinuxStyle(t *testing.T) {
	st := env.StyleOf(env.Linux)
	gates := []string{"/var"}
	allowed := []string{"/var/tmp", "/var/home/u"}
	dirs := func(names ...string) []scan.Entry {
		var out []scan.Entry
		for _, n := range names {
			out = append(out, scan.Entry{Name: n, Dir: true})
		}
		out = append(out, scan.Entry{Name: "file.txt"})
		return out
	}
	names := func(m map[string]bool) string {
		var out []string
		for n := range m {
			out = append(out, n)
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	cases := []struct {
		name    string
		dir     string
		entries []scan.Entry
		want    string
	}{
		{"the gate", "/var", dirs("log", "tmp", "home", "lib"), "lib,log"},
		{"the way to the second allowed folder", "/var/home", dirs("u", "v"), "v"},
		{"an allowed folder", "/var/tmp", dirs("a", "b"), ""},
		{"inside an allowed folder", "/var/home/u/src", dirs("a"), ""},
		{"a folder outside the gate", "/home/u", dirs("a", "b"), ""},
		{"a folder of the gate with no allowed folder below", "/var/log", dirs("a"), ""},
	}
	for _, c := range cases {
		got := names(gateSkip(st, gates, allowed, c.dir, c.entries))
		if got != c.want {
			t.Errorf("%s: %s -> %q, want %q", c.name, c.dir, got, c.want)
		}
	}
	if gateSkip(st, nil, allowed, "/var", dirs("a")) != nil {
		t.Error("no gate must give no skip")
	}
	if hasAllowedBelow(st, "/var", []string{"/var"}) || !hasAllowedBelow(st, "/var", []string{"/var/tmp"}) ||
		hasAllowedBelow(st, "", []string{"/var/tmp"}) {
		t.Error("hasAllowedBelow")
	}
}

func TestGateSkipDarwinStyle(t *testing.T) {
	st := env.StyleOf(env.Darwin)
	gates := []string{"/private"}
	allowed := []string{"/private/tmp", "/private/var/folders/zz/T"}
	entries := []scan.Entry{{Name: "tmp", Dir: true}, {Name: "var", Dir: true}, {Name: "db", Dir: true}}
	if got := gateSkip(st, gates, allowed, "/private", entries); len(got) != 1 || !got["db"] {
		t.Errorf("/private: %v", got)
	}
	entries = []scan.Entry{{Name: "folders", Dir: true}, {Name: "db", Dir: true}}
	if got := gateSkip(st, gates, allowed, "/private/var", entries); len(got) != 1 || !got["db"] {
		t.Errorf("/private/var: %v", got)
	}
	// The style of macOS ignores the case of names.
	entries = []scan.Entry{{Name: "TMP", Dir: true}}
	if got := gateSkip(st, gates, allowed, "/private", entries); len(got) != 0 {
		t.Errorf("TMP: %v", got)
	}
}

// A folder of the set allowed can be below a folder of the set system. The project search must reach it, and
// it must not enter the other folders of the system folder.
func TestProjectSearchReachesAllowedFolderBelowSystemFolder(t *testing.T) {
	root := fixture.Resolve(t.TempDir()) // the exact reader refuses a link in the path (/var on macOS)
	f := env.NewFake(root)
	sys := filepath.Join(root, "sysdir")
	allowed := filepath.Join(sys, "var", "tmp")
	other := filepath.Join(sys, "etc")
	for _, base := range []string{allowed, other} {
		for _, p := range []string{"proj/Cargo.toml", "proj/target/x.bin"} {
			full := filepath.Join(base, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("data"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.Sets[env.SetSystem] = append(f.Sets[env.SetSystem], sys)
	f.Sets[env.SetAllowed] = append(f.Sets[env.SetAllowed], allowed)

	scanPaths := func(f *env.Fake) map[string]bool {
		var buf bytes.Buffer
		eng := newEngine(t, f, out.NewJSON(&buf, nil))
		eng.Scan(context.Background(), Options{Paths: []string{root}})
		got := map[string]bool{}
		for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			var c out.Candidate
			if err := json.Unmarshal([]byte(l), &c); err != nil {
				t.Fatalf("bad line %q: %v", l, err)
			}
			if c.Type == "candidate" {
				got[env.Key(c.Path)] = true
			}
		}
		return got
	}
	got := scanPaths(f)
	if !got[env.Key(filepath.Join(allowed, "proj", "target"))] {
		t.Errorf("the project below the allowed folder is not a candidate: %v", got)
	}
	if got[env.Key(filepath.Join(other, "proj", "target"))] {
		t.Errorf("the project in the system folder is a candidate: %v", got)
	}

	// Without an allowed folder the system folder stays closed.
	g := env.NewFake(root)
	g.Sets[env.SetSystem] = append(g.Sets[env.SetSystem], sys)
	got = scanPaths(g)
	if got[env.Key(filepath.Join(allowed, "proj", "target"))] || got[env.Key(filepath.Join(other, "proj", "target"))] {
		t.Errorf("the walk entered a system folder: %v", got)
	}
}
