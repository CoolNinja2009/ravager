// Package trash is the bin of Linux and macOS: the Trash (DESIGN.md section 13.7). It implements recycle.Bin.
//
// The logic is in this file and has no build tag: it works on the small interface FS and uses the path style
// of the system (env.StyleOf), so the tests on each host run it with a fake FS. The real file operations are in
// ops_unix.go, ops_linux.go and ops_darwin.go.
//
// A move is ONE rename on the same file system that never replaces an entry (recycle.RenameNoReplace). The
// Trash never copies, never deletes a file of the user, never follows a link and never empties a trash
// folder. The only file that it removes is the .trashinfo file that the same move made, when the rename of
// the item failed.
package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"time"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// The type and permission bits of st_mode (sys/stat.h). Linux and macOS use the same values. ops_unix.go
// checks them against golang.org/x/sys/unix when it compiles.
const (
	modeType   = 0xF000 // S_IFMT
	modeDir    = 0x4000 // S_IFDIR
	modeLink   = 0xA000 // S_IFLNK
	modeSticky = 0x200  // S_ISVTX
)

// maxTries is the largest number of names that a move tries in the trash folder. After it, the item stays.
const maxTries = 10000

// Stat is what the Trash reads of an entry. It is read without a follow of a link.
type Stat struct {
	Dev  uint64 // the device number
	Ino  uint64 // the inode number
	Uid  uint32 // the owner
	Mode uint32 // st_mode: the type bits and the permissions
}

// IsDir is true for a folder (not a link to a folder).
func (s Stat) IsDir() bool { return s.Mode&modeType == modeDir }

// IsLink is true for a symbolic link.
func (s Stat) IsLink() bool { return s.Mode&modeType == modeLink }

// Sticky is true when the sticky bit is set.
func (s Stat) Sticky() bool { return s.Mode&modeSticky != 0 }

// MountInfo is the file system that holds a path.
type MountInfo struct {
	Point string // the mount point (the root of the file system)
	Local bool   // the file system is local (not a network file system)
	Type  string // the type of the file system, for the messages
}

// File is a file that the Trash writes (a .trashinfo file).
type File interface {
	Write(b []byte) (int, error)
	Sync() error
	Close() error
}

// FS has the file operations of the Trash. Each operation acts on the entry itself and never follows a link
// as the last part of the path.
type FS interface {
	// Lstat reads an entry without a follow of a link. A missing entry gives an error with fs.ErrNotExist, a
	// refused read an error with fs.ErrPermission.
	Lstat(path string) (Stat, error)
	// Mkdir makes one folder with the mode 0700. An entry that exists gives an error with fs.ErrExist.
	Mkdir(path string) error
	// Create makes a new file with the mode 0600 and exclusive creation (O_EXCL, O_NOFOLLOW). An entry that
	// exists gives an error with fs.ErrExist.
	Create(path string) (File, error)
	// Rename renames an entry with one rename on the same file system. It never replaces an entry
	// (recycle.RenameNoReplace).
	Rename(src, dst string) error
	// Remove removes a file that is not a folder. The Trash calls it only for the .trashinfo file that the
	// same move made.
	Remove(path string) error
	// ReadFile reads a small file without a follow of a link.
	ReadFile(path string) ([]byte, error)
	// Mount gives the file system that holds a path.
	Mount(path string) (MountInfo, error)
}

// move is what the Trash knows of one move, for the check after the move (Record).
type move struct {
	orig      string // the original path
	dev, ino  uint64 // the device number and the inode number of the item before the move
	info      string // Linux: the .trashinfo file
	pathValue string // Linux: the value of Path= in the .trashinfo file
}

// Trash is the Trash of Linux or macOS for the user of an environment.
type Trash struct {
	fs   FS
	sys  env.OS
	st   env.Style
	home string // the home folder
	data string // the data folder (Linux: $XDG_DATA_HOME)
	uid  uint32
	now  func() time.Time

	mu    sync.Mutex
	moves map[string]move // the path in the trash folder -> the move
}

// newTrash makes the Trash of the environment e with the file operations ops, for the user uid.
func newTrash(ops FS, e env.Env, uid uint32) *Trash {
	sys := e.OS()
	return &Trash{fs: ops, sys: sys, st: env.StyleOf(sys), home: e.Folder(env.Home), data: e.Folder(env.Data),
		uid: uid, now: e.Now, moves: map[string]move{}}
}

