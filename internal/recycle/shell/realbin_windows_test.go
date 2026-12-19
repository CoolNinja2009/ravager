//go:build windows

package shell

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// The tests in this file use the REAL Recycle Bin. They run only with the opt-in RAVAGER_REAL_BIN=1. They
// move small fixture items only. The top folder of each item has a name that starts with "ravager-fixture",
// so the owner can recognise the items in the bin. They never empty the bin and never change a setting.

func realBin(t *testing.T) *Shell {
	t.Helper()
	if os.Getenv("RAVAGER_REAL_BIN") != "1" {
		t.Skip("set RAVAGER_REAL_BIN=1 to use the real Recycle Bin")
	}
	AllowInTests()
	return New()
}

// fixtureRoot makes an empty folder ravager-fixture-<name>-<random> in the system temporary folder.
func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	b := make([]byte, 4)
	rand.Read(b)
	root := filepath.Join(os.TempDir(), "ravager-fixture-"+name+"-"+hex.EncodeToString(b))
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(env.Long(root)) })
	return root
}

func write(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(env.Long(p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env.Long(p), make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRealBinMovesAFolderAndAFile(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "move")
	dir := filepath.Join(root, "cache")
	write(t, filepath.Join(dir, "a.bin"), 1000)
	write(t, filepath.Join(dir, "sub", "b.bin"), 2000)
	file := filepath.Join(root, "old-setup.exe")
	write(t, file, 500)
	m := recycle.New(s)
	v, err := s.Volume(dir)
	t.Logf("volume: %+v, err %v", v, err)
	for _, p := range []string{dir, file} {
		if _, err := m.Check(p, 3000); err != nil {
			t.Fatalf("check %s: %v", p, err)
		}
		res, err := s.move(p)
		t.Logf("%s: %+v err %v", p, res, err)
		if err != nil || res.Refused || res.BinPath == "" {
			t.Fatalf("move %s failed", p)
		}
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still there", p)
		}
		ok, err := s.Record(p, recycle.Receipt{BinPath: res.BinPath}, time.Now().Add(-time.Minute))
		if !ok || err != nil {
			t.Fatalf("no record for %s: %v", p, err)
		}
		// The scan of the folder of the user finds it too.
		ok, err = s.Record(p, recycle.Receipt{}, time.Now().Add(-time.Minute))
		if !ok || err != nil {
			t.Fatalf("the scan of the bin did not find %s: %v", p, err)
		}
		b, _ := os.ReadFile(filepath.Join(filepath.Dir(res.BinPath), "$I"+filepath.Base(res.BinPath)[2:]))
		rec, err := recycle.ParseIRecord(b)
		t.Logf("$I: %d bytes, %+v, err %v", len(b), rec, err)
	}
}

// TestRealBinMoverWithJunction moves a folder that holds a junction to a precious folder. The precious file
// must exist and be unchanged after the move.
func TestRealBinMoverWithJunction(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "junction")
	precious := filepath.Join(root, "Precious")
	write(t, filepath.Join(precious, "important.dat"), 50000)
	dir := filepath.Join(root, "go-build")
	write(t, filepath.Join(dir, "x"), 100)
	if out, err := runMklink(filepath.Join(dir, "jlink"), precious); err != nil {
		t.Skipf("no junction: %v %s", err, out)
	}
	m := recycle.New(s)
	if _, err := m.Move(dir); err != nil {
		t.Fatalf("move: %v", err)
	}
	fi, err := os.Stat(filepath.Join(precious, "important.dat"))
	if err != nil || fi.Size() != 50000 {
		t.Fatalf("the precious file changed: %v %v", fi, err)
	}
}

// TestRealBinTooLargeBarrier: an item that is larger than the capacity of the bin. A sparse file has a
// logical size larger than the capacity, but uses almost no space on the disk. The barrier must keep it.
func TestRealBinTooLargeBarrier(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "toolarge")
	p := filepath.Join(root, "huge.sparse")
	v, err := s.Volume(p)
	if err != nil || v.Capacity == 0 {
		t.Skipf("the capacity of the bin is not known: %+v %v", v, err)
	}
	size := v.Capacity + 1<<30
	if err := makeSparse(p, size); err != nil {
		t.Skipf("no sparse file: %v", err)
	}
	if _, err := recycle.New(s).Check(p, size); recycle.WhyOf(err) != recycle.WhyTooLarge {
		t.Errorf("the barrier: %v", err)
	}
}

