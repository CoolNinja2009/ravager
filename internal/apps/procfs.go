package apps

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The helpers of the process lists of Linux and macOS. They are pure or they read a folder that the caller
// gives, so a test can use a temporary folder.

// ProcNamesLinux gives the names of one process of Linux: the text of comm, the base name of the first text of
// cmdline (up to the first NUL byte), and the base name of the target of the link exe. A text with a space
// also gives the base name of its first word, because a process can write its title in cmdline.
func ProcNamesLinux(comm, cmdline []byte, exe string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if i := bytes.IndexAny(comm, "\x00\n"); i >= 0 {
		comm = comm[:i]
	}
	add(string(comm))
	if i := bytes.IndexByte(cmdline, 0); i >= 0 {
		cmdline = cmdline[:i]
	}
	first := strings.TrimSpace(string(cmdline))
	add(unixBase(first))
	if i := strings.IndexByte(first, ' '); i > 0 {
		add(unixBase(strings.TrimRight(first[:i], ":")))
	}
	add(unixBase(strings.TrimSuffix(exe, " (deleted)")))
	return out
}

// unixBase gives the text after the last slash.
func unixBase(p string) string {
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	return p
}

// isPID tells if a folder name is a process number.
func isPID(n string) bool {
	if n == "" || len(n) > 10 {
		return false
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// readLimited reads at most max bytes of a file (a file of /proc has the size 0, so the size is not known).
func readLimited(p string, max int64) []byte {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, max))
	return b
}

// ScanProc lists the names of the processes in a proc folder (/proc). For each numeric folder it reads comm,
// cmdline and the link exe. A file that it cannot read gives no name (a process of another user has no exe).
// A name is in the list one time.
func ScanProc(root string) []string {
	ents, _, _ := listDir(root)
	var out []string
	seen := map[string]bool{}
	for _, ent := range ents {
		if !isPID(ent.Name()) {
			continue
		}
		dir := filepath.Join(root, ent.Name())
		comm := readLimited(filepath.Join(dir, "comm"), 256)
		cmdline := readLimited(filepath.Join(dir, "cmdline"), 4096)
		exe, _ := os.Readlink(filepath.Join(dir, "exe"))
		for _, n := range ProcNamesLinux(comm, cmdline, exe) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// ParseProcArgs2 gives the program path from the bytes of the sysctl kern.procargs2 of macOS: the first 4 bytes
// are argc, then the program path up to a NUL byte. It gives false for data that is too short or has no path.
func ParseProcArgs2(b []byte) (string, bool) {
	if len(b) <= 4 {
		return "", false
	}
	b = b[4:]
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if len(b) == 0 {
		return "", false
	}
	return string(b), true
}

// CString gives the text of a fixed array up to the first NUL byte.
func CString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// DarwinProcNames gives the names of one process of macOS: the short name p_comm, the base name of the program
// path, and the name X of each folder X.app in the path (for example Foo.app/Contents/MacOS/Foo gives Foo).
func DarwinProcNames(comm, execPath string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(comm)
	if execPath != "" {
		add(unixBase(execPath))
		for _, part := range strings.Split(execPath, "/") {
			if name, ok := cutSuffixFold(part, ".app"); ok {
				add(name)
			}
		}
	}
	return out
}
