package env

import (
	"strings"
	"unicode/utf8"
)

const longPrefix = `\\?\`
const longUNC = `\\?\UNC\`

// host is the path style of the program.
var host = StyleOf(Host)

// Long gives the form of a path that the file functions use inside the program. On Windows it has the
// prefix \\?\, so a path longer than 260 characters works. The path is cleaned first, because the prefix
// turns off the clean up of Windows. On macOS and Linux it returns the cleaned path.
func Long(p string) string {
	if Host != Windows {
		return host.Clean(p)
	}
	p = host.Clean(p)
	if strings.HasPrefix(p, `\\`) {
		return longUNC + p[2:]
	}
	if len(p) >= 3 && p[1] == ':' && p[2] == '\\' {
		return longPrefix + p
	}
	return p
}

// Short removes the prefix \\?\ from a path. Use it for all output. On macOS and Linux it returns the path
// unchanged.
func Short(p string) string { return host.Short(p) }

// shortWin removes the prefix \\?\ on each host. The style of windows uses it.
func shortWin(p string) string {
	switch {
	case strings.HasPrefix(p, longUNC):
		return `\\` + p[len(longUNC):]
	case strings.HasPrefix(p, longPrefix):
		return p[len(longPrefix):]
	}
	return p
}

// Key gives the form of a path that programs compare, in the style of the host (Style.Key).
func Key(p string) string { return host.Key(p) }

// NameKey gives the form of one name that code compares, in the style of the host (Style.NameKey).
func NameKey(name string) string { return host.NameKey(name) }

// Join joins a folder and a name with the separator of the host. It does not clean the result.
func Join(dir, name string) string { return host.Join(dir, name) }

// Within is true when path is the same as root or is below it (style of the host).
func Within(path, root string) bool { return host.Within(path, root) }

// Strictly is true when path is below root (and not equal to it). Both are keys or paths.
func Strictly(path, root string) bool { return host.Strictly(path, root) }

// Segments splits a path into the names after the volume (style of the host). "C:\a\b" gives [a b].
func Segments(p string) []string { return host.Segments(p) }

// IsAbs is true for an absolute path of the host.
func IsAbs(p string) bool { return host.IsAbs(p) }

// HasWild is true when s has a wildcard.
func HasWild(s string) bool { return strings.ContainsAny(s, "*?") }

// MatchName matches one name with a pattern in the style of the host. The wildcards are * (any run) and ?
// (one character). The case is not important on Windows and macOS, and it is important on Linux.
func MatchName(pattern, name string) bool { return host.MatchName(pattern, name) }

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
