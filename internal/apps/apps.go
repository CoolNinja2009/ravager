// Package apps tells which apps are on the PC and which processes run (DESIGN.md section 4). It only reads: it
// never starts or stops a process and it never writes to the registry.
//
// The installed apps are a list of evidence names. A name shows that an app is installed: a name of an
// Uninstall entry, a Store package, a folder of the program folders, or a process that runs. The orphan
// detector and the installer detector ask the list with Match.
package apps

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"ravager/internal/env"
)

// Uninstall is one entry of an Uninstall key of the registry.
type Uninstall struct {
	DisplayName     string
	Publisher       string
	InstallLocation string
	DisplayIcon     string
	UninstallString string
}

// Sources are the data of the registry. ReadSources reads them; a test makes them.
type Sources struct {
	Uninstall []Uninstall
	// PackageKeys are the key names of the Store package repository (full package names).
	PackageKeys []string
	// Roots are the folders and the data of macOS and Linux (unix.go). It is nil on Windows and in a test that
	// needs no evidence from the disk.
	Roots *Roots
}

// item is one evidence name.
type item struct {
	norm string // lower case, letters and digits only
	raw  string // the name as the source gives it, for the output
}

// Evidence is the list of evidence names.
type Evidence struct {
	names []item
	words []item // the words of DisplayName and Publisher
	seen  map[string]bool
	// main counts the names of the main sources of macOS and Linux (app folders, package lists, desktop
	// entries). failed is true when such a source could not be read in full.
	main   int
	failed bool
}

// MinContain is the length that the shorter name needs for a match by containment.
const MinContain = 5

// minWord is the length that a word of a DisplayName or a Publisher needs.
const minWord = 3

// Norm makes a name comparable: lower case, letters and digits only.
func Norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MatchNorm tells if two normalised names match: they are equal, or one contains the other and the shorter one
// has MinContain or more characters.
func MatchNorm(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	short, long := a, b
	if len([]rune(short)) > len([]rune(long)) {
		short, long = long, short
	}
	return len([]rune(short)) >= MinContain && strings.Contains(long, short)
}

