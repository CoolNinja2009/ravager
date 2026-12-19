package apps

import (
	"bytes"
	"strings"
)

// The parsers of package lists. They are pure: they take names and give names.

// maxLines is the largest number of lines that ParseNameLines reads.
const maxLines = 200000

// DpkgListName gives the package name of a file name in /var/lib/dpkg/info: "name.list" or "name:arch.list".
// It gives an empty text for another file.
func DpkgListName(file string) string {
	n, ok := strings.CutSuffix(file, ".list")
	if !ok {
		return ""
	}
	if i := strings.IndexByte(n, ':'); i >= 0 {
		n = n[:i]
	}
	return n
}

// PacmanName gives the package name of a folder name in /var/lib/pacman/local. The form is
// "name-version-release", and the version can have a dash only in the name. A name with fewer than 3 parts
// stays as it is.
func PacmanName(dir string) string {
	parts := strings.Split(dir, "-")
	if len(parts) < 3 {
		return dir
	}
	return strings.Join(parts[:len(parts)-2], "-")
}

// ReceiptID gives the package id of a file name in /var/db/receipts: "id.bom" or "id.plist". It gives an empty
// text for another file.
func ReceiptID(file string) string {
	for _, ext := range []string{".bom", ".plist"} {
		if n, ok := strings.CutSuffix(file, ext); ok {
			return n
		}
	}
	return ""
}

// ParseNameLines reads the output of "rpm -qa --qf '%{NAME}\n'": one name for each line. It skips empty lines
// and the text "(none)", and it reads at most maxLines lines.
func ParseNameLines(out []byte) []string {
	var names []string
	for i, line := range bytes.Split(out, []byte("\n")) {
		if i >= maxLines {
			break
		}
		s := strings.TrimSpace(string(line))
		if s == "" || s == "(none)" {
			continue
		}
		names = append(names, s)
	}
	return names
}

// IDParts gives the parts of an identifier between the dots ("org.mozilla.firefox" gives org, mozilla and
// firefox). An identifier with no dot gives no part.
func IDParts(id string) []string {
	if !strings.Contains(id, ".") {
		return nil
	}
	var out []string
	for _, p := range strings.Split(id, ".") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// addID adds an identifier (a bundle id, a Flatpak app id or a package id): the whole text, its words and each
// part between the dots.
func addID(ev *Evidence, id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	ev.AddWords(id)
	for _, p := range IDParts(id) {
		if !isVersionName(p) {
			ev.Add(p)
		}
	}
}

// isVersionName tells if a folder name is only digits and dots (a version folder such as 1.21.4).
func isVersionName(n string) bool {
	if n == "" {
		return false
	}
	for _, r := range n {
		if r != '.' && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
