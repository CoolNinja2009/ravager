package env

import (
	"path/filepath"
	"reflect"
	"testing"
)

var (
	win = StyleOf(Windows)
	mac = StyleOf(Darwin)
	lin = StyleOf(Linux)
)

func TestStyleBasics(t *testing.T) {
	if win.Sep() != `\` || mac.Sep() != "/" || lin.Sep() != "/" {
		t.Fatal("Sep")
	}
	if !win.Fold() || !mac.Fold() || lin.Fold() {
		t.Fatal("Fold")
	}
	if win.OS() != Windows || mac.OS() != Darwin || lin.OS() != Linux {
		t.Fatal("OS")
	}
}

func TestStyleClean(t *testing.T) {
	cases := []struct {
		s       Style
		in, out string
	}{
		{win, `C:\a\..\b\.\c\\`, `C:\b\c`},
		{win, `C:/a/b/`, `C:\a\b`},
		{win, `C:\`, `C:\`},
		{win, `\\?\C:\a\b`, `C:\a\b`},
		{win, `\\?\UNC\srv\share\a`, `\\srv\share\a`},
		{win, `\\srv\share\x\..\y`, `\\srv\share\y`},
		{win, `C:\..\a`, `C:\a`},
		{lin, `/a//b/../c/`, `/a/c`},
		{lin, `/a\b`, `/a\b`},
		{lin, `/home/u/x\..\y`, `/home/u/x\..\y`},
		{lin, `/..`, `/`},
		{mac, `/Users/U/../V/`, `/Users/V`},
		{mac, `\\?\C:\a`, `\\?\C:\a`},
	}
	for _, c := range cases {
		if got := c.s.Clean(c.in); got != c.out {
			t.Errorf("%s Clean(%q) = %q, want %q", c.s.OS(), c.in, got, c.out)
		}
	}
}