// noBin keeps an item because the volume has no usable trash folder.
func noBin(format string, a ...any) *recycle.Error {
	return recycle.Keep(recycle.WhyNoBin, fmt.Errorf(format, a...))
}

// place is the trash folder of an item.
type place struct {
	dir    string   // the trash folder
	files  string   // the folder that takes the item: Linux dir/files, macOS dir
	info   string   // Linux: dir/info. macOS: empty
	topdir string   // Linux: the folder that a relative Path starts from. Empty for the home trash
	make   []string // the folders that do not exist yet, in the order to make them
}

// folders gives the folders of the place, in the order to make them.
func (p place) folders() []string {
	if p.info == "" {
		return []string{p.dir}
	}
	return []string{p.dir, p.files, p.info}
}

// system refuses a system that has no Trash of this package.
func (t *Trash) system() error {
	if t.sys != env.Linux && t.sys != env.Darwin {
		return noBin("the Trash is for Linux and macOS, not for %s", t.sys)
	}
	return nil
}

// precheck reads the item. It refuses a link (reparse), a root, and a folder that is the root of another file
// system (mount).
// The engine refuses a link and a mount point before the barriers with the same why codes.
func (t *Trash) precheck(path string) (Stat, error) {
	it, err := t.fs.Lstat(path)
	if err != nil {
		return Stat{}, recycle.Keep(recycle.WhyMoveFailed, err)
	}
	if it.IsLink() {
		return Stat{}, recycle.Keep(recycle.WhyReparse, fmt.Errorf("%s is a link: the Trash does not follow links", path))
	}
	if t.st.IsRoot(path) {
		return Stat{}, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("%s is the root of the system", path))
	}
	ps, err := t.fs.Lstat(t.st.Dir(path))
	if err != nil {
		return Stat{}, recycle.Keep(recycle.WhyMoveFailed, err)
	}
	// The device rule for folders only, as the scanner without the kernel bit does: on overlayfs a regular file
	// can have another device number than its folder and is not a mount point. Such a file does not pass the
	// device check of the trash folder (no_recycle_bin), so it stays too.
	if it.IsDir() && ps.Dev != it.Dev {
		return Stat{}, recycle.Keep(recycle.WhyMount, fmt.Errorf("%s is the root of another file system", path))
	}
	return it, nil
}

// Volume tells what the Trash of the volume of a path can take. It changes nothing. The Trash has no capacity
// limit (NoLimit). Fixed is false for a network file system. NoBin is true when no trash folder is possible,
// and Source tells why.
func (t *Trash) Volume(path string) (recycle.Volume, error) {
	v := recycle.Volume{NoLimit: true}
	if err := t.system(); err != nil {
		return v, err
	}
	path = t.st.Clean(path)
	it, err := t.precheck(path)
	if err != nil {
		return v, err
	}
	p, err := t.locate(path, it)
	var re *recycle.Error
	switch {
	case err == nil:
		v.Fixed, v.Source = true, p.dir
	case errors.As(err, &re) && re.Why == recycle.WhyNotFixed:
		v.Source = re.Err.Error()
	case errors.As(err, &re) && re.Why == recycle.WhyNoBin:
		v.Fixed, v.NoBin, v.Source = true, true, re.Err.Error()
	default:
		return v, err
	}
	return v, nil
}

// PathLimit is 0: the Trash has no limit for the paths in an item, so the fold never runs.
func (t *Trash) PathLimit(path string) int { return 0 }

// Hold is false: one rename cannot delete a file, so the mover makes no hold link.
func (t *Trash) Hold() bool { return false }

// locate finds the trash folder of the item. It only reads. The error is an *recycle.Error: not_fixed_drive
// for a network file system, no_recycle_bin when no trash folder is possible.
func (t *Trash) locate(item string, it Stat) (place, error) {
	m, err := t.fs.Mount(item)
	if err != nil {
		return place{}, noBin("cannot read the file system of %s: %v", item, err)
	}
	if !m.Local {
		return place{}, recycle.Keep(recycle.WhyNotFixed, fmt.Errorf("%s is on a network file system (%s)", item, m.Type))
	}
	var p place
	if t.sys == env.Linux {
		p, err = t.locateLinux(item, it, m)
	} else {
		p, err = t.locateDarwin(item, it, m)
	}
	if err != nil {
		return place{}, err
	}
	if t.st.Within(item, p.dir) || t.st.Within(p.dir, item) {
		return place{}, noBin("the item %s holds the trash folder %s or is in it", item, p.dir)
	}
	// The read of a name in the trash folder must work, else the check after the move cannot see the item
	// (macOS can refuse it without Full Disk Access).
	probe := t.st.Join(p.files, t.st.Base(item))
	if _, err := t.fs.Lstat(probe); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return place{}, t.readRefused(probe, err)
	}
	return p, nil
}

