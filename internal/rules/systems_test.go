package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ravager/internal/env"
)

// The tests in this file use fake environments of each system. They run the same on each host.

const ruleHead = "rules:\n  - id: a-rule\n    app: App\n    category: pkgcache\n    group: review\n    regenerable: true\n"

func parseFor(t *testing.T, os env.OS, y string) (*Pack, error) {
	t.Helper()
	l, _ := loaderFor(os)
	return l.Parse([]byte(y), false)
}

func wantErr(t *testing.T, name string, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: no error, want %v", name, want)
		return
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%s: error %q does not have %q", name, err, w)
		}
	}
}

func TestMapFormGivesTheSectionOfTheSystem(t *testing.T) {
	y := ruleHead + `    paths:
      windows: ['%LOCALAPPDATA%\pip\Cache']
      darwin: ['%HOME%/Library/Caches/pip']
      linux: ['%XDG_CACHE_HOME%/pip']
    running:
      windows: [pip.exe]
      unix: [pip]
    source:
      windows: https://example.com/win
      darwin: https://example.com/mac
      linux: https://example.com/lin
`
	cases := []struct {
		os      env.OS
		path    string
		running string
		source  string
		pattern string
	}{
		{env.Windows, `%LOCALAPPDATA%\pip\Cache`, "pip.exe", "https://example.com/win", `C:\fx\Users\u\AppData\Local\pip\Cache`},
		{env.Darwin, "%HOME%/Library/Caches/pip", "pip", "https://example.com/mac", "/Users/u/Library/Caches/pip"},
		{env.Linux, "%XDG_CACHE_HOME%/pip", "pip", "https://example.com/lin", "/home/u/.cache/pip"},
	}
	for _, c := range cases {
		p, err := parseFor(t, c.os, y)
		if err != nil {
			t.Fatalf("%s: %v", c.os, err)
		}
		if len(p.Rules) != 1 {
			t.Fatalf("%s: %d rules", c.os, len(p.Rules))
		}
		r := p.Rules[0]
		if strings.Join(r.Paths, ",") != c.path || strings.Join(r.Running, ",") != c.running || r.Source != c.source ||
			strings.Join(r.Patterns, ",") != c.pattern {
			t.Errorf("%s: paths %v running %v source %q patterns %v", c.os, r.Paths, r.Running, r.Source, r.Patterns)
		}
	}
}

func TestPlainRunningAndSourceAreForAllSystems(t *testing.T) {
	y := ruleHead + `    paths:
      windows: ['%LOCALAPPDATA%\x']
      unix: ['%HOME%/.x']
    running: [tool]
    source: https://example.com/all
`
	for _, os := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		p, err := parseFor(t, os, y)
		if err != nil {
			t.Fatalf("%s: %v", os, err)
		}
		r := p.Rules[0]
		if len(r.Running) != 1 || r.Running[0] != "tool" || r.Source != "https://example.com/all" {
			t.Errorf("%s: running %v source %q", os, r.Running, r.Source)
		}
	}
}

func TestUnixKeyMeansDarwinAndLinux(t *testing.T) {
	y := ruleHead + "    paths:\n      unix: ['%HOME%/.cargo/registry/src']\n"
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		p, err := parseFor(t, os, y)
		if err != nil || len(p.Rules) != 1 || p.Rules[0].Paths[0] != "%HOME%/.cargo/registry/src" {
			t.Errorf("%s: %v %v", os, p, err)
		}
	}
	// The rule has no path for Windows, so it is not active there. It is not an error.
	p, err := parseFor(t, env.Windows, y)
	if err != nil || len(p.Rules) != 0 {
		t.Errorf("windows: %v %v", p, err)
	}
}

