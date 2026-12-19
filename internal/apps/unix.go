package apps

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"ravager/internal/env"
)

// The limits of the readers of macOS and Linux.
const (
	// MaxEntries is the largest number of entries that Ravager reads from one folder.
	MaxEntries = 20000
	// MaxFileSize is the largest file that Ravager reads (a .desktop file or an Info.plist).
	MaxFileSize = 1 << 20
)

// entryLimit is MaxEntries. A test makes it smaller.
var entryLimit = MaxEntries

// Roots are the folders and the data that the sources of macOS and Linux read. RootsFor makes them for the real
// system. A test points them into a temporary folder.
type Roots struct {
	OS env.OS
	// AppFolders are the folders of the set apps.
	AppFolders []string
	// PathDirs are the folders of PATH.
	PathDirs []string
	// ReceiptsDir is /var/db/receipts (macOS).
	ReceiptsDir string
	// DpkgInfoDir is /var/lib/dpkg/info (Linux).
	DpkgInfoDir string
	// PacmanLocalDir is /var/lib/pacman/local (Linux).
	PacmanLocalDir string
	// DesktopDirs are the applications folders of the desktop files (Linux).
	DesktopDirs []string
	// RPMNames are the package names that rpm gave (Linux). RPMFailed is true when rpm was there and failed.
	RPMNames  []string
	RPMFailed bool
}

