//go:build windows

package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"ravager/internal/recycle"
)

// roomy is the real bin with free space in its answer: the bin of the developer can be full, and these items are tiny.
type roomy struct{ *Shell }

func (r roomy) Volume(p string) (recycle.Volume, error) {
	v, err := r.Shell.Volume(p)
	v.Used = 0
	return v, err
}

// shellSees gives the place in the bin that Windows shows for an original path.
func shellSees(t *testing.T, path string) string {
	t.Helper()
	o, err := exec.Command("powershell", "-NoProfile", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8;"+fmt.Sprintf(`$b=(New-Object -ComObject Shell.Application).Namespace(10); foreach($i in $b.Items()){ if((Join-Path $i.ExtendedProperty('System.Recycle.DeletedFrom') $i.Name) -eq '%s'){ $i.Path } }`, path)).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(o)
}

func TestRealBinDirect(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "direct")
	dir, file, open := filepath.Join(root, "cache é.d"), filepath.Join(root, "old.zip"), filepath.Join(root, "open")
	write(t, filepath.Join(dir, "sub", "a.bin"), 3000)
	write(t, file, 500)
	write(t, filepath.Join(open, "log.txt"), 10)
	m := recycle.New(roomy{s})
	for _, p := range []string{dir, file} {
		if _, err := m.Check(p, 3000); err != nil {
			t.Fatal(err)
		}
		o, err := m.Move(p)
		if err != nil || !strings.Contains(o.BinPath, "$R") {
			t.Fatalf("%s: %+v %v", p, o, err)
		}
		if got := strings.TrimSpace(shellSees(t, p)); !strings.EqualFold(got, o.BinPath) {
			t.Fatalf("Windows shows %q, the item is %q", got, o.BinPath)
		}
	}
	// a file that a program has open: the folder stays, with its file, and no $I file stays in the bin
	f, err := os.Open(filepath.Join(open, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.MoveDirect(open, 10); ok {
		t.Fatal("a folder with an open file moved")
	}
	f.Close()
	if ok, _ := s.Record(open, recycle.Receipt{}, time.Now().Add(-time.Minute)); ok {
		t.Fatal("a record of an item that did not move")
	}
	if _, err := os.Stat(filepath.Join(open, "log.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestRealBinDirectManyAtOnce(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "many")
	const n = 200
	for i := range n {
		write(t, filepath.Join(root, fmt.Sprint(i), "a.bin"), 100)
	}
	m := recycle.New(roomy{s})
	var wg sync.WaitGroup
	paths := make([]string, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := filepath.Join(root, fmt.Sprint(i))
			if _, err := m.Check(p, 100); err != nil {
				t.Error(err)
				return
			}
			o, err := m.Move(p)
			if err != nil {
				t.Error(err)
			}
			paths[i] = o.BinPath
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for i, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "a.bin")); err != nil || seen[p] {
			t.Fatalf("item %d: %v, seen %v", i, err, seen[p])
		}
		seen[p] = true
	}
}

// TestRealBinPurge: a permanent delete takes the item of this run only. A link inside it goes, its target stays.
func TestRealBinPurge(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "purge")
	dir, other, target := filepath.Join(root, "cache"), filepath.Join(root, "other"), filepath.Join(root, "target")
	write(t, filepath.Join(target, "keep.txt"), 10)
	write(t, filepath.Join(other, "a.txt"), 10)
	for i := range 700 {
		write(t, filepath.Join(dir, "many", fmt.Sprint(i)), 10)
	}
	write(t, filepath.Join(dir, strings.Repeat("long", 40), strings.Repeat("path", 40), "x.txt"), 10)
	ro := filepath.Join(dir, "read-only.txt")
	write(t, ro, 10)
	if err := os.Chmod(ro, 0o444); err != nil {
		t.Fatal(err)
	}
	if b, err := runMklink(filepath.Join(dir, "link"), target); err != nil {
		t.Fatalf("%s %v", b, err)
	}
	m := recycle.New(roomy{s})
	if _, err := m.Check(other, 10); err != nil {
		t.Fatal(err)
	}
	o, err := m.Move(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Purge(o.BinPath, nil); err == nil {
		t.Fatal("an item that was not for a delete went")
	}
	if err := m.CheckDelete(dir); err != nil {
		t.Fatal(err)
	}
	d, err := m.Move(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int64
	if err := m.Purge(d.BinPath, &n); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 703 {
		t.Fatalf("%d files", n.Load())
	}
	b, name := filepath.Split(d.BinPath)
	for _, p := range []string{dir, d.BinPath, filepath.Join(b, "$I"+name[2:])} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still there", p)
		}
	}
	for _, p := range []string{filepath.Join(target, "keep.txt"), filepath.Join(o.BinPath, "a.txt")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRealBinPurgeParts: the open file and its folder stay, and the rest goes.
func TestRealBinPurgeParts(t *testing.T) {
	s := realBin(t)
	dir := filepath.Join(fixtureRoot(t, "parts"), "shaders")
	for i := range 60 {
		write(t, filepath.Join(dir, fmt.Sprint(i), "in", "a.bin"), 100)
		write(t, filepath.Join(dir, fmt.Sprint(i)+".bin"), 100)
	}
	held := filepath.Join(dir, "7", "in", "a.bin")
	p, _ := windows.UTF16PtrFromString(held)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := recycle.New(s)
	if err := m.CheckDelete(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Move(dir); recycle.WhyOf(err) != recycle.WhyInUse {
		t.Fatal(err)
	}
	var n atomic.Int64
	m.PurgeParts(dir, &n)
	windows.CloseHandle(h)
	left := 0
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			left++
		}
		return nil
	})
	if _, err := os.Stat(held); err != nil || left != 1 || n.Load() != 119 {
		t.Fatalf("%v, %d left, %d gone", err, left, n.Load())
	}
}