func TestUnixAndLinuxTogetherAreRefused(t *testing.T) {
	for _, k := range []string{"linux", "darwin"} {
		y := ruleHead + "    paths:\n      unix: ['%HOME%/a']\n      " + k + ": ['%HOME%/b']\n"
		_, err := parseFor(t, env.Linux, y)
		wantErr(t, "paths unix and "+k, err, "a-rule", "unix", k)
	}
	y := ruleHead + "    paths:\n      linux: ['%HOME%/a']\n    running:\n      unix: [a]\n      linux: [b]\n"
	_, err := parseFor(t, env.Linux, y)
	wantErr(t, "running", err, "running", "unix")
	y = ruleHead + "    paths:\n      linux: ['%HOME%/a']\n    source:\n      unix: https://example.com/a\n      darwin: https://example.com/b\n"
	_, err = parseFor(t, env.Linux, y)
	wantErr(t, "source", err, "source", "unix")
}

func TestUnknownSystemKeyIsRefused(t *testing.T) {
	_, err := parseFor(t, env.Linux, ruleHead+"    paths:\n      mac: ['%HOME%/a']\n")
	wantErr(t, "unknown key", err, "mac", "not a system")
}

func TestRuleOfOneSystemIsNotActiveOnTheOthers(t *testing.T) {
	y := ruleHead + `    paths:
      windows: ['%LOCALAPPDATA%\only-win']
`
	p, err := parseFor(t, env.Windows, y)
	if err != nil || len(p.Rules) != 1 {
		t.Fatalf("windows: %v %v", p, err)
	}
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		p, err := parseFor(t, os, y)
		if err != nil || len(p.Rules) != 0 {
			t.Errorf("%s: %v %v", os, p, err)
		}
	}
	// An inactive rule still takes its id: two files cannot use the same id.
	l, _ := loaderFor(env.Linux)
	fsys := fstest.MapFS{
		"p/a.yaml": {Data: []byte("version: 2026.12.4\n" + y)},
		"p/b.yaml": {Data: []byte("version: 2026.12.4\n" + y)},
	}
	if _, err := l.LoadFS(fsys, "p", true); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate of an inactive rule: %v", err)
	}
	// An inactive rule is still checked for each system that it names.
	bad := ruleHead + "    paths:\n      windows: ['%USERPROFILE%\\.ssh']\n"
	_, err = parseFor(t, env.Linux, bad)
	wantErr(t, "inactive and Protected", err, "a-rule", "system windows", "Protected")
}

func TestPlainListInUserFileMeansTheLoadingSystem(t *testing.T) {
	cases := []struct {
		os   env.OS
		path string
	}{
		{env.Windows, `%LOCALAPPDATA%\Mine`},
		{env.Darwin, "%HOME%/Library/Caches/Mine"},
		{env.Linux, "%XDG_CACHE_HOME%/mine"},
	}
	for _, c := range cases {
		p, err := parseFor(t, c.os, ruleHead+"    paths: ['"+c.path+"']\n")
		if err != nil || len(p.Rules) != 1 || p.Rules[0].Paths[0] != c.path {
			t.Errorf("%s: %v %v", c.os, p, err)
		}
	}
	// The plain list is not a path of the other systems: a variable of Windows is fine in a file on Windows.
	if _, err := parseFor(t, env.Linux, ruleHead+"    paths: ['%LOCALAPPDATA%\\Mine']\n"); err == nil {
		t.Errorf("a path of Windows in a plain list on Linux is not valid")
	}
}

func TestPlainListIsRefusedInTheEmbeddedPack(t *testing.T) {
	l, _ := loaderFor(env.Windows)
	st := &strict{checks: map[string]bool{}}
	y := ruleHead + "    paths: ['%LOCALAPPDATA%\\x']\n    source: https://example.com/a\n"
	_, err := l.parse([]byte(y), false, st)
	wantErr(t, "plain list", err, "a-rule", "embedded pack", "windows")
	// A user file can leave the map out, and the embedded pack can use the map.
	ym := ruleHead + "    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n    source:\n      windows: https://example.com/a\n"
	if _, err := l.parse([]byte(ym), false, st); err != nil {
		t.Errorf("map: %v", err)
	}
}

