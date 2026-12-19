//go:build darwin || linux

package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// These tests need a real macOS or Linux system. They use t.TempDir() only.

// tempRoot gives a test folder with the links of its parents resolved (on macOS /var is a link to
// /private/var, and the exact reader refuses a link in the path).
func tempRoot(t *testing.T) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func byName(es []Entry) map[string]Entry {
	m := map[string]Entry{}
	for _, e := range es {
		m[e.Name] = e
	}
	return m
}

func TestExactReaderUnix(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "file.bin"), 5000)
	if err := os.Link(filepath.Join(root, "file.bin"), filepath.Join(root, "hard.bin")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "sub"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	m := byName(es)
	f, h := m["file.bin"], m["hard.bin"]
	if f.Size != 5000 || f.Alloc < 5000 || f.Alloc%512 != 0 || f.ID == 0 || f.ID != h.ID || f.Links != 2 || !f.Exact || f.Dir || f.Mount {
		t.Errorf("file: %+v, hard link: %+v", f, h)
	}
	if f.Mod.IsZero() || f.Created.IsZero() {
		t.Errorf("times: %+v", f)
	}
	if s := m["sub"]; !s.Dir || s.Reparse || s.Mount || s.Size != 0 {
		t.Errorf("sub: %+v", s)
	}
	if l := m["link"]; !l.Reparse || l.Dir {
		t.Errorf("link: %+v", l)
	}
	if p := m["pipe"]; p.Size != 0 || p.Alloc != 0 || p.Dir || p.Reparse || p.Err != nil {
		t.Errorf("pipe: %+v", p)
	}
	// The fast reader gives the same kinds, the number of links, and no ID.
	fes, err := ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	fm := byName(fes)
	if ff := fm["file.bin"]; ff.ID != 0 || ff.Alloc != 5000 || ff.Links != 2 || ff.Exact || !ff.Access.IsZero() {
		t.Errorf("fast file: %+v", ff)
	}
	if !fm["link"].Reparse || !fm["sub"].Dir {
		t.Errorf("fast: %+v", fm)
	}
}

func TestExactReaderRefusesALink(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "real", "a.bin"), 10)
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "real"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadDirExact(link); !errors.Is(err, ErrFolderReparse) {
		t.Fatalf("a folder that is a link: %v", err)
	}
	if es, err := ReadDir(link); !errors.Is(err, ErrFolderReparse) || len(es) != 0 {
		t.Fatalf("the fast reader of a folder that is a link: %v %v", es, err)
	}
	// A link above the folder: refused where the system has openat2 or O_NOFOLLOW_ANY.
	write(t, filepath.Join(root, "real", "inner", "b.bin"), 10)
	if _, err := ReadDirExact(filepath.Join(link, "inner")); !errors.Is(err, ErrFolderReparse) {
		t.Logf("a link above the folder was not refused (the system has no openat2 or O_NOFOLLOW_ANY)")
	}
	if _, err := ReadDirExact(filepath.Join(root, "real", "a.bin")); err == nil {
		t.Fatal("a file was listed as a folder")
	}
	e, err := Stat(link)
	if err != nil || !e.Reparse || e.Mount {
		t.Fatalf("Stat of a link: %+v %v", e, err)
	}
}

func TestMeasureExactUnixSharedLinks(t *testing.T) {
	root := tempRoot(t)
	cand := filepath.Join(root, "cand")
	write(t, filepath.Join(cand, "own.bin"), 4096)
	write(t, filepath.Join(cand, "shared.bin"), 8192)
	if err := os.Link(filepath.Join(cand, "shared.bin"), filepath.Join(root, "outside.bin")); err != nil {
		t.Fatal(err)
	}
	u, err := MeasureExact(context.Background(), cand, Config{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if u.Rec.Files != 2 || u.Shared < 8192 || u.Alloc < 4096 || u.Alloc >= 8192 || u.LinkErrors != 0 {
		t.Errorf("usage: %+v", u)
	}
	n, id, err := FileLinks(filepath.Join(cand, "shared.bin"))
	if err != nil || n != 2 || id == 0 {
		t.Errorf("FileLinks: %d %d %v", n, id, err)
	}
}

func TestFinalPathUnix(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "real", "a.bin"), 10)
	p := filepath.Join(root, "real", "a.bin")
	fp, err := FinalPath(p)
	if err != nil || env.Key(fp) != env.Key(p) {
		t.Fatalf("FinalPath(%s) = %s, %v", p, fp, err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(root, "link", "a.bin")
	fp, err = FinalPath(via)
	if err != nil || env.Key(fp) == env.Key(via) || env.Key(fp) != env.Key(p) {
		t.Fatalf("FinalPath through a link = %s, %v", fp, err)
	}
}

func TestStatOfATempFolderIsNotAMountPoint(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "sub", "a.bin"), 10)
	e, err := Stat(filepath.Join(root, "sub"))
	if err != nil || !e.Dir || e.Mount || e.Reparse {
		t.Fatalf("Stat: %+v %v", e, err)
	}
}
