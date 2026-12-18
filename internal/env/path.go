package env

import (
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

const longPrefix = `\\?\`
const longUNC = `\\?\UNC\`

// Long gives the form of a path that the file functions use inside the program. On Windows it has the
// prefix \\?\, so a path longer than 260 characters works. The path is cleaned first, because the prefix
// turns off the clean up of Windows.
func Long(p string) string {
	if runtime.GOOS != "windows" {
		return filepath.Clean(p)
	}
	p = filepath.Clean(Short(p))
	if strings.HasPrefix(p, `\\`) {
		return longUNC + p[2:]
	}
	if len(p) >= 3 && p[1] == ':' && p[2] == '\\' {
		return longPrefix + p
	}
	return p
}

// Short removes the prefix \\?\ from a path. Use it for all output.
func Short(p string) string {
	switch {
	case strings.HasPrefix(p, longUNC):
		return `\\` + p[len(longUNC):]
	case strings.HasPrefix(p, longPrefix):
		return p[len(longPrefix):]
	}
	return p
}

// Key gives the form of a path that programs compare: no prefix, cleaned, and lower case on Windows.
func Key(p string) string {
	k := filepath.Clean(Short(p))
	if runtime.GOOS == "windows" {
		k = strings.ToLower(k)
	}
	return k
}

// Join joins a folder and a name with one separator. It does not clean the result.
func Join(dir, name string) string {
	sep := string(filepath.Separator)
	if strings.HasSuffix(dir, sep) {
		return dir + name
	}
	return dir + sep + name
}

// Within is true when path is the same as root or is below it.
func Within(path, root string) bool {
	k, r := Key(path), Key(root)
	return k == r || Strictly(k, r)
}

// Strictly is true when path is below root (and not equal to it). Both are keys or paths.
func Strictly(path, root string) bool {
	k, r := Key(path), Key(root)
	sep := string(filepath.Separator)
	if !strings.HasSuffix(r, sep) {
		r += sep
	}
	return len(k) > len(r) && strings.HasPrefix(k, r)
}

// Segments splits a path into the names after the volume. "C:\a\b" gives [a b].
func Segments(p string) []string {
	p = Short(p)
	p = p[len(filepath.VolumeName(p)):]
	var out []string
	for _, s := range strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' }) {
		out = append(out, s)
	}
	return out
}

// IsAbs is true for a path with a volume and a root.
func IsAbs(p string) bool { return filepath.IsAbs(Short(p)) }

// HasWild is true when s has a wildcard.
func HasWild(s string) bool { return strings.ContainsAny(s, "*?") }

// MatchName matches one name with a pattern. The wildcards are * (any run) and ? (one character). The
// match ignores the case.
func MatchName(pattern, name string) bool {
	return wild([]rune(strings.ToLower(pattern)), []rune(strings.ToLower(name)))
}

func wild(p, s []rune) bool {
	px, sx := 0, 0
	star, mark := -1, 0
	for sx < len(s) {
		switch {
		case px < len(p) && (p[px] == '?' || p[px] == s[sx]):
			px++
			sx++
		case px < len(p) && p[px] == '*':
			star, mark = px, sx
			px++
		case star >= 0:
			px = star + 1
			mark++
			sx = mark
		default:
			return false
		}
	}
	for px < len(p) && p[px] == '*' {
		px++
	}
	return px == len(p)
}

// ValidName is true when s is a valid name for a path part: not empty, valid UTF-8 and no separator.
func ValidName(s string) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsAny(s, `\/:`) && s != "." && s != ".."
}
