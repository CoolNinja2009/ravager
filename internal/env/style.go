package env

import (
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// OS names a system. The values are the values of runtime.GOOS.
type OS string

// The systems of Ravager.
const (
	Windows OS = "windows"
	Darwin  OS = "darwin"
	Linux   OS = "linux"
)

// Host is the system of the program.
var Host = OS(runtime.GOOS)

// Style is the path style of one system. All its methods are pure: they do not read the disk. The styles of
// darwin and linux use the package path, so they give the same answers on each host. The style of windows uses
// path/filepath on a Windows host, and a portable version of the same rules on another host.
type Style struct {
	os OS
	// native is true when the style is the style of the host and the host is Windows.
	native bool
}

// StyleOf returns the path style of a system. A system that is not windows or darwin gets the rules of linux.
func StyleOf(os OS) Style {
	return Style{os: os, native: os == Windows && runtime.GOOS == "windows"}
}

// HostStyle is the path style of the host.
func HostStyle() Style { return StyleOf(Host) }

// OS returns the system of the style.
func (s Style) OS() OS { return s.os }

func (s Style) windows() bool { return s.os == Windows }

// Sep returns the separator of the style: `\` on windows, "/" on the other systems.
func (s Style) Sep() string {
	if s.windows() {
		return `\`
	}
	return "/"
}

// Fold is true when the style ignores the case of names (windows and darwin).
func (s Style) Fold() bool { return s.os == Windows || s.os == Darwin }

// isSep tells if c is a separator of the style. Windows accepts `\` and "/".
func (s Style) isSep(c byte) bool {
	if s.windows() {
		return c == '\\' || c == '/'
	}
	return c == '/'
}

// Clean returns the shortest form of a path: no double separators, no "." and no "..". On windows it also
// removes the prefix \\?\ and uses `\` as the separator.
func (s Style) Clean(p string) string {
	switch {
	case s.native:
		return filepath.Clean(shortWin(p))
	case s.windows():
		return winClean(shortWin(p))
	}
	return path.Clean(p)
}

// IsAbs is true for an absolute path. On windows the path needs a volume and a root (or it is a UNC path).
func (s Style) IsAbs(p string) bool {
	switch {
	case s.native:
		return filepath.IsAbs(shortWin(p))
	case s.windows():
		return winIsAbs(shortWin(p))
	}
	return path.IsAbs(p)
}

// Volume returns the volume of a path on windows (for example "C:" or `\\server\share`). On the other systems
// it returns an empty text.
func (s Style) Volume(p string) string {
	switch {
	case s.native:
		return filepath.VolumeName(shortWin(p))
	case s.windows():
		p = shortWin(p)
		return strings.ReplaceAll(p[:winVolumeLen(p)], "/", `\`)
	}
	return ""
}

// Segments splits a path into the names after the volume. `C:\a\b` and "/a/b" give [a b]. On darwin and linux
// only "/" splits: a `\` is a normal character of a name. Segments does not clean the path.
func (s Style) Segments(p string) []string {
	if s.windows() {
		p = shortWin(p)
		p = p[len(s.Volume(p)):]
	}
	out := strings.FieldsFunc(p, func(r rune) bool { return r < 0x80 && s.isSep(byte(r)) })
	if len(out) == 0 {
		return nil
	}
	return out
}

// Join joins a folder and a name with one separator. It does not clean the result.
func (s Style) Join(dir, name string) string {
	sep := s.Sep()
	if strings.HasSuffix(dir, sep) {
		return dir + name
	}
	return dir + sep + name
}

// Base returns the last name of a path. It gives "." for an empty path and the separator for a root.
func (s Style) Base(p string) string {
	switch {
	case s.native:
		return filepath.Base(shortWin(p))
	case s.windows():
		return winBase(shortWin(p))
	}
	return path.Base(p)
}

// Dir returns all of a path except the last name, cleaned.
func (s Style) Dir(p string) string {
	switch {
	case s.native:
		return filepath.Dir(shortWin(p))
	case s.windows():
		return winDir(shortWin(p))
	}
	return path.Dir(p)
}

// Key gives the form of a path that code compares: cleaned, and lower case on windows and darwin. On linux the
// case stays.
func (s Style) Key(p string) string {
	k := s.Clean(p)
	if s.Fold() {
		k = strings.ToLower(k)
	}
	return k
}

// NameKey gives the form of one name that code compares: lower case when the style ignores the case (Fold),
// else the name as it is. Names of rules and detectors are compared in this form.
func (s Style) NameKey(name string) string {
	if s.Fold() {
		return strings.ToLower(name)
	}
	return name
}

// Short removes the prefix \\?\ from a path on windows. On the other systems it returns the path as it is.
func (s Style) Short(p string) string {
	if s.windows() {
		return shortWin(p)
	}
	return p
}

// Within is true when path is the same as root or is below it.
func (s Style) Within(p, root string) bool {
	k, r := s.Key(p), s.Key(root)
	return k == r || s.Strictly(k, r)
}

// Strictly is true when path is below root (and not equal to it). Both are keys or paths.
func (s Style) Strictly(p, root string) bool {
	k, r := s.Key(p), s.Key(root)
	if !strings.HasSuffix(r, s.Sep()) {
		r += s.Sep()
	}
	return len(k) > len(r) && strings.HasPrefix(k, r)
}

// IsRoot is true for the root of a volume: a drive root or a share on windows (`C:\`), "/" on the other
// systems.
func (s Style) IsRoot(p string) bool {
	if !s.windows() {
		return s.Clean(p) == "/"
	}
	k := s.Clean(p)
	vol := s.Volume(k)
	return vol != "" && (k == vol || k == vol+`\`)
}

// MatchName matches one name with a pattern. The wildcards are * (any run) and ? (one character). On windows
// and darwin the case is not important. On linux the case is important.
func (s Style) MatchName(pattern, name string) bool {
	if s.Fold() {
		return MatchFold(pattern, name)
	}
	return wild([]rune(pattern), []rune(name))
}

// MatchFold matches one name with a pattern and never looks at the case, on each system. Protective lists
// (secret names, Protected names, skip names) use it, because this can only protect more.
func MatchFold(pattern, name string) bool {
	return wild([]rune(strings.ToLower(pattern)), []rune(strings.ToLower(name)))
}

// The portable functions below follow the rules of path/filepath on Windows. Ravager uses them when it checks
// paths of Windows on another host. A test on a Windows host compares them with path/filepath.

func winSep(c byte) bool { return c == '\\' || c == '/' }

// winVolumeLen returns the length of the volume: a drive letter ("C:") or a UNC prefix (`\\server\share`).
func winVolumeLen(p string) int {
	switch {
	case len(p) >= 2 && p[1] == ':':
		return 2
	case len(p) >= 2 && winSep(p[0]) && winSep(p[1]):
		n := 0
		for i := 2; i < len(p); i++ {
			if winSep(p[i]) {
				n++
				if n == 2 {
					return i
				}
			}
		}
		return len(p)
	}
	return 0
}

func winIsAbs(p string) bool {
	l := winVolumeLen(p)
	if l == 0 {
		return false
	}
	if winSep(p[0]) && winSep(p[1]) {
		return true
	}
	return l < len(p) && winSep(p[l])
}

func winClean(p string) string {
	vl := winVolumeLen(p)
	vol := strings.ReplaceAll(p[:vl], "/", `\`)
	rest := p[vl:]
	if rest == "" {
		if vl > 1 && winSep(p[0]) && winSep(p[1]) {
			return vol
		}
		return p + "."
	}
	rooted := winSep(rest[0])
	var names []string
	for _, n := range strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' || r == '/' }) {
		switch {
		case n == ".":
		case n == "..":
			switch {
			case len(names) > 0 && names[len(names)-1] != "..":
				names = names[:len(names)-1]
			case !rooted:
				names = append(names, "..")
			}
		default:
			names = append(names, n)
		}
	}
	out := strings.Join(names, `\`)
	if rooted {
		return vol + `\` + out
	}
	if out == "" {
		return vol + "."
	}
	if vol == "" && strings.ContainsRune(names[0], ':') {
		// A relative path such as a\..\c: must not turn into the volume c:.
		out = `.\` + out
	}
	return vol + out
}

func winBase(p string) string {
	if p == "" {
		return "."
	}
	for len(p) > 0 && winSep(p[len(p)-1]) {
		p = p[:len(p)-1]
	}
	p = p[winVolumeLen(p):]
	i := len(p) - 1
	for i >= 0 && !winSep(p[i]) {
		i--
	}
	if i >= 0 {
		p = p[i+1:]
	}
	if p == "" {
		return `\`
	}
	return p
}

func winDir(p string) string {
	vl := winVolumeLen(p)
	vol := strings.ReplaceAll(p[:vl], "/", `\`)
	i := len(p) - 1
	for i >= vl && !winSep(p[i]) {
		i--
	}
	dir := winClean(p[vl : i+1])
	if dir == "." && vl > 2 {
		return vol
	}
	return vol + dir
}