// FullName tells if a folder has the complete name of an app, without its version: "Discord" for "Discord 1.0.9". The
// folder can leave out the first words, which often name the publisher, when two words or more stay: "Photo Tool" for
// "Contoso Photo Tool 3.1". One word of a longer name is not enough: "Android" for "Android Studio" also holds the SDK
// that other tools use.
func FullName(folder, app string) bool {
	f := Norm(folder)
	if len([]rune(f)) < minWord {
		return false
	}
	var words []string
	for _, w := range strings.Fields(app) {
		if n := Norm(w); n != "" {
			words = append(words, n)
		}
	}
	for len(words) > 1 && versionWord(words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	for i := range words {
		if (i == 0 || len(words)-i >= 2) && strings.Join(words[i:], "") == f {
			return true
		}
	}
	return false
}

// versionWord tells if the last word of a DisplayName is a version, a processor or the kind of the installation.
func versionWord(w string) bool {
	switch w {
	case "x64", "x86", "arm64", "64bit", "32bit", "version", "user", "machine", "enus":
		return true
	}
	return !strings.ContainsFunc(w, unicode.IsLetter)
}

// SameApp tells if a folder has the name of an app: the complete names match (MatchNorm), or the folder has the name of
// one word of the app with 4 or more characters ("Mozilla" for "Mozilla Firefox").
func SameApp(folder, app string) bool {
	f := Norm(folder)
	if len([]rune(f)) < minWord {
		return false
	}
	if MatchNorm(f, Norm(app)) {
		return true
	}
	for _, w := range strings.Fields(app) {
		if n := Norm(w); len([]rune(n)) > minWord && n == f {
			return true
		}
	}
	return false
}

// Add adds an evidence name.
func (ev *Evidence) Add(raw string) {
	n := Norm(raw)
	if n == "" || ev.seen["n|"+n] {
		return
	}
	if ev.seen == nil {
		ev.seen = map[string]bool{}
	}
	ev.seen["n|"+n] = true
	ev.names = append(ev.names, item{n, raw})
}

// AddWords adds a name and each of its words (a DisplayName or a Publisher). A word needs 3 or more letters
// or digits.
func (ev *Evidence) AddWords(raw string) {
	ev.Add(raw)
	for _, w := range strings.FieldsFunc(raw, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		n := Norm(w)
		if len([]rune(n)) < minWord || ev.seen["w|"+n] {
			continue
		}
		if ev.seen == nil {
			ev.seen = map[string]bool{}
		}
		ev.seen["w|"+n] = true
		ev.words = append(ev.words, item{n, raw})
	}
}

// Len gives the number of evidence names and words.
func (ev *Evidence) Len() int { return len(ev.names) + len(ev.words) }

// Match tells if a name (for example a folder name) matches an evidence name or a word of an evidence name. It
// returns the evidence name that matched. When in doubt, the app counts as installed.
func (ev *Evidence) Match(name string) (string, bool) {
	if ev == nil {
		return "", false
	}
	n := Norm(name)
	if n == "" {
		return "", false
	}
	for _, it := range ev.names {
		if MatchNorm(n, it.norm) {
			return it.raw, true
		}
	}
	for _, it := range ev.words {
		if MatchNorm(n, it.norm) {
			return it.raw, true
		}
	}
	return "", false
}

// Build makes the evidence list from the registry data, the folders of the environment and the processes.
func Build(s Sources, e env.Env, procs []string) *Evidence {
	ev := &Evidence{}
	for _, u := range s.Uninstall {
		ev.AddWords(u.DisplayName)
		ev.AddWords(u.Publisher)
		if loc := strings.Trim(strings.TrimSpace(u.InstallLocation), `"\`); loc != "" {
			ev.Add(filepath.Base(loc))
		}
		for _, cmd := range []string{u.DisplayIcon, u.UninstallString} {
			exe, dir := ProgramOf(cmd)
			ev.Add(exe)
			ev.Add(dir)
		}
	}
	for _, k := range s.PackageKeys {
		addPackage(ev, k)
	}
	if la := e.Folder(env.LocalAppData); la != "" {
		for _, n := range dirNames(la + `\Packages`) {
			addPackage(ev, n)
		}
	}
	for _, root := range []string{e.Folder(env.ProgramFiles), e.Folder(env.ProgramFilesX86), programsDir(e)} {
		if root == "" {
			continue
		}
		for _, n := range dirNames(root) {
			ev.Add(n)
			for _, m := range dirNames(env.Join(root, n)) {
				ev.Add(m)
			}
		}
	}
	if s.Roots != nil {
		fillUnix(ev, s.Roots)
	}
	for _, p := range procs {
		ev.Add(strings.TrimSuffix(strings.TrimSuffix(p, ".exe"), ".EXE"))
	}
	return ev
}

// Reliable tells if the evidence is good enough to say that an app is not installed. On Windows it is always
// true (the registry and the program folders are the sources, and a test can give none). On macOS and Linux
// it is true only when a main source gave names and no main source failed. An empty or a failed list must
// never make more orphans (DESIGN.md section 13.8: when in doubt, the app counts as installed).
func Reliable(os env.OS, ev *Evidence) bool {
	if os == env.Windows {
		return true
	}
	return ev != nil && ev.main > 0 && !ev.failed
}

func programsDir(e env.Env) string {
	if la := e.Folder(env.LocalAppData); la != "" {
		return la + `\Programs`
	}
	return ""
}

// addPackage adds a Store package name: the part before the first "_", and its parts split at ".".
func addPackage(ev *Evidence, full string) {
	name, _, _ := strings.Cut(full, "_")
	ev.Add(name)
	for _, p := range strings.Split(name, ".") {
		ev.Add(p)
	}
}

// generic names of programs and folders that say nothing about an app.
var generic = map[string]bool{"msiexec": true, "rundll32": true, "system32": true, "syswow64": true,
	"windows": true, "installer": true, "programfiles": true, "programfilesx86": true, "cmd": true}

// ProgramOf takes the program file name (without the extension) and the name of its folder from a command
// line or an icon path (for example `"C:\App\bin\app.exe" /S` or `C:\App\app.exe,0`). Generic names (msiexec,
// system32 and others) give an empty string.
func ProgramOf(cmd string) (exe, dir string) {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return "", ""
	}
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : i+1]
		}
	} else if i := strings.Index(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4]
	} else if i := strings.IndexAny(s, ", "); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ","); i > strings.LastIndex(s, `\`) {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "/", `\`)
	base := s
	if i := strings.LastIndex(s, `\`); i >= 0 {
		base = s[i+1:]
		parent := s[:i]
		if j := strings.LastIndex(parent, `\`); j >= 0 {
			dir = parent[j+1:]
		}
	}
	exe = strings.TrimSuffix(base, filepath.Ext(base))
	if generic[Norm(exe)] {
		exe = ""
	}
	if generic[Norm(dir)] || strings.HasSuffix(dir, ":") {
		dir = ""
	}
	return exe, dir
}

// dirNames lists the names of the folders directly in a folder (no reparse point). An error gives nothing.
func dirNames(dir string) []string {
	des, err := os.ReadDir(env.Long(dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, de := range des {
		if de.IsDir() && de.Type()&os.ModeSymlink == 0 {
			out = append(out, de.Name())
		}
	}
	return out
}
