package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"
	"time"

	"ravager/internal/env"
)

// The tests of this package run on each host. They use a fake FS in memory with the paths of Linux or macOS,
// so they never touch a real file, a real Trash or the Recycle Bin.

// errXDev is the error of a rename to another file system in the fake.
var errXDev = errors.New("invalid cross-device link (EXDEV)")

type fentry struct {
	st   Stat
	data []byte
}

// fakeFS is a file system in memory. The keys are clean paths of Linux style ("/" separators).
type fakeFS struct {
	t       *testing.T
	e       map[string]*fentry
	nextIno uint64
	mounts  map[string]MountInfo // mount point -> info; the longest point that holds a path wins

	// Errors for one operation on one path.
	lstatErr  map[string]error
	mkdirErr  map[string]error
	createErr map[string]error
	renameErr error
	removeErr error
	readErr   error
	writeErr  error
	syncErr   error
	// afterRename runs after a rename that worked (a test can spoil the result).
	afterRename func(src, dst string)

	log     []string // the operations that change the fake, in order
	created []string // the files that Create made
	removed []string // the files that Remove removed
}

func newFakeFS(t *testing.T) *fakeFS {
	f := &fakeFS{t: t, e: map[string]*fentry{}, nextIno: 100, mounts: map[string]MountInfo{},
		lstatErr: map[string]error{}, mkdirErr: map[string]error{}, createErr: map[string]error{}}
	f.dir("/", 1, 0)
	f.mounts["/"] = MountInfo{Point: "/", Local: true, Type: "ext4"}
	return f
}

func clean(p string) string { return env.StyleOf(env.Linux).Clean(p) }

func parentOf(p string) string { return env.StyleOf(env.Linux).Dir(p) }

// dir makes a folder with the device dev and the owner uid (the folders above it get the same device when
// they are missing).
func (f *fakeFS) dir(p string, dev uint64, uid uint32) {
	p = clean(p)
	if p != "/" {
		if _, ok := f.e[parentOf(p)]; !ok {
			f.dir(parentOf(p), dev, uid)
		}
	}
	f.nextIno++
	f.e[p] = &fentry{st: Stat{Dev: dev, Ino: f.nextIno, Uid: uid, Mode: modeDir | 0o755}}
}

func (f *fakeFS) file(p string, dev uint64, uid uint32, data string) {
	p = clean(p)
	if _, ok := f.e[parentOf(p)]; !ok {
		f.dir(parentOf(p), dev, uid)
	}
	f.nextIno++
	f.e[p] = &fentry{st: Stat{Dev: dev, Ino: f.nextIno, Uid: uid, Mode: 0x8000 | 0o644}, data: []byte(data)}
}

func (f *fakeFS) link(p string, dev uint64, uid uint32) {
	p = clean(p)
	f.nextIno++
	f.e[p] = &fentry{st: Stat{Dev: dev, Ino: f.nextIno, Uid: uid, Mode: modeLink | 0o777}}
}

func (f *fakeFS) Lstat(p string) (Stat, error) {
	p = clean(p)
	if err := f.lstatErr[p]; err != nil {
		return Stat{}, &fs.PathError{Op: "lstat", Path: p, Err: err}
	}
	// A link above the path: the fake does not follow it.
	for q := parentOf(p); q != "/"; q = parentOf(q) {
		if e, ok := f.e[q]; ok && e.st.IsLink() {
			return Stat{}, &fs.PathError{Op: "lstat", Path: p, Err: errors.New("a link is above the path in the fake")}
		}
		if q == parentOf(q) {
			break
		}
	}
	e, ok := f.e[p]
	if !ok {
		return Stat{}, &fs.PathError{Op: "lstat", Path: p, Err: fs.ErrNotExist}
	}
	return e.st, nil
}

func (f *fakeFS) Mkdir(p string) error {
	p = clean(p)
	if err := f.mkdirErr[p]; err != nil {
		return &fs.PathError{Op: "mkdir", Path: p, Err: err}
	}
	if _, ok := f.e[p]; ok {
		return &fs.PathError{Op: "mkdir", Path: p, Err: fs.ErrExist}
	}
	par, ok := f.e[parentOf(p)]
	if !ok || !par.st.IsDir() {
		return &fs.PathError{Op: "mkdir", Path: p, Err: fs.ErrNotExist}
	}
	f.nextIno++
	f.e[p] = &fentry{st: Stat{Dev: par.st.Dev, Ino: f.nextIno, Uid: testUID, Mode: modeDir | 0o700}}
	f.log = append(f.log, "mkdir "+p)
	return nil
}

type fakeFile struct {
	f    *fakeFS
	p    string
	buf  []byte
	done bool
}

func (w *fakeFile) Write(b []byte) (int, error) {
	if w.f.writeErr != nil {
		return 0, w.f.writeErr
	}
	w.buf = append(w.buf, b...)
	w.f.log = append(w.f.log, "write "+w.p)
	return len(b), nil
}

func (w *fakeFile) Sync() error {
	if w.f.syncErr != nil {
		return w.f.syncErr
	}
	w.f.e[w.p].data = append([]byte(nil), w.buf...)
	w.f.log = append(w.f.log, "sync "+w.p)
	return nil
}

func (w *fakeFile) Close() error {
	if !w.done {
		w.done = true
		w.f.log = append(w.f.log, "close "+w.p)
	}
	return nil
}