func TestEmbeddedPackNeedsASourceForEachSystemWithAPath(t *testing.T) {
	l, _ := loaderFor(env.Linux)
	st := &strict{checks: map[string]bool{"chk": true}}
	paths := "    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n      linux: ['%XDG_CACHE_HOME%/x']\n"
	cases := []struct {
		name, src, want string
	}{
		{"plain source", "    source: https://example.com/a\n", ""},
		{"both", "    source:\n      windows: test:chk\n      linux: https://example.com/a\n", ""},
		{"unix key", "    source:\n      windows: test:chk\n      unix: https://example.com/a\n", ""},
		{"no linux", "    source:\n      windows: test:chk\n", "system linux"},
		{"no windows", "    source:\n      linux: https://example.com/a\n", "system windows"},
		{"none", "", "source is missing"},
		{"unknown check", "    source:\n      windows: test:nope\n      linux: https://example.com/a\n", "not in checks.txt"},
	}
	for _, c := range cases {
		_, err := l.parse([]byte(ruleHead+paths+c.src), false, st)
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.want != "" {
			wantErr(t, c.name, err, c.want)
		}
	}
	// A system without a path needs no source.
	only := ruleHead + "    paths:\n      linux: ['%XDG_CACHE_HOME%/x']\n    source:\n      linux: https://example.com/a\n"
	if _, err := l.parse([]byte(only), false, st); err != nil {
		t.Errorf("one system: %v", err)
	}
}

func TestVariableWithNoValue(t *testing.T) {
	// A variable of Windows has no value on Linux and on macOS.
	for _, os := range []env.OS{env.Linux, env.Darwin} {
		_, err := parseFor(t, os, ruleHead+"    paths:\n      "+string(os)+": ['%LOCALAPPDATA%/x']\n")
		wantErr(t, string(os), err, "a-rule", "system "+string(os), "%LOCALAPPDATA%", "no value")
	}
	// The same on Windows for a variable of Linux, and for a variable that no system has.
	_, err := parseFor(t, env.Windows, ruleHead+"    paths:\n      windows: ['%XDG_CACHE_HOME%\\x']\n")
	wantErr(t, "windows xdg", err, "%XDG_CACHE_HOME%", "no value")
	_, err = parseFor(t, env.Windows, ruleHead+"    paths:\n      windows: ['%NOPE%\\x']\n")
	wantErr(t, "windows nope", err, "%NOPE%", "no value")
	// A variable of Linux has no value in the section of Windows, even when the host is Linux.
	_, err = parseFor(t, env.Linux, ruleHead+"    paths:\n      windows: ['%HOME%\\x']\n      linux: ['%HOME%/x']\n")
	wantErr(t, "windows section on linux", err, "system windows", "%HOME%")
	// A variable of macOS or Linux that the table does not list has no value.
	_, err = parseFor(t, env.Linux, ruleHead+"    paths:\n      linux: ['%USER%/x']\n")
	wantErr(t, "linux user", err, "%USER%", "no value")
}

func TestBackslashInPathOfUnixSystems(t *testing.T) {
	for _, key := range []string{"linux", "darwin", "unix"} {
		_, err := parseFor(t, env.Linux, ruleHead+"    paths:\n      "+key+": ['%HOME%\\.cache/x']\n")
		wantErr(t, key, err, "a-rule", "backslash", "%HOME%")
		// A backslash is a refusal even when the system is not the system of the environment.
		_, err = parseFor(t, env.Windows, ruleHead+"    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n      "+key+": ['%HOME%\\.cache/x']\n")
		wantErr(t, key+" on windows", err, "backslash")
	}
}