// readRefused keeps an item when the system refuses a read in the trash folder.
func (t *Trash) readRefused(path string, err error) *recycle.Error {
	if t.sys == env.Darwin && errors.Is(err, fs.ErrPermission) {
		return noBin("macOS refused to read %s (%v). Give the terminal Full Disk Access (System Settings, Privacy & Security), then run clean again", path, err)
	}
	return noBin("cannot read %s in the trash folder: %v", path, err)
}

// folder reads a folder of the Trash. exists is false when it is missing. A folder that exists must be a real
// folder (not a link) that the user owns, on the device dev.
func (t *Trash) folder(p string, dev uint64) (exists bool, err error) {
	s, err := t.fs.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, t.readRefused(p, err)
	case s.IsLink():
		return true, noBin("%s is a link", p)
	case !s.IsDir():
		return true, noBin("%s is not a folder", p)
	case s.Uid != t.uid:
		return true, noBin("%s belongs to the user %d, not to the user %d", p, s.Uid, t.uid)
	case s.Dev != dev:
		return true, noBin("%s is on another file system than the item", p)
	}
	return true, nil
}

// topOf gives the mount point of the item from m. It must be on the device of the item: the device number is
// the proof, not the path.
func (t *Trash) topOf(item string, it Stat, m MountInfo) (string, error) {
	top := t.st.Clean(m.Point)
	if top == "" || !t.st.IsAbs(top) || !t.st.Within(item, top) {
		return "", noBin("the mount point %q does not hold %s", m.Point, item)
	}
	ts, err := t.fs.Lstat(top)
	if err != nil {
		return "", noBin("cannot read the mount point %s: %v", top, err)
	}
	if ts.IsLink() || !ts.IsDir() || ts.Dev != it.Dev {
		return "", noBin("the mount point %s is not the file system of %s", top, item)
	}
	return top, nil
}

// locateLinux finds the trash folder of the FreeDesktop.org Trash specification 1.0: the home trash for an item
// on the file system of the home trash, else $topdir/.Trash/$uid or $topdir/.Trash-$uid.
func (t *Trash) locateLinux(item string, it Stat, m MountInfo) (place, error) {
	if t.data == "" {
		return place{}, noBin("the data folder of the user is not known")
	}
	home := t.st.Join(t.data, "Trash")
	// The device of the home trash: of the folder itself, else of the data folder that holds it. When the
	// data folder does not exist either, the home folder tells if the item is on the home file system.
	var hdev uint64
	known := false
	if hs, err := t.fs.Lstat(home); err == nil {
		hdev, known = hs.Dev, true
	} else if errors.Is(err, fs.ErrNotExist) {
		// The home trash is made in the data folder, which must be a real folder.
		if ds, err := t.fs.Lstat(t.data); err == nil && ds.IsDir() && !ds.IsLink() {
			hdev, known = ds.Dev, true
		} else if hs, err := t.fs.Lstat(t.home); err == nil && hs.Dev == it.Dev {
			return place{}, noBin("the data folder %s does not exist or is not a folder", t.data)
		}
	} else {
		return place{}, t.readRefused(home, err)
	}
	if known && hdev == it.Dev {
		return t.linuxPlace(home, "", it.Dev)
	}
	// Another file system: the trash folders of $topdir. Never the home trash: that is a copy and a delete.
	top, err := t.topOf(item, it, m)
	if err != nil {
		return place{}, err
	}
	uid := strconv.FormatUint(uint64(t.uid), 10)
	var reasons []string
	shared := t.st.Join(top, ".Trash")
	ss, err := t.fs.Lstat(shared)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		reasons = append(reasons, fmt.Sprintf("cannot read %s: %v", shared, err))
	case ss.IsLink():
		reasons = append(reasons, shared+" is a link")
	case !ss.IsDir():
		reasons = append(reasons, shared+" is not a folder")
	case !ss.Sticky():
		reasons = append(reasons, shared+" has no sticky bit")
	case ss.Dev != it.Dev:
		reasons = append(reasons, shared+" is on another file system")
	default:
		p, err := t.linuxPlace(t.st.Join(shared, uid), top, it.Dev)
		if err == nil {
			return p, nil
		}
		reasons = append(reasons, reason(err))
	}
	p, err := t.linuxPlace(t.st.Join(top, ".Trash-"+uid), top, it.Dev)
	if err == nil {
		return p, nil
	}
	reasons = append(reasons, reason(err))
	return place{}, noBin("no trash folder on the file system of %s (%s): %s", item, top, strings.Join(reasons, "; "))
}