func (f *fakeFS) Create(p string) (File, error) {
	p = clean(p)
	if err := f.createErr[p]; err != nil {
		return nil, &fs.PathError{Op: "open", Path: p, Err: err}
	}
	if _, ok := f.e[p]; ok {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrExist}
	}
	par, ok := f.e[parentOf(p)]
	if !ok || !par.st.IsDir() {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	f.nextIno++
	f.e[p] = &fentry{st: Stat{Dev: par.st.Dev, Ino: f.nextIno, Uid: testUID, Mode: 0x8000 | 0o600}}
	f.log = append(f.log, "create "+p)
	f.created = append(f.created, p)
	return &fakeFile{f: f, p: p}, nil
}

// Rename moves an entry and all entries below it. It never replaces an entry, and it refuses another device.
func (f *fakeFS) Rename(src, dst string) error {
	src, dst = clean(src), clean(dst)
	if f.renameErr != nil {
		return &fs.PathError{Op: "rename", Path: src, Err: f.renameErr}
	}
	se, ok := f.e[src]
	if !ok {
		return &fs.PathError{Op: "rename", Path: src, Err: fs.ErrNotExist}
	}
	if _, ok := f.e[dst]; ok {
		return &fs.PathError{Op: "rename", Path: dst, Err: fs.ErrExist}
	}
	par, ok := f.e[parentOf(dst)]
	if !ok || !par.st.IsDir() {
		return &fs.PathError{Op: "rename", Path: dst, Err: fs.ErrNotExist}
	}
	if par.st.Dev != se.st.Dev {
		return &fs.PathError{Op: "rename", Path: dst, Err: errXDev}
	}
	for p, e := range f.e {
		if p == src || strings.HasPrefix(p, src+"/") {
			delete(f.e, p)
			f.e[dst+p[len(src):]] = e
		}
	}
	f.log = append(f.log, "rename "+src+" "+dst)
	if f.afterRename != nil {
		f.afterRename(src, dst)
	}
	return nil
}

func (f *fakeFS) Remove(p string) error {
	p = clean(p)
	if f.removeErr != nil {
		return &fs.PathError{Op: "unlink", Path: p, Err: f.removeErr}
	}
	e, ok := f.e[p]
	if !ok {
		return &fs.PathError{Op: "unlink", Path: p, Err: fs.ErrNotExist}
	}
	if e.st.IsDir() {
		f.t.Errorf("the Trash removed the folder %s", p)
		return errors.New("is a folder")
	}
	delete(f.e, p)
	f.log = append(f.log, "remove "+p)
	f.removed = append(f.removed, p)
	return nil
}

func (f *fakeFS) ReadFile(p string) ([]byte, error) {
	p = clean(p)
	if f.readErr != nil {
		return nil, f.readErr
	}
	e, ok := f.e[p]
	if !ok || e.st.IsDir() || e.st.IsLink() {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), e.data...), nil
}

func (f *fakeFS) Mount(p string) (MountInfo, error) {
	st := env.StyleOf(env.Linux)
	best, found := MountInfo{}, false
	for pt, m := range f.mounts {
		if st.Within(p, pt) && (!found || len(pt) > len(best.Point)) {
			best, found = m, true
		}
	}
	if !found {
		return MountInfo{}, errors.New("no mount")
	}
	return best, nil
}

// snapshot gives each entry with its inode and data, to compare before and after.
func (f *fakeFS) snapshot() []string {
	var out []string
	for p, e := range f.e {
		out = append(out, fmt.Sprintf("%s %d %d %o %q", p, e.st.Dev, e.st.Ino, e.st.Mode, e.data))
	}
	sort.Strings(out)
	return out
}

// checkSafe checks the rules of each test: the Trash removed only the info files that it made, and it never
// removed a folder.
func (f *fakeFS) checkSafe() {
	f.t.Helper()
	made := map[string]bool{}
	for _, c := range f.created {
		made[c] = true
	}
	for _, r := range f.removed {
		if !made[r] || !strings.HasSuffix(r, ".trashinfo") {
			f.t.Errorf("the Trash removed %s, which it did not make", r)
		}
	}
}

const testUID = 1000

var testClock = time.Date(2026, 12, 19, 14, 30, 5, 0, time.Local)

// linuxSetup gives a fake Linux with the home folder /r/home/u on device 1 and an item there.
func linuxSetup(t *testing.T) (*fakeFS, *Trash, *env.Fake) {
	t.Helper()
	f := newFakeFS(t)
	e := env.NewFakeOS(env.Linux, "/r")
	e.Clock = testClock
	f.dir(e.Folder(env.Data), 1, testUID)
	f.dir("/r/home/u/.cache/thumbnails", 1, testUID)
	f.file("/r/home/u/.cache/thumbnails/a.png", 1, testUID, "png")
	return f, newTrash(f, e, testUID), e
}

// darwinSetup gives a fake macOS with the home folder /r/Users/u (with .Trash) on device 1 and an item there.
func darwinSetup(t *testing.T) (*fakeFS, *Trash, *env.Fake) {
	t.Helper()
	f := newFakeFS(t)
	e := env.NewFakeOS(env.Darwin, "/r")
	e.Clock = testClock
	f.dir("/r/Users/u/.Trash", 1, testUID)
	f.dir("/r/Users/u/Library/Caches/com.x", 1, testUID)
	f.file("/r/Users/u/Library/Caches/com.x/a.db", 1, testUID, "db")
	f.file("/r/Users/u/Downloads/setup.dmg", 1, testUID, "dmg")
	return f, newTrash(f, e, testUID), e
}