func TestProtectedPathsOfOtherSystemsAreRefusedOnWindows(t *testing.T) {
	good := "      windows: ['%LOCALAPPDATA%\\x']\n"
	cases := []struct {
		name, key, path string
	}{
		{"linux ssh", "linux", "%HOME%/.ssh/x"},
		{"linux usr", "linux", "/usr/lib/x"},
		{"linux home", "linux", "%HOME%"},
		{"linux documents", "linux", "%HOME%/Documents/x"},
		{"linux etc by unix", "unix", "/etc/x"},
		{"darwin ssh", "darwin", "%HOME%/.ssh/x"},
		{"darwin system", "darwin", "/System/x"},
		{"darwin library", "darwin", "%HOME%/Library"},
		{"darwin keychains", "unix", "%HOME%/Library/Keychains/x"},
		{"darwin applications", "darwin", "/Applications/x"},
		{"linux root", "linux", "/"},
		{"linux relative", "linux", "x/y"},
		{"linux dot dot", "linux", "%HOME%/../x"},
		{"linux double star", "linux", "%HOME%/**/x"},
	}
	for _, c := range cases {
		y := ruleHead + "    paths:\n" + good + "      " + c.key + ": ['" + c.path + "']\n"
		_, err := parseFor(t, env.Windows, y)
		if err == nil {
			t.Errorf("%s: the pack is not refused", c.name)
			continue
		}
		if !strings.Contains(err.Error(), "a-rule") || !strings.Contains(err.Error(), "system ") ||
			!strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: the error does not name the rule, the system and the path: %v", c.name, err)
		}
	}
	// The error says Protected for a Protected path.
	_, err := parseFor(t, env.Windows, ruleHead+"    paths:\n"+good+"      linux: ['%HOME%/.ssh/x']\n")
	wantErr(t, "why", err, "system linux", "Protected")
	// A path below the cache folder of Linux and of macOS is fine.
	y := ruleHead + "    paths:\n" + good + "      linux: ['%XDG_CACHE_HOME%/x']\n      darwin: ['%HOME%/Library/Caches/x']\n"
	if _, err := parseFor(t, env.Windows, y); err != nil {
		t.Errorf("good paths: %v", err)
	}
}

func TestProtectedWindowsPathIsRefusedWhenTheEnvironmentIsLinux(t *testing.T) {
	good := "      linux: ['%XDG_CACHE_HOME%/x']\n"
	for _, path := range []string{`%USERPROFILE%\.ssh`, `%USERPROFILE%\Documents\x`, `%SYSTEMROOT%\Temp`, `%LOCALAPPDATA%`, `%USERPROFILE%\*\.git`} {
		for _, os := range []env.OS{env.Linux, env.Darwin} {
			y := ruleHead + "    paths:\n      windows: ['" + path + "']\n" + good
			if os == env.Darwin {
				y = strings.Replace(y, "linux: ['%XDG_CACHE_HOME%/x']", "darwin: ['%HOME%/Library/Caches/x']", 1)
			}
			_, err := parseFor(t, os, y)
			wantErr(t, string(os)+" "+path, err, "a-rule", "system windows", "Protected")
		}
	}
}