// reason gives the text of an error without its why code.
func reason(err error) string {
	var re *recycle.Error
	if errors.As(err, &re) && re.Err != nil {
		return re.Err.Error()
	}
	return err.Error()
}

// linuxPlace checks a trash folder of Linux with its folders files and info.
func (t *Trash) linuxPlace(dir, top string, dev uint64) (place, error) {
	p := place{dir: dir, files: t.st.Join(dir, "files"), info: t.st.Join(dir, "info"), topdir: top}
	exists, err := t.folder(dir, dev)
	if err != nil {
		return place{}, err
	}
	if !exists {
		p.make = p.folders()
		return p, nil
	}
	for _, sub := range []string{p.files, p.info} {
		ex, err := t.folder(sub, dev)
		if err != nil {
			return place{}, err
		}
		if !ex {
			p.make = append(p.make, sub)
		}
	}
	return p, nil
}

// locateDarwin finds the Trash of macOS: ~/.Trash for the file system of the home folder, else
// <volume>/.Trashes/<uid> when <volume>/.Trashes exists. Ravager never makes ~/.Trash or .Trashes.
func (t *Trash) locateDarwin(item string, it Stat, m MountInfo) (place, error) {
	if t.home == "" {
		return place{}, noBin("the home folder is not known")
	}
	home := t.st.Join(t.home, ".Trash")
	hs, err := t.fs.Lstat(home)
	switch {
	case err == nil && hs.Dev == it.Dev:
		if _, err := t.folder(home, it.Dev); err != nil {
			return place{}, err
		}
		return place{dir: home, files: home}, nil
	case err == nil:
		// Another volume.
	case errors.Is(err, fs.ErrNotExist):
		if hf, err := t.fs.Lstat(t.home); err == nil && hf.Dev == it.Dev {
			return place{}, noBin("%s does not exist. Ravager does not make it", home)
		}
	default:
		return place{}, t.readRefused(home, err)
	}
	top, err := t.topOf(item, it, m)
	if err != nil {
		return place{}, err
	}
	shared := t.st.Join(top, ".Trashes")
	ss, err := t.fs.Lstat(shared)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return place{}, noBin("%s does not exist. Ravager does not make it", shared)
	case err != nil:
		return place{}, t.readRefused(shared, err)
	case ss.IsLink() || !ss.IsDir():
		return place{}, noBin("%s is not a folder", shared)
	case ss.Dev != it.Dev:
		return place{}, noBin("%s is on another file system", shared)
	}
	dir := t.st.Join(shared, strconv.FormatUint(uint64(t.uid), 10))
	exists, err := t.folder(dir, it.Dev)
	if err != nil {
		return place{}, err
	}
	p := place{dir: dir, files: dir}
	if !exists {
		p.make = []string{dir}
	}
	return p, nil
}