func TestStyleKey(t *testing.T) {
	cases := []struct {
		s       Style
		in, out string
	}{
		{win, `C:\A\B\`, `c:\a\b`},
		{win, `C:/Users/U`, `c:\users\u`},
		{mac, `/Users/U/Cache/`, `/users/u/cache`},
		{lin, `/home/U/Cache/`, `/home/U/Cache`},
		{lin, `/home/u//x/../Y`, `/home/u/Y`},
	}
	for _, c := range cases {
		if got := c.s.Key(c.in); got != c.out {
			t.Errorf("%s Key(%q) = %q, want %q", c.s.OS(), c.in, got, c.out)
		}
	}
}

func TestStyleSegments(t *testing.T) {
	cases := []struct {
		s   Style
		in  string
		out []string
	}{
		{win, `C:\a/b\c`, []string{"a", "b", "c"}},
		{win, `\\?\C:\a\b\c`, []string{"a", "b", "c"}},
		{win, `\\srv\share\a`, []string{"a"}},
		{lin, `/home/u/a\b`, []string{"home", "u", `a\b`}},
		{mac, `/Users/u//x/`, []string{"Users", "u", "x"}},
		{lin, `/`, nil},
	}
	for _, c := range cases {
		if got := c.s.Segments(c.in); !reflect.DeepEqual(got, c.out) {
			t.Errorf("%s Segments(%q) = %q, want %q", c.s.OS(), c.in, got, c.out)
		}
	}
}

func TestStyleWithin(t *testing.T) {
	cases := []struct {
		s              Style
		p, root        string
		within, strict bool
	}{
		{win, `C:\A\b\c`, `c:\a`, true, true},
		{win, `C:\a`, `C:\A`, true, false},
		{win, `C:\ab`, `C:\a`, false, false},
		{win, `C:\a`, `C:\`, true, true},
		{win, `C:/a/b`, `C:\a`, true, true},
		{mac, `/Users/u/Cache/x`, `/users/u/cache`, true, true},
		{mac, `/Users/u`, `/users/U/`, true, false},
		{lin, `/home/u/Cache/x`, `/home/u/cache`, false, false},
		{lin, `/home/u/cache/x`, `/home/u/cache`, true, true},
		{lin, `/home/u/cache`, `/home/u/cache/`, true, false},
		{lin, `/ab`, `/a`, false, false},
		{lin, `/a`, `/`, true, true},
		{lin, `/`, `/`, true, false},
		{lin, `/a\b/c`, `/a`, false, false},
	}
	for _, c := range cases {
		if got := c.s.Within(c.p, c.root); got != c.within {
			t.Errorf("%s Within(%q, %q) = %v", c.s.OS(), c.p, c.root, got)
		}
		if got := c.s.Strictly(c.p, c.root); got != c.strict {
			t.Errorf("%s Strictly(%q, %q) = %v", c.s.OS(), c.p, c.root, got)
		}
	}
}

func TestStyleIsRootIsAbsVolume(t *testing.T) {
	roots := []struct {
		s    Style
		p    string
		root bool
	}{
		{win, `C:\`, true}, {win, `c:/`, true}, {win, `C:`, false}, {win, `C:\a`, false},
		{win, `\\srv\share`, true}, {win, `\\srv\share\`, true}, {win, `\\srv\share\a`, false},
		{lin, `/`, true}, {lin, `//`, true}, {lin, `/a/..`, true}, {lin, `/a`, false}, {lin, ``, false},
		{mac, `/`, true}, {mac, `/Volumes`, false},
	}
	for _, c := range roots {
		if got := c.s.IsRoot(c.p); got != c.root {
			t.Errorf("%s IsRoot(%q) = %v", c.s.OS(), c.p, got)
		}
	}
	abs := []struct {
		s   Style
		p   string
		abs bool
	}{
		{win, `C:\a`, true}, {win, `C:a`, false}, {win, `\a`, false}, {win, `\\srv\share\x`, true},
		{win, `a\b`, false}, {lin, `/a`, true}, {lin, `a/b`, false}, {lin, `C:\a`, false}, {mac, `/a`, true},
	}
	for _, c := range abs {
		if got := c.s.IsAbs(c.p); got != c.abs {
			t.Errorf("%s IsAbs(%q) = %v", c.s.OS(), c.p, got)
		}
	}
	vols := []struct {
		s      Style
		p, vol string
	}{
		{win, `C:\a`, `C:`}, {win, `\\srv\share\x`, `\\srv\share`}, {win, `//srv/share/x`, `\\srv\share`},
		{win, `\\?\D:\x`, `D:`}, {win, `\a`, ``}, {lin, `/a`, ``}, {mac, `C:\a`, ``},
	}
	for _, c := range vols {
		if got := c.s.Volume(c.p); got != c.vol {
			t.Errorf("%s Volume(%q) = %q, want %q", c.s.OS(), c.p, got, c.vol)
		}
	}
}

func TestStyleJoinBaseDir(t *testing.T) {
	if got := win.Join(`C:\`, "a"); got != `C:\a` {
		t.Errorf("Join = %q", got)
	}
	if got := win.Join(`C:\x`, "a"); got != `C:\x\a` {
		t.Errorf("Join = %q", got)
	}
	if got := lin.Join("/", "a"); got != "/a" {
		t.Errorf("Join = %q", got)
	}
	if got := mac.Join("/x", "a"); got != "/x/a" {
		t.Errorf("Join = %q", got)
	}
	cases := []struct {
		s            Style
		p, base, dir string
	}{
		{win, `C:\a\b`, "b", `C:\a`},
		{win, `C:\a`, "a", `C:\`},
		{win, `C:\`, `\`, `C:\`},
		{win, `\\srv\share\a`, "a", `\\srv\share\`},
		{win, `C:/a/b/`, "b", `C:\a\b`},
		{lin, `/a/b\c`, `b\c`, "/a"},
		{lin, `/a`, "a", "/"},
		{lin, `/`, "/", "/"},
		{mac, `/Users/u/Library/`, "Library", "/Users/u/Library"},
	}
	for _, c := range cases {
		if got := c.s.Base(c.p); got != c.base {
			t.Errorf("%s Base(%q) = %q, want %q", c.s.OS(), c.p, got, c.base)
		}
		if got := c.s.Dir(c.p); got != c.dir {
			t.Errorf("%s Dir(%q) = %q, want %q", c.s.OS(), c.p, got, c.dir)
		}
	}
}

func TestStyleMatchName(t *testing.T) {
	cases := []struct {
		s       Style
		p, n    string
		matches bool
	}{
		{win, "Cache", "cache", true},
		{mac, "Cache", "cache", true},
		{lin, "Cache", "cache", false},
		{lin, "cache", "cache", true},
		{lin, "cache*", "cache2", true},
		{lin, "*.SLN", "App.sln", false},
		{win, "*.SLN", "App.sln", true},
		{mac, "a?c", "AbC", true},
		{lin, "a?c", "abc", true},
		{lin, "a?c", "ac", false},
		{lin, "*", "", true},
	}
	for _, c := range cases {
		if got := c.s.MatchName(c.p, c.n); got != c.matches {
			t.Errorf("%s MatchName(%q, %q) = %v", c.s.OS(), c.p, c.n, got)
		}
	}
	if !MatchFold("Cache", "CACHE") || !MatchFold("*.Sqlite", "x.SQLITE") || MatchFold("a?c", "ac") {
		t.Error("MatchFold")
	}
}

// TestPortableWindowsMatchesFilepath compares the portable functions of the windows style with path/filepath.
// It runs on a Windows host only, because path/filepath has the rules of Windows only there.
func TestPortableWindowsMatchesFilepath(t *testing.T) {
	if Host != Windows {
		t.Skip("path/filepath has the rules of Windows only on a Windows host")
	}
	paths := []string{
		`C:\a\b`, `C:/a/b`, `C:\a\..\..\b`, `C:a\b`, `C:`, `C:\`, `c:/`, `C:\\a\\\b\`, `C:\a\.\b\.`,
		`C:\a b\c.d`, `C:\a\b\..`, `C:\..`, `C:..\x`, `\\srv\share`, `\\srv\share\`, `\\srv\share\a\..\..\b`,
		`//srv/share/x/`, `\\srv`, `\\srv\`, `\a\b`, `/a/b/`, `\`, `a\..\..\b`, `a/./b/`, `..`, `.`, ``,
		`a\..\c:`, `x\y\`, `..\..\a\..`, `D:\Program Files (x86)\x`, `C:\a/b\c/`,
	}
	for _, p := range paths {
		if got, want := winClean(p), filepath.Clean(p); got != want {
			t.Errorf("Clean(%q) = %q, filepath gives %q", p, got, want)
		}
		if got, want := winIsAbs(p), filepath.IsAbs(p); got != want {
			t.Errorf("IsAbs(%q) = %v, filepath gives %v", p, got, want)
		}
		if got, want := (Style{os: Windows}).Volume(p), filepath.VolumeName(p); got != want {
			t.Errorf("Volume(%q) = %q, filepath gives %q", p, got, want)
		}
		if got, want := winBase(p), filepath.Base(p); got != want {
			t.Errorf("Base(%q) = %q, filepath gives %q", p, got, want)
		}
		if got, want := winDir(p), filepath.Dir(p); got != want {
			t.Errorf("Dir(%q) = %q, filepath gives %q", p, got, want)
		}
		port, native := Style{os: Windows}, StyleOf(Windows)
		if port.Key(p) != native.Key(p) || port.IsRoot(p) != native.IsRoot(p) {
			t.Errorf("Key or IsRoot of %q differ", p)
		}
		if !reflect.DeepEqual(port.Segments(p), native.Segments(p)) {
			t.Errorf("Segments of %q differ", p)
		}
	}
}
