package feedback

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ravager/internal/env"
)

// The pure tests use env.NewFakeOS and Load: they never touch the disk. The tests of Append and LoadFile use
// a data folder in a temporary folder of the test.

var systems = []env.OS{env.Windows, env.Darwin, env.Linux}

// p gives a path in the style of a system.
func p(system env.OS, parts ...string) string {
	st := env.StyleOf(system)
	root := "/"
	if system == env.Windows {
		root = `C:\`
	}
	out := root
	for _, x := range parts {
		out = st.Join(out, x)
	}
	return out
}

func load(t *testing.T, system env.OS, text string) *Book {
	t.Helper()
	b, err := Load(strings.NewReader(text), system)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func jline(decision, path string, extra string) string {
	q := strings.ReplaceAll(path, `\`, `\\`)
	return `{"v":1,"time":"2026-12-19T10:00:00Z","decision":"` + decision + `","path":"` + q + `"` + extra + `}` + "\n"
}

func TestLoadSkipsBadLines(t *testing.T) {
	for _, sys := range systems {
		x := p(sys, "Users", "u", "x")
		text := "not json\n" +
			`{"v":2,"decision":"keep","path":"` + strings.ReplaceAll(x, `\`, `\\`) + `"}` + "\n" +
			jline("maybe", x, "") +
			`{"v":1,"decision":"keep","path":""}` + "\n" +
			"\n   \n" +
			jline("keep", x, `,"rule":"r1"`) +
			strings.TrimSuffix(jline("clean", p(sys, "last"), `,"rule":"r2"`), "\n") // no newline at the end
		b := load(t, sys, text)
		if b.Bad != 4 {
			t.Errorf("%s: Bad = %d, want 4", sys, b.Bad)
		}
		if c := b.Counts("r1", "", "", ""); c[0] != (Pair{1, 0}) {
			t.Errorf("%s: r1 %+v", sys, c[0])
		}
		if c := b.Counts("r2", "", "", ""); c[0] != (Pair{0, 1}) {
			t.Errorf("%s: the last line without a newline is lost: %+v", sys, c[0])
		}
	}
	// A cut line at the end is bad, not an error.
	b := load(t, env.Linux, jline("keep", "/a", "")+`{"v":1,"decision":"ke`)
	if b.Bad != 1 {
		t.Errorf("cut line: Bad = %d", b.Bad)
	}
}

func TestNilBookIsEmpty(t *testing.T) {
	var b *Book
	if c := b.Counts("r", "a", "c", "/p"); c != ([4]Pair{}) {
		t.Errorf("counts %+v", c)
	}
	if _, ok := b.Excluded("/a"); ok {
		t.Error("excluded")
	}
	if _, ok := b.ContainsExcluded("/a"); ok {
		t.Error("contains")
	}
	if b.Listed("/a") || len(b.Exclusions()) != 0 {
		t.Error("list")
	}
}

func TestLastLineWinsAndCounts(t *testing.T) {
	for _, sys := range systems {
		cache := p(sys, "Users", "u", "Cache1")
		other := p(sys, "Users", "u", "Cache2")
		third := p(sys, "Other", "Cache3")
		text := jline("keep", cache, `,"rule":"x-cache","app":"X","category":"app-cache","group":"safe"`) +
			jline("clean", cache, `,"rule":"x-cache","app":"X","category":"app-cache","group":"safe"`) + // the last: clean
			jline("keep", other, `,"rule":"x-cache","app":"x","category":"app-cache"`) +
			jline("keep-always", third, `,"rule":"y-cache","app":"Y","category":"build"`) + // counts as keep
			jline("forget", third, "") // does not change the counts
		b := load(t, sys, text)
		c := b.Counts("x-cache", "X", "app-cache", p(sys, "Users", "u"))
		want := [4]Pair{{Keep: 1, Clean: 1}, {Keep: 1, Clean: 1}, {Keep: 1, Clean: 1}, {Keep: 1, Clean: 1}}
		if c != want {
			t.Errorf("%s: counts %+v, want %+v", sys, c, want)
		}
		if c := b.Counts("y-cache", "y", "build", p(sys, "Other")); c != ([4]Pair{{1, 0}, {1, 0}, {1, 0}, {1, 0}}) {
			t.Errorf("%s: keep-always counts as keep: %+v", sys, c)
		}
		if c := b.Counts("", "", "", ""); c != ([4]Pair{}) {
			t.Errorf("%s: empty keys: %+v", sys, c)
		}
		if c := b.Counts("none", "none", "none", p(sys, "none")); c != ([4]Pair{}) {
			t.Errorf("%s: unknown keys: %+v", sys, c)
		}
	}
}

func TestCountsCaseOfPath(t *testing.T) {
	// The counts use the style key: the case is not important on Windows and macOS, and it is important on Linux.
	for _, sys := range systems {
		a := p(sys, "Users", "u", "Cache")
		b := p(sys, "users", "u", "cache") // the same folder with other case on Windows and macOS
		text := jline("keep", a, `,"rule":"r"`) + jline("clean", b, `,"rule":"r"`)
		book := load(t, sys, text)
		c := book.Counts("r", "", "", "")[0]
		if env.StyleOf(sys).Fold() {
			if c != (Pair{0, 1}) { // one path: the last line wins
				t.Errorf("%s: %+v", sys, c)
			}
		} else if c != (Pair{1, 1}) {
			t.Errorf("%s: %+v", sys, c)
		}
		// The parent folder: the same rule.
		pc := book.Counts("", "", "", p(sys, "Users", "u"))[3]
		if env.StyleOf(sys).Fold() && pc != (Pair{0, 1}) {
			t.Errorf("%s: parent %+v", sys, pc)
		}
		if !env.StyleOf(sys).Fold() && pc != (Pair{1, 0}) {
			t.Errorf("%s: parent %+v", sys, pc)
		}
	}
}

func TestExclusion(t *testing.T) {
	for _, sys := range systems {
		st := env.StyleOf(sys)
		ex := p(sys, "Users", "u", "Work")
		text := jline("keep-always", ex, "") +
			jline("keep-always", p(sys, "Users", "u", "Gone"), "") +
			jline("forget", p(sys, "USERS", "u", "gone"), "") // other case: forget works for each system
		b := load(t, sys, text)
		list := b.Exclusions()
		if len(list) != 1 || list[0].Path != ex {
			t.Fatalf("%s: list %+v", sys, list)
		}
		in := st.Join(ex, "sub")
		for _, tc := range []struct {
			path           string
			excl, contains bool
		}{
			{ex, true, false},
			{in, true, false},
			{st.Join(in, "deeper"), true, false},
			{p(sys, "USERS", "U", "work"), true, false},              // the case is not important on each system
			{p(sys, "USERS", "U", "work", "SUB"), true, false},       // also inside
			{p(sys, "Users", "u"), false, true},                      // a folder above
			{p(sys, "Users"), false, true},                           //
			{p(sys, "Users", "u", "Work2"), false, false},            // a name that starts the same
			{p(sys, "Users", "u", "Other"), false, false},            //
			{p(sys, "Users", "u", "Gone"), false, false},             // forgotten
			{st.Dir(p(sys, "Users", "u", "Work", "a")), true, false}, // the path itself
		} {
			got, ok := b.Excluded(tc.path)
			if ok != tc.excl || (ok && got != ex) {
				t.Errorf("%s: Excluded(%s) = %q, %v", sys, tc.path, got, ok)
			}
			got, ok = b.ContainsExcluded(tc.path)
			if ok != tc.contains || (ok && got != ex) {
				t.Errorf("%s: ContainsExcluded(%s) = %q, %v", sys, tc.path, got, ok)
			}
		}
		if !b.Listed(p(sys, "USERS", "u", "WORK")) || b.Listed(in) {
			t.Errorf("%s: Listed", sys)
		}
		// forget, then keep-always again: the last line wins.
		again := load(t, sys, text+jline("keep-always", p(sys, "Users", "u", "Gone"), ""))
		if len(again.Exclusions()) != 2 {
			t.Errorf("%s: the last line did not win: %+v", sys, again.Exclusions())
		}
	}
}

func TestExclusionIsSortedAndStable(t *testing.T) {
	text := jline("keep-always", "/b/x", "") + jline("keep-always", "/a/y", "") + jline("keep-always", "/a", "")
	b := load(t, env.Linux, text)
	var got []string
	for _, l := range b.Exclusions() {
		got = append(got, l.Path)
	}
	if strings.Join(got, ",") != "/a,/a/y,/b/x" {
		t.Errorf("sorted: %v", got)
	}
	// An excluded path inside another excluded path: the outer one is reported.
	if g, _ := b.Excluded("/a/y/z"); g != "/a" {
		t.Errorf("Excluded gave %q", g)
	}
}

func TestExclusionLinuxKeepsCaseInCountsOnly(t *testing.T) {
	// On Linux "/Data" and "/data" are two folders, but the exclusion list is a protective list: it ignores the case.
	b := load(t, env.Linux, jline("keep-always", "/home/u/Data", ""))
	if _, ok := b.Excluded("/home/u/data/x"); !ok {
		t.Error("the case of the exclusion list must not matter on Linux")
	}
}

// fakeEnv makes an environment of the host whose data folder is a folder of the test.
func fakeEnv(t *testing.T) *env.Fake {
	t.Helper()
	f := env.NewFake(t.TempDir())
	f.SetFolder(env.DataDir, filepath.Join(t.TempDir(), "data", "ravager"))
	f.Clock = time.Date(2026, 12, 19, 10, 11, 12, 0, time.UTC)
	return f
}

func TestAppendAndLoadFile(t *testing.T) {
	f := fakeEnv(t)
	b, err := LoadFile(f)
	if err != nil || b.Bad != 0 || len(b.Exclusions()) != 0 {
		t.Fatalf("missing file: %v %+v", err, b)
	}
	path := filepath.Join(f.Folder(env.Home), "Cache")
	if err := Append(f, Line{Decision: Keep, Path: path, Rule: "x-cache", App: "X", Category: "app-cache", Group: "safe"}); err != nil {
		t.Fatal(err)
	}
	if err := Append(f, Line{Decision: KeepAlways, Path: path + `<&>`}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.Folder(env.DataDir), FileName)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Count(text, "\n") != 2 || !strings.HasSuffix(text, "\n") ||
		!strings.Contains(text, `"time":"2026-12-19T10:11:12Z"`) || !strings.Contains(text, `"v":1`) ||
		!strings.Contains(text, `<&>`) { // no HTML escape
		t.Errorf("file: %q", text)
	}
	b, err = LoadFile(f)
	if err != nil || b.Bad != 0 {
		t.Fatal(err, b)
	}
	if c := b.Counts("x-cache", "", "", ""); c[0] != (Pair{1, 0}) {
		t.Errorf("counts %+v", c)
	}
	if _, ok := b.Excluded(path + `<&>`); !ok {
		t.Error("not excluded")
	}
	if runtimeHasModes() {
		if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", fi.Mode())
		}
	}
	// Bad input.
	if err := Append(f, Line{Decision: "x", Path: path}); err == nil {
		t.Error("a bad decision")
	}
	if err := Append(f, Line{Decision: Keep}); err == nil {
		t.Error("no path")
	}
}

func runtimeHasModes() bool { return env.Host != env.Windows }

func TestAppendAfterCutLine(t *testing.T) {
	f := fakeEnv(t)
	dir := f.Folder(env.DataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, FileName)
	os.WriteFile(file, []byte(`{"v":1,"decision":"ke`), 0o600) // a write that stopped
	if err := Append(f, Line{Decision: Clean, Path: "/x", Rule: "r"}); err != nil {
		t.Fatal(err)
	}
	b, err := LoadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if b.Bad != 1 || b.Counts("r", "", "", "")[0] != (Pair{0, 1}) {
		t.Errorf("Bad %d, counts %+v", b.Bad, b.Counts("r", "", "", ""))
	}
}

func TestAppendRefusesNonFile(t *testing.T) {
	f := fakeEnv(t)
	dir := f.Folder(env.DataDir)
	if err := os.MkdirAll(filepath.Join(dir, FileName), 0o755); err != nil { // a folder in place of the file
		t.Fatal(err)
	}
	if err := Append(f, Line{Decision: Keep, Path: "/x"}); err == nil {
		t.Error("Append wrote to a folder")
	}
	if _, err := LoadFile(f); err == nil {
		t.Error("LoadFile read a folder")
	}
}

func TestAppendRefusesLink(t *testing.T) {
	f := fakeEnv(t)
	dir := f.Folder(env.DataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target.jsonl")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, FileName)); err != nil {
		t.Skip("no link: ", err)
	}
	if err := Append(f, Line{Decision: Keep, Path: "/x"}); err == nil {
		t.Error("Append wrote through a link")
	}
	if st, _ := os.Stat(target); st.Size() != 0 {
		t.Error("the target changed")
	}
	if _, err := LoadFile(f); err == nil {
		t.Error("LoadFile read through a link")
	}
}

func TestNoDataFolder(t *testing.T) {
	f := fakeEnv(t)
	f.KnownFolders[env.DataDir] = ""
	b, err := LoadFile(f)
	if err != nil || b == nil || len(b.Exclusions()) != 0 {
		t.Errorf("%v %v", b, err)
	}
	if err := Append(f, Line{Decision: Keep, Path: "/x"}); err == nil {
		t.Error("Append without a data folder")
	}
}