func TestSafeRuleOnReviewOnlyFolderOfEachSystem(t *testing.T) {
	paths := map[string]string{
		"windows": `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs`,
		"darwin":  "%HOME%/Library/Caches/pypoetry/virtualenvs",
		"linux":   "%XDG_CACHE_HOME%/pypoetry/virtualenvs",
	}
	okPaths := map[string]string{
		"windows": `%LOCALAPPDATA%\x`,
		"darwin":  "%HOME%/Library/Caches/x",
		"linux":   "%XDG_CACHE_HOME%/x",
	}
	for sys, bad := range paths {
		for _, host := range []env.OS{env.Windows, env.Darwin, env.Linux} {
			section := func(p string) string { return "    paths:\n      " + sys + ": ['" + p + "']\n" }
			for _, below := range []string{"", "/*", "/x"} {
				if sys == "windows" {
					below = strings.ReplaceAll(below, "/", `\`)
				}
				y := strings.Replace(ruleHead, "group: review", "group: safe", 1) + section(bad+below)
				// A rule that names the system of the host and the other systems at once.
				var all strings.Builder
				all.WriteString("    paths:\n")
				for s, p := range okPaths {
					if s == sys {
						p = bad + below
					}
					all.WriteString("      " + s + ": ['" + p + "']\n")
				}
				for name, yy := range map[string]string{"alone": y, "all": strings.Replace(ruleHead, "group: review", "group: safe", 1) + all.String()} {
					_, err := parseFor(t, host, yy)
					wantErr(t, sys+" safe below "+below+" on "+string(host)+" "+name, err, "system "+sys, "review")
				}
			}
			// The same path is fine for a review rule.
			if _, err := parseFor(t, host, ruleHead+section(bad)); err != nil {
				t.Errorf("%s review on %s: %v", sys, host, err)
			}
		}
	}
}

func TestEmbeddedPackLoadsOnEachSystem(t *testing.T) {
	counts := map[env.OS]int{}
	for _, os := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		l, _ := loaderFor(os)
		p, err := l.LoadEmbedded()
		if err != nil {
			t.Fatalf("%s: %v", os, err)
		}
		if p.Version != "2026.12.4" || len(p.Projects) < 20 {
			t.Errorf("%s: version %s projects %d", os, p.Version, len(p.Projects))
		}
		counts[os] = len(p.Rules)
		for _, r := range p.Rules {
			if r.Source == "" || len(r.Paths) == 0 || len(r.Patterns) != len(r.Paths) {
				t.Errorf("%s: rule %s: paths %v patterns %v source %q", os, r.ID, r.Paths, r.Patterns, r.Source)
			}
		}
	}
	// The pack of this step has rules for Windows only (the rules of the other systems come in step P5).
	if counts[env.Windows] < 40 {
		t.Errorf("windows has %d rules", counts[env.Windows])
	}
	if counts[env.Darwin] != 0 || counts[env.Linux] != 0 {
		t.Errorf("rules on darwin %d, on linux %d", counts[env.Darwin], counts[env.Linux])
	}
}

func TestPlainListInUserFileOnDisk(t *testing.T) {
	l, f := hostLoader(t)
	dir := filepath.Join(f.Folder(env.DataDir), "rules.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	host := ""
	switch f.OS() {
	case env.Windows:
		host = `%LOCALAPPDATA%\MinePlain`
	case env.Darwin:
		host = "%HOME%/Library/Caches/MinePlain"
	default:
		host = "%XDG_CACHE_HOME%/mine-plain"
	}
	y := "rules:\n  - id: mine-plain\n    app: Mine\n    category: leftover\n    group: review\n    paths: ['" + host + "']\n"
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	n := len(p.Rules)
	if errs := l.LoadUser(p); len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if len(p.Rules) != n+1 || p.Rules[n].ID != "mine-plain" || p.Rules[n].Paths[0] != host {
		t.Fatalf("rules = %d", len(p.Rules))
	}
}

func TestProjectFolderNamesAreCheckedForEachSystem(t *testing.T) {
	// Windows and Linux both protect .git. A name that is Protected on one system only is refused too.
	for _, os := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		_, err := parseFor(t, os, "projects:\n  - id: p\n    marker: a.txt\n    dirs: ['.git']\n    category: build\n")
		wantErr(t, string(os), err, "Protected")
	}
	for _, os := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		if _, err := parseFor(t, os, "projects:\n  - id: p\n    marker: a.txt\n    dirs: [target, 'build*']\n    category: build\n"); err != nil {
			t.Errorf("%s: %v", os, err)
		}
	}
}

func TestChecksDocumentHasSystemColumn(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "checks.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := strings.Split(line, "|")
		id, system := strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])
		if id == "id" {
			if system != "system" {
				t.Errorf("the second column is %q, want system", system)
			}
			continue
		}
		rows++
		if system != "windows" && system != "darwin" && system != "linux" {
			t.Errorf("check %s: system %q", id, system)
		}
	}
	if rows == 0 {
		t.Error("no check row")
	}
}
