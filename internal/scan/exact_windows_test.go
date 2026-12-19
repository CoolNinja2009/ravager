//go:build windows

package scan

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"ravager/tools/mkfixture/fixtime"
)

// ntfsTemp gives a temporary folder on an NTFS volume, or skips the test.
func ntfsTemp(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	vol := filepath.VolumeName(root) + `\`
	p, _ := windows.UTF16PtrFromString(vol)
	name := make([]uint16, 64)
	if err := windows.GetVolumeInformation(p, nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		t.Skipf("the file system of %s is not known: %v", vol, err)
	}
	if fs := windows.UTF16ToString(name); fs != "NTFS" {
		t.Skipf("the temporary folder is on %s, not on NTFS", fs)
	}
	return root
}

func measure(t *testing.T, root string, links bool) Usage {
	t.Helper()
	u, err := MeasureExact(context.Background(), root, Config{Workers: 2}, links)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestExactReaderGivesAllocAndID(t *testing.T) {
	root := ntfsTemp(t)
	write(t, filepath.Join(root, "big.bin"), 10000)
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 {
		t.Fatalf("entries = %+v", es)
	}
	e := es[0]
	if !e.Exact || e.ID == 0 || e.Size != 10000 || e.Alloc < 10000 || e.Mod.IsZero() || e.Access.IsZero() || e.Created.IsZero() {
		t.Fatalf("entry = %+v", e)
	}
}

func TestTwoNamesInTheTreeCountOneTime(t *testing.T) {
	root := ntfsTemp(t)
	a := filepath.Join(root, "a", "x.bin")
	write(t, a, 10000)
	write(t, filepath.Join(root, "other.bin"), 5000)
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, filepath.Join(root, "b", "y.bin")); err != nil {
		t.Skipf("no hard link: %v", err)
	}
	for _, links := range []bool{false, true} {
		u := measure(t, root, links)
		if u.Rec.Files != 3 {
			t.Fatalf("links=%v: files = %d, want 3 (each name)", links, u.Rec.Files)
		}
		if u.Rec.Size != 25000 {
			t.Fatalf("links=%v: logical size = %d", links, u.Rec.Size)
		}
		// 10000 and 5000 bytes take 3 clusters of 4 KiB and 2 clusters (or more with bigger clusters).
		if u.Alloc < 15000 || u.Alloc >= 25000 || u.Shared != 0 {
			t.Fatalf("links=%v: alloc %d shared %d: the second name was counted", links, u.Alloc, u.Shared)
		}
	}
}

func TestLinkOutsideTheTreeIsShared(t *testing.T) {
	root := ntfsTemp(t)
	tree := filepath.Join(root, "tree")
	a := filepath.Join(tree, "x.bin")
	write(t, a, 10000)
	write(t, filepath.Join(tree, "own.bin"), 5000)
	write(t, filepath.Join(root, "outside", "keep"), 1)
	if err := os.Link(a, filepath.Join(root, "outside", "x.bin")); err != nil {
		t.Skipf("no hard link: %v", err)
	}
	without := measure(t, tree, false)
	with := measure(t, tree, true)
	if without.Shared != 0 || with.Shared < 10000 {
		t.Fatalf("shared: without %d, with %d", without.Shared, with.Shared)
	}
	if with.Alloc+with.Shared != without.Alloc {
		t.Fatalf("alloc %d + shared %d != alloc without links %d", with.Alloc, with.Shared, without.Alloc)
	}
	if with.Alloc >= 10000 {
		t.Fatalf("the shared file is in the size: %d", with.Alloc)
	}
	if with.Rec.Files != 2 || with.LinkErrors != 0 {
		t.Fatalf("%+v", with)
	}
}

func TestSparseFileHasSmallAlloc(t *testing.T) {
	root := ntfsTemp(t)
	p := filepath.Join(root, "sparse.bin")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	var ret uint32
	err = windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &ret, nil)
	if err != nil {
		f.Close()
		t.Skipf("the volume refuses a sparse file: %v", err)
	}
	if err := f.Truncate(64 << 20); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	u := measure(t, root, false)
	if u.Rec.Size != 64<<20 {
		t.Fatalf("logical size %d", u.Rec.Size)
	}
	if u.Alloc >= 1<<20 {
		t.Fatalf("the allocated size of a sparse file is %d", u.Alloc)
	}
}

func TestFallbackWhenTheExactReaderFails(t *testing.T) {
	root := ntfsTemp(t)
	write(t, filepath.Join(root, "x.bin"), 300)
	write(t, filepath.Join(root, "sub", "y.bin"), 200)
	old := exactList
	exactList = func(string) ([]Entry, error) { return nil, windows.ERROR_INVALID_PARAMETER }
	defer func() { exactList = old }()
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.Exact || e.ID != 0 || e.Alloc != e.Size && !e.Dir {
			t.Fatalf("not the fast reader: %+v", e)
		}
	}
	u := measure(t, root, true)
	if u.Rec.Files != 2 || u.Alloc != 500 || u.Shared != 0 {
		t.Fatalf("fallback measure = %+v", u)
	}
}

func TestExactReaderRefusesAReparseFolder(t *testing.T) {
	root := ntfsTemp(t)
	target := filepath.Join(root, "t")
	write(t, filepath.Join(target, "f"), 7)
	link := filepath.Join(root, "l")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed (%v): %s", err, out)
	}
	if _, err := ReadDirExact(link); !errors.Is(err, ErrFolderReparse) {
		t.Fatalf("err = %v", err)
	}
}

func TestLinkCheckKeepsTheAccessTime(t *testing.T) {
	root := ntfsTemp(t)
	p := filepath.Join(root, "x.bin")
	write(t, p, 10000)
	old := time.Now().Add(-30 * 24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, _, err := FileLinks(p); err != nil {
			t.Fatal(err)
		}
		measure(t, root, true)
	}
	es, err := ReadDirExact(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 || !es[0].Access.Equal(old) {
		t.Fatalf("the access time changed: %v, want %v", es[0].Access, old)
	}
}

func TestFallbackRefusesAReparseFolder(t *testing.T) {
	root := ntfsTemp(t)
	target := filepath.Join(root, "t")
	write(t, filepath.Join(target, "f"), 7)
	link := filepath.Join(root, "l")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed (%v): %s", err, out)
	}
	old := exactList
	exactList = func(string) ([]Entry, error) { return nil, windows.ERROR_INVALID_PARAMETER }
	defer func() { exactList = old }()
	if es, err := ReadDirExact(link); !errors.Is(err, ErrFolderReparse) || len(es) != 0 {
		t.Fatalf("the fall back followed the link: %v %+v", err, es)
	}
	if _, err := ReadDirExact(filepath.Join(root, "missing")); err == nil {
		t.Fatal("a missing folder gave no error")
	}
}

func TestCreationTimeIsRead(t *testing.T) {
	root := ntfsTemp(t)
	p := filepath.Join(root, "x.bin")
	write(t, p, 100)
	old := time.Now().Add(-90 * 24 * time.Hour).Truncate(time.Second)
	if err := fixtime.SetCreated(p, old); err != nil {
		t.Fatal(err)
	}
	for _, read := range []func(string) ([]Entry, error){ReadDirExact, ReadDir} {
		es, err := read(root)
		if err != nil || len(es) != 1 || !es[0].Created.Equal(old) {
			t.Fatalf("created = %+v (%v), want %v", es, err, old)
		}
	}
	u := measure(t, root, false)
	if !u.Created.Equal(old) {
		t.Fatalf("usage created %v", u.Created)
	}
}