// Move moves one item to the Trash with one rename. It never deletes, never replaces and never copies. An
// item that it cannot move stays where it is (an *recycle.Error that is not fatal).
func (t *Trash) Move(path string) (recycle.Receipt, error) {
	if err := t.system(); err != nil {
		return recycle.Receipt{}, err
	}
	path = t.st.Clean(path)
	it, err := t.precheck(path)
	if err != nil {
		return recycle.Receipt{}, err
	}
	p, err := t.locate(path, it)
	if err != nil {
		return recycle.Receipt{}, err
	}
	for _, d := range p.make {
		if err := t.fs.Mkdir(d); err != nil && !errors.Is(err, fs.ErrExist) {
			return recycle.Receipt{}, noBin("cannot make the trash folder %s: %v", d, err)
		}
	}
	// The folders again, after the make: a real folder of the user on the device of the item.
	for _, d := range p.folders() {
		ex, err := t.folder(d, it.Dev)
		if err != nil {
			return recycle.Receipt{}, err
		}
		if !ex {
			return recycle.Receipt{}, noBin("the trash folder %s does not exist", d)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sys == env.Linux {
		return t.moveLinux(path, it, p)
	}
	return t.moveDarwin(path, it, p)
}

// moveLinux: for each name, the name must be free in files, then the .trashinfo file reserves it (exclusive
// creation). The file is written, synced and closed before the rename. When the rename fails, the Trash
// removes that .trashinfo file (its own file) and the item stays.
func (t *Trash) moveLinux(path string, it Stat, p place) (recycle.Receipt, error) {
	base := t.st.Base(path)
	value := t.pathValue(path, p.topdir)
	text := InfoText(value, t.now())
	for i := 1; i <= maxTries; i++ {
		name := base
		if i > 1 {
			name = base + "." + strconv.Itoa(i)
		}
		dst := t.st.Join(p.files, name)
		if _, err := t.fs.Lstat(dst); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return recycle.Receipt{}, t.readRefused(dst, err)
		}
		info := t.st.Join(p.info, name+".trashinfo")
		f, err := t.fs.Create(info)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("cannot make the info file %s: %w", info, err))
		}
		if err := writeAll(f, text); err != nil {
			return recycle.Receipt{}, t.dropInfo(info, fmt.Errorf("cannot write the info file %s: %w", info, err))
		}
		if err := t.fs.Rename(path, dst); err != nil {
			return recycle.Receipt{}, t.dropInfo(info, fmt.Errorf("cannot rename the item to %s: %w", dst, err))
		}
		t.moves[dst] = move{orig: path, dev: it.Dev, ino: it.Ino, info: info, pathValue: value}
		return recycle.Receipt{BinPath: dst}, nil
	}
	return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("no free name in %s after %d tries", p.files, maxTries))
}

// writeAll writes the text, syncs the file to the disk and closes it.
func writeAll(f File, text string) error {
	if _, err := f.Write([]byte(text)); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// dropInfo removes the .trashinfo file that this move made, after a failure. The item stays.
func (t *Trash) dropInfo(info string, cause error) error {
	if err := t.fs.Remove(info); err != nil {
		return recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("%v. The info file %s cannot be removed: %v", cause, info, err))
	}
	return recycle.Keep(recycle.WhyMoveFailed, cause)
}

// moveDarwin: for each name, the read of the name in the Trash must answer "does not exist". When macOS
// refuses the read, the item stays (no_recycle_bin): the check after the move could not see the Trash.
func (t *Trash) moveDarwin(path string, it Stat, p place) (recycle.Receipt, error) {
	base := t.st.Base(path)
	for i := 1; i <= maxTries; i++ {
		dst := t.st.Join(p.files, DarwinName(base, i))
		_, err := t.fs.Lstat(dst)
		switch {
		case err == nil:
			continue
		case !errors.Is(err, fs.ErrNotExist):
			return recycle.Receipt{}, t.readRefused(dst, err)
		}
		if err := t.fs.Rename(path, dst); err != nil {
			return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("cannot rename the item to %s: %w", dst, err))
		}
		t.moves[dst] = move{orig: path, dev: it.Dev, ino: it.Ino}
		return recycle.Receipt{BinPath: dst}, nil
	}
	return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("no free name in %s after %d tries", p.files, maxTries))
}