// TestRealBinTooLargeExperiment is the experiment of DESIGN.md section 12, item 7. It calls the shell
// directly, without the barriers, to see what Windows does with an item that is too large for the bin. It
// needs RAVAGER_REAL_BIN_NUKE=1 too, because Windows can delete the fixture items permanently.
//
// The result on Windows 11 (2026-12-18): for a file, PreDeleteItem came with TSF_DELETE_RECYCLE_IF_POSSIBLE,
// and Windows then deleted the file permanently (PostDeleteItem: psiNewlyCreated NULL). The sink cannot see
// this before the delete. The hold link of the mover restores the file. For a folder and for a file with a
// long path, the sink stops the delete.
func TestRealBinTooLargeExperiment(t *testing.T) {
	s := realBin(t)
	if os.Getenv("RAVAGER_REAL_BIN_NUKE") != "1" {
		t.Skip("set RAVAGER_REAL_BIN_NUKE=1 for the experiment that can delete fixture items permanently")
	}
	root := fixtureRoot(t, "nuke")
	v, err := s.Volume(root)
	if err != nil || v.Capacity == 0 {
		t.Skipf("the capacity of the bin is not known: %+v %v", v, err)
	}
	size := v.Capacity + 1<<30
	file := filepath.Join(root, "huge.sparse")
	dir := filepath.Join(root, "folder")
	write(t, filepath.Join(dir, "small.bin"), 100)
	for _, p := range []string{file, filepath.Join(dir, "huge.sparse")} {
		if err := makeSparse(p, size); err != nil {
			t.Skipf("no sparse file: %v", err)
		}
	}
	// A file whose own path has more than 260 characters.
	long := root
	for i := 0; i < 5; i++ {
		long = filepath.Join(long, strings.Repeat(string(rune('a'+i)), 50))
	}
	longFile := filepath.Join(long, "deep.bin")
	write(t, longFile, 100)
	for _, p := range []string{dir, longFile} {
		res, err := s.move(p)
		_, statErr := os.Lstat(env.Long(p))
		left, _ := os.ReadDir(dir)
		t.Logf("%s: %+v err %v; exists: %v; files left in the folder: %d", filepath.Base(p), res, err, statErr == nil, len(left))
		if statErr != nil {
			t.Errorf("%s is gone", p)
		}
	}
	// The single file: the barrier is not used, so Windows deletes the file permanently. The hold link of
	// the mover must bring it back.
	_, err = recycle.New(s).Move(file)
	t.Logf("Move of the file: %v", err)
	fi, statErr := os.Stat(file)
	if statErr != nil || fi.Size() != size {
		t.Fatalf("the file was not restored: %v", statErr)
	}
	if !recycle.IsFatal(err) || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("the error must be fatal and tell that the file was restored: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(root, "*.ravager-hold-*")); len(m) != 0 {
		t.Fatalf("hold files left: %v", m)
	}
}

// TestRealBinLockedFile moves a folder with a file that is open without FILE_SHARE_DELETE. The folder must
// stay complete, or go completely.
func TestRealBinLockedFile(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "locked")
	dir := filepath.Join(root, "DXCache")
	for i := 0; i < 5; i++ {
		write(t, filepath.Join(dir, "f"+strconv.Itoa(i)), 100)
	}
	p16, _ := windows.UTF16PtrFromString(filepath.Join(dir, "f2"))
	h, err := windows.CreateFile(p16, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := recycle.New(s)
	_, err = m.Move(dir)
	windows.CloseHandle(h)
	t.Logf("move with a locked file: %v", err)
	entries, _ := os.ReadDir(dir)
	t.Logf("files left: %d", len(entries))
	if err == nil {
		t.Fatal("the move must fail")
	}
	if recycle.IsFatal(err) || len(entries) != 5 {
		t.Fatalf("a part of the folder is gone: %d files, %v", len(entries), err)
	}
}

// TestRealBinLongPath moves a folder that holds a path of more than 260 characters (as the npm cache of the
// fixture), and an item whose own path has more than 260 characters.
func TestRealBinLongPath(t *testing.T) {
	s := realBin(t)
	root := fixtureRoot(t, "long")
	dir := filepath.Join(root, "_cacache")
	long := dir
	for i := 0; i < 5; i++ {
		long = filepath.Join(long, strings.Repeat(string(rune('a'+i)), 50))
	}
	write(t, filepath.Join(long, "deep.bin"), 100)
	write(t, filepath.Join(dir, "x"), 100)
	m := recycle.New(s)
	res, err := s.move(dir)
	t.Logf("folder with a long path: %+v %v", res, err)
	_, gone := os.Lstat(dir)
	if err != nil || !os.IsNotExist(gone) {
		_, deepErr := os.Lstat(env.Long(filepath.Join(long, "deep.bin")))
		_, xErr := os.Lstat(filepath.Join(dir, "x"))
		t.Logf("kept: deep %v, x %v", deepErr, xErr)
		if deepErr != nil || xErr != nil {
			t.Fatal("a part of the folder is gone")
		}
	} else if ok, _ := s.Record(dir, recycle.Receipt{BinPath: res.BinPath}, time.Now().Add(-time.Minute)); !ok {
		t.Fatal("no record")
	}
	// An item whose own path is long.
	own := filepath.Join(long, "item")
	write(t, filepath.Join(own, "y"), 100)
	_, err = m.Move(own)
	t.Logf("long item: %v", err)
	if recycle.IsFatal(err) {
		t.Fatalf("fatal: %v", err)
	}
	if err != nil {
		if _, e := os.Lstat(env.Long(filepath.Join(own, "y"))); e != nil {
			t.Fatal("the kept item lost a file")
		}
	}
}

// TestRealBinManyFiles measures the move of a folder with 100,000 small files (DESIGN.md section 12, item 7).
// It also needs RAVAGER_REAL_BIN_BIG=1.
func TestRealBinManyFiles(t *testing.T) {
	s := realBin(t)
	if os.Getenv("RAVAGER_REAL_BIN_BIG") != "1" {
		t.Skip("set RAVAGER_REAL_BIN_BIG=1 for the folder with 100,000 files")
	}
	root := fixtureRoot(t, "many")
	dir := filepath.Join(root, "cache")
	t0 := time.Now()
	for i := 0; i < 100000; i++ {
		write(t, filepath.Join(dir, fmt.Sprintf("d%03d", i/1000), fmt.Sprintf("f%05d", i)), 10)
	}
	t.Logf("made 100,000 files in %v", time.Since(t0))
	t1 := time.Now()
	_, err := recycle.New(s).Move(dir)
	t.Logf("move of 100,000 files: %v, err %v", time.Since(t1), err)
	if err != nil {
		t.Fatal(err)
	}
}

func makeSparse(p string, size int64) error {
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil); err != nil {
		return err
	}
	return f.Truncate(size)
}

func runMklink(link, target string) ([]byte, error) {
	return exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
}