// RootsFor makes the roots of the system of an environment. It reads the variables PATH and XDG_DATA_DIRS and
// the folder sets through the environment. It does not read the disk.
func RootsFor(e env.Env) *Roots {
	r := &Roots{OS: e.OS(), AppFolders: nonEmpty(e.Folders(env.SetApps)), PathDirs: UnixPathList(e.Getenv("PATH"))}
	switch r.OS {
	case env.Darwin:
		r.ReceiptsDir = "/var/db/receipts"
	case env.Linux:
		r.DpkgInfoDir = "/var/lib/dpkg/info"
		r.PacmanLocalDir = "/var/lib/pacman/local"
		r.DesktopDirs = DesktopDirs(e.Folder(env.Data), e.Getenv("XDG_DATA_DIRS"))
	}
	return r
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// UnixPathList splits a list of folders (PATH) at the colons. It keeps only absolute folders, one time each.
func UnixPathList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ":") {
		if !strings.HasPrefix(p, "/") {
			continue
		}
		p = path.Clean(p)
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// DesktopDirs gives the applications folders of the desktop files: the folder of the user, then the folders of
// XDG_DATA_DIRS (the default is /usr/local/share:/usr/share), and the export folders of Flatpak and snap. Each
// one is the folder "applications" of a data folder.
func DesktopDirs(dataHome, dataDirs string) []string {
	var bases []string
	if dataHome != "" {
		bases = append(bases, dataHome)
	}
	if strings.TrimSpace(dataDirs) == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	bases = append(bases, UnixPathList(dataDirs)...)
	bases = append(bases, "/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop")
	if dataHome != "" {
		bases = append(bases, path.Join(dataHome, "flatpak/exports/share"))
	}
	var out []string
	seen := map[string]bool{}
	for _, b := range bases {
		d := path.Join(b, "applications")
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// fillUnix adds the evidence names of macOS or Linux. A folder that does not exist gives nothing. A folder
// that cannot be read, a list that is too long and a failed rpm mark the evidence as failed.
func fillUnix(ev *Evidence, r *Roots) {
	switch r.OS {
	case env.Darwin:
		fillDarwin(ev, r)
	case env.Linux:
		fillLinux(ev, r)
	}
}

// listDir reads at most MaxEntries entries of a folder: names and types only. It does not follow a link to an
// entry. When the folder has more entries, truncated is true.
func listDir(dir string) (ents []os.DirEntry, truncated bool, err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	ents, err = f.ReadDir(entryLimit + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if len(ents) > entryLimit {
		ents, truncated = ents[:entryLimit], true
	}
	return ents, truncated, err
}

// list reads a folder for the evidence. A missing folder is not a failure. With critical, any other error is a
// failure. A truncated list is always a failure, because the evidence is not complete.
func (ev *Evidence) list(dir string, critical bool) []os.DirEntry {
	ents, trunc, err := listDir(dir)
	if trunc {
		ev.failed = true
	}
	if err != nil && critical && !errors.Is(err, fs.ErrNotExist) {
		ev.failed = true
	}
	return ents
}

// readSmallFile reads a regular file of at most MaxFileSize bytes. It does not follow a link.
func readSmallFile(p string) ([]byte, bool) {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > MaxFileSize {
		return nil, false
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil || len(data) > MaxFileSize {
		return nil, false
	}
	return data, true
}

// cutSuffixFold removes a suffix when the name ends with it. The case is not important.
func cutSuffixFold(name, suffix string) (string, bool) {
	if len(name) >= len(suffix) && strings.EqualFold(name[len(name)-len(suffix):], suffix) {
		return name[:len(name)-len(suffix)], true
	}
	return name, false
}

// hidden tells if a name starts with a dot.
func hidden(name string) bool { return strings.HasPrefix(name, ".") }

// addPathDirs adds the file names of the folders of PATH. A folder that cannot be read gives nothing.
func addPathDirs(ev *Evidence, dirs []string) {
	for _, d := range dirs {
		for _, ent := range ev.list(d, false) {
			if n := ent.Name(); !hidden(n) {
				ev.Add(n)
			}
		}
	}
}

// fillDarwin reads the app folders, the receipts and PATH.
func fillDarwin(ev *Evidence, r *Roots) {
	for _, root := range r.AppFolders {
		maxLevel := 1
		if filepath.Base(root) == "Caskroom" {
			maxLevel = 2 // Caskroom/<cask>/<version>/<name>.app
		}
		darwinWalk(ev, root, 0, maxLevel)
	}
	if r.ReceiptsDir != "" {
		for _, ent := range ev.list(r.ReceiptsDir, true) {
			if id := ReceiptID(ent.Name()); id != "" {
				addID(ev, id)
			}
		}
	}
	addPathDirs(ev, r.PathDirs)
}

// darwinWalk adds the names of the folders in dir and of the bundles *.app. It goes into a folder (not into a
// bundle, and not into a link) down to maxLevel levels below the root.
func darwinWalk(ev *Evidence, dir string, level, maxLevel int) {
	for _, ent := range ev.list(dir, level == 0) {
		name := ent.Name()
		link := ent.Type()&fs.ModeSymlink != 0
		isDir := ent.IsDir()
		if hidden(name) || (!isDir && !link) {
			continue
		}
		full := filepath.Join(dir, name)
		if base, ok := cutSuffixFold(name, ".app"); ok {
			ev.AddWords(base)
			ev.main++
			if isDir {
				addBundle(ev, full)
			}
			continue
		}
		if !isVersionName(name) {
			ev.AddWords(name)
			ev.main++
		}
		if isDir && level < maxLevel {
			darwinWalk(ev, full, level+1, maxLevel)
		}
	}
}

// addBundle adds the names of Contents/Info.plist of an app bundle. A missing or bad file gives nothing.
func addBundle(ev *Evidence, bundle string) {
	contents := filepath.Join(bundle, "Contents")
	if fi, err := os.Lstat(contents); err != nil || !fi.IsDir() {
		return
	}
	data, ok := readSmallFile(filepath.Join(contents, "Info.plist"))
	if !ok {
		return
	}
	addPlist(ev, ParsePlist(data))
}

// addPlist adds the names of an Info.plist.
func addPlist(ev *Evidence, p Plist) {
	addID(ev, p.Identifier)
	ev.AddWords(p.Name)
	ev.AddWords(p.DisplayName)
	ev.Add(p.Executable)
}

// fillLinux reads the app folders, the package lists, the desktop entries and PATH.
func fillLinux(ev *Evidence, r *Roots) {
	for _, root := range r.AppFolders {
		isSnap := filepath.Base(root) == "snap"
		for _, ent := range ev.list(root, true) {
			name := ent.Name()
			if hidden(name) || (isSnap && (name == "bin" || name == "README")) {
				continue
			}
			addID(ev, trimAppImage(name))
			ev.main++
		}
	}
	if r.DpkgInfoDir != "" {
		for _, ent := range ev.list(r.DpkgInfoDir, true) {
			if n := DpkgListName(ent.Name()); n != "" {
				ev.AddWords(n)
				ev.main++
			}
		}
	}
	if r.PacmanLocalDir != "" {
		for _, ent := range ev.list(r.PacmanLocalDir, true) {
			if ent.IsDir() && !hidden(ent.Name()) {
				ev.AddWords(PacmanName(ent.Name()))
				ev.main++
			}
		}
	}
	for _, n := range r.RPMNames {
		ev.AddWords(n)
		ev.main++
	}
	if r.RPMFailed {
		ev.failed = true
	}
	for _, dir := range r.DesktopDirs {
		for _, ent := range ev.list(dir, true) {
			id, ok := strings.CutSuffix(ent.Name(), ".desktop")
			if !ok || hidden(id) {
				continue
			}
			addID(ev, id)
			ev.main++
			if data, ok := readSmallFile(filepath.Join(dir, ent.Name())); ok {
				addDesktop(ev, ParseDesktop(data))
			}
		}
	}
	addPathDirs(ev, r.PathDirs)
}

// addDesktop adds the Name and the programs of a desktop entry.
func addDesktop(ev *Evidence, d Desktop) {
	ev.AddWords(d.Name)
	for _, cmd := range []string{d.Exec, d.TryExec} {
		for _, p := range ExecPrograms(cmd) {
			ev.Add(p)
			ev.Add(trimAppImage(p))
		}
	}
}