// Record is the check after the move: the original path does not exist, and the entry in the trash folder
// has the device number and the inode number of the item before the move. On Linux the .trashinfo file must
// still name the original path. A failed check gives a fatal *recycle.Error that names the path in the Trash.
func (t *Trash) Record(path string, r recycle.Receipt, since time.Time) (bool, error) {
	t.mu.Lock()
	m, ok := t.moves[r.BinPath]
	t.mu.Unlock()
	path = t.st.Clean(path)
	if !ok || r.BinPath == "" || t.st.Key(m.orig) != t.st.Key(path) {
		return false, nil
	}
	after := func(format string, a ...any) (bool, error) {
		return false, recycle.Fatal(recycle.WhyAfterCheck, fmt.Errorf(format, a...))
	}
	if _, err := t.fs.Lstat(path); err == nil {
		return after("the original path %s still exists after the move to %s", path, r.BinPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return after("cannot read the original path %s after the move to %s: %v", path, r.BinPath, err)
	}
	s, err := t.fs.Lstat(r.BinPath)
	if err != nil {
		return after("cannot read %s in the Trash after the move: %v", r.BinPath, err)
	}
	if s.Dev != m.dev || s.Ino != m.ino {
		return after("%s in the Trash is not the item: device %d inode %d, the item had device %d inode %d",
			r.BinPath, s.Dev, s.Ino, m.dev, m.ino)
	}
	if m.info != "" {
		b, err := t.fs.ReadFile(m.info)
		if err != nil {
			return after("cannot read the info file %s of %s: %v", m.info, r.BinPath, err)
		}
		if v, ok := ParseInfoPath(b); !ok || v != m.pathValue {
			return after("the info file %s of %s does not name the original path %s", m.info, r.BinPath, path)
		}
	}
	return true, nil
}

// pathValue gives the value of Path= of the .trashinfo file: the percent-encoded original path, absolute for
// the home trash, relative to $topdir for a trash folder of $topdir.
func (t *Trash) pathValue(path, topdir string) string {
	if topdir == "" {
		return EncodePath(path)
	}
	rel := strings.TrimPrefix(path, topdir)
	rel = strings.TrimPrefix(rel, "/")
	return EncodePath(rel)
}

// EncodePath percent-encodes a path for Path= (RFC 2396 escapes, as the Trash specification says). Each byte
// that is not unreserved (A-Z, a-z, 0-9, "-", ".", "_", "~") and not "/" becomes %XX.
func EncodePath(p string) string {
	const hex = "0123456789ABCDEF"
	var sb strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~', c == '/':
			sb.WriteByte(c)
		default:
			sb.WriteByte('%')
			sb.WriteByte(hex[c>>4])
			sb.WriteByte(hex[c&15])
		}
	}
	return sb.String()
}

// InfoText gives the content of a .trashinfo file. DeletionDate is the local time as YYYY-MM-DDThh:mm:ss.
func InfoText(pathValue string, when time.Time) string {
	return "[Trash Info]\nPath=" + pathValue + "\nDeletionDate=" + when.In(time.Local).Format("2006-01-02T15:04:05") + "\n"
}

// ParseInfoPath reads the value of the first Path= key of a .trashinfo file. The first line must be
// [Trash Info].
func ParseInfoPath(b []byte) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "[Trash Info]" {
		return "", false
	}
	for _, l := range lines[1:] {
		if v, ok := strings.CutPrefix(l, "Path="); ok {
			return v, true
		}
	}
	return "", false
}

// DarwinName gives the name of try i in the Trash of macOS: the name for try 1, else "name i.ext" (the number
// before the extension). A name that starts with a dot and has no other dot has no extension.
func DarwinName(base string, i int) string {
	if i <= 1 {
		return base
	}
	n := strconv.Itoa(i)
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		return base[:dot] + " " + n + base[dot:]
	}
	return base + " " + n
}

// networkTypes are the types of network file systems of Linux (/proc/self/mountinfo). An item on such a file
// system is kept (not_fixed_drive).
var networkTypes = map[string]bool{"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true,
	"ncpfs": true, "afs": true, "ceph": true, "glusterfs": true, "9p": true, "lustre": true, "gpfs": true,
	"davfs": true, "fuse.sshfs": true, "fuse.rclone": true, "fuse.s3fs": true, "fuse.davfs2": true,
	"fuse.glusterfs": true, "fuse.cephfs": true}

// LocalType tells if a file system type of Linux is local.
func LocalType(fsType string) bool { return !networkTypes[fsType] }

// MountFor gives the mount of /proc/self/mountinfo that holds the path: the longest mount point that is the
// path or a folder above it. When two mounts have the same mount point, the later line wins (it is mounted on
// top of the other). The caller must check the device number: the path alone is no proof.
func MountFor(mounts []env.Mount, path string) (env.Mount, bool) {
	st := env.StyleOf(env.Linux)
	best, found := env.Mount{}, false
	for _, m := range mounts {
		if m.Point == "" || !st.Within(path, m.Point) {
			continue
		}
		if !found || len(st.Clean(m.Point)) >= len(st.Clean(best.Point)) {
			best, found = m, true
		}
	}
	return best, found
}
