//go:build darwin || linux

package env

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// resolveLinks resolves the symbolic links of each folder of a layout one time. A folder that does not exist
// keeps its cleaned path.
func resolveLinks(l Layout) Layout {
	seen := map[string]string{}
	return l.resolve(func(p string) string {
		if r, ok := seen[p]; ok {
			return r
		}
		r := filepath.Clean(p)
		if e, err := filepath.EvalSymlinks(r); err == nil {
			r = e
		}
		seen[p] = r
		return r
	})
}

// realLastAccess is true on macOS and Linux. The reader decides for each volume if the access time is a sign
// of use.
func realLastAccess() bool { return true }

// Canonical makes a path that the user types absolute, and resolves the symbolic links of its parent folder.
// The last name stays as typed: if it is a link, the scan reports it and does not enter it. When the parent
// folder does not exist, Canonical returns the cleaned absolute path.
func Canonical(p string) (string, error) {
	a, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	a = filepath.Clean(a)
	dir, name := filepath.Split(a)
	if name == "" {
		return a, nil
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return a, nil
		}
		return "", err
	}
	return filepath.Join(d, name), nil
}

// getenv reads a variable of the process for the layout.
func getenv(name string) string { return os.Getenv(name) }

// resolvedHomeGetenv is getenv, but it gives the real path of HOME with the symbolic links resolved. The layout
// then sees the real path (for example /var/home/u when /home is a link to /var/home). When the links cannot be
// resolved, HOME stays as it is.
func resolvedHomeGetenv(name string) string {
	v := getenv(name)
	if name == "HOME" && v != "" && filepath.IsAbs(v) {
		if r, err := filepath.EvalSymlinks(v); err == nil {
			return r
		}
	}
	return v
}
