package recycle_test

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

func item(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cache")
	os.MkdirAll(filepath.Join(p, "sub"), 0o755)
	os.WriteFile(filepath.Join(p, "sub", "a"), make([]byte, 10), 0o644)
	return p
}

func TestMoverBarriers(t *testing.T) {
	const g = int64(1) << 30
	cases := []struct {
		vol  recycle.Volume
		size int64
		why  string
	}{
		{recycle.Volume{Fixed: true, Capacity: 10 * g, Used: 0}, 9 * g, ""},
		{recycle.Volume{Fixed: false, Capacity: 10 * g}, 10, recycle.WhyNotFixed},
		{recycle.Volume{Fixed: true, NoBin: true, Capacity: 10 * g}, 10, recycle.WhyNoBin},
		{recycle.Volume{Fixed: true, Capacity: 10 * g}, 10*g + 1, recycle.WhyTooLarge},
		{recycle.Volume{Fixed: true, Capacity: 10 * g, Used: 5 * g}, 5 * g, recycle.WhyBinFull},
		// The margin is 1 % of the capacity: 10 GiB has a margin of 107374182 bytes.
		{recycle.Volume{Fixed: true, Capacity: 10 * g, Used: 5 * g}, 5*g - 107374182, ""},
		{recycle.Volume{Fixed: true, Capacity: 10 * g, Used: 5 * g}, 5*g - 107374181, recycle.WhyBinFull},
		// A small bin has a margin of 16 MiB.
		{recycle.Volume{Fixed: true, Capacity: 100 << 20, Used: 0}, 84 << 20, ""},
		{recycle.Volume{Fixed: true, Capacity: 100 << 20, Used: 0}, 84<<20 + 1, recycle.WhyBinFull},
		{recycle.Volume{Fixed: true, Capacity: 10 * g, Used: -1}, 10, recycle.WhyBinUnknown},
		{recycle.Volume{Fixed: true, Capacity: 0}, 1, recycle.WhyBinUnknown},
	}
	for _, c := range cases {
		b := fakebin.New(t.TempDir())
		b.Vol = c.vol
		_, err := recycle.New(b).Check("C:\\x", c.size)
		if recycle.WhyOf(err) != c.why && !(c.why == "" && err == nil) {
			t.Errorf("%+v size %d: %v, want %q", c.vol, c.size, err, c.why)
		}
		if err != nil && recycle.IsFatal(err) {
			t.Errorf("a barrier error must not be fatal: %v", err)
		}
	}
}

func TestMoverMoveAndAfterCheck(t *testing.T) {
	p := item(t)
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	if _, err := recycle.New(b).Move(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) || b.Where(p) == "" {
		t.Fatal("not moved")
	}
	// A bin that lies: the item is still there.
	p = item(t)
	b.Lie = true
	_, err := recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck {
		t.Fatalf("lie: %v", err)
	}
	// A bin that moves but keeps no record.
	b.Lie, b.Forget = false, true
	_, err = recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck {
		t.Fatalf("forget: %v", err)
	}
	// A refused item stays and the error is not fatal.
	p = item(t)
	b.Forget = false
	b.Refuse[env.Key(p)] = recycle.Keep(recycle.WhyInUse, errors.New("open"))
	_, err = recycle.New(b).Move(p)
	if recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyInUse {
		t.Fatalf("refuse: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the refused item is gone")
	}
}

// goneBin refuses the item, but the item is gone (as if Windows deleted it). The mover must stop the run.
type goneBin struct{ *fakebin.Bin }

func (g goneBin) Move(path string) (recycle.Receipt, error) {
	os.RemoveAll(path)
	return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, errors.New("failed"))
}

func TestMoverRefusedButGoneIsFatal(t *testing.T) {
	p := item(t)
	_, err := recycle.New(goneBin{fakebin.New(t.TempDir())}).Move(p)
	if !recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if !recycle.IsFatal(errors.New("an error of an unknown kind")) || recycle.IsFatal(nil) {
		t.Fatal("IsFatal")
	}
}

func iRecord(version int64, path string) []byte {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint64(b[0:], uint64(version))
	binary.LittleEndian.PutUint64(b[8:], 3000)
	// 2026-12-18 18:00:00 UTC as FILETIME
	tm := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
	binary.LittleEndian.PutUint64(b[16:], uint64(tm.UnixNano()/100+116444736000000000))
	u := append(utf16.Encode([]rune(path)), 0)
	if version == 2 {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(u)))
	} else {
		u = append(u, make([]uint16, 260-len(u))...)
	}
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

func TestParseIRecord(t *testing.T) {
	for _, v := range []int64{1, 2} {
		r, err := recycle.ParseIRecord(iRecord(v, `C:\Users\u\ravager-fixture\cache`))
		if err != nil || r.Path != `C:\Users\u\ravager-fixture\cache` || r.Size != 3000 || r.Version != v ||
			!r.Deleted.Equal(time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)) {
			t.Errorf("version %d: %+v %v", v, r, err)
		}
	}
	for _, bad := range [][]byte{nil, make([]byte, 30), iRecord(3, "C:\\x"), iRecord(2, "")} {
		if _, err := recycle.ParseIRecord(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	// A length that is longer than the data.
	b := iRecord(2, "C:\\x")
	binary.LittleEndian.PutUint32(b[24:], 1000)
	if _, err := recycle.ParseIRecord(b); err == nil {
		t.Error("accepted a bad length")
	}
}

func file(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func holdFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(dir, "*.ravager-hold-*"))
	return m
}

// TestHoldLinkRestoresANukedFile: the bin deletes the file and reports success (as Windows does with a file
// that is too large). The mover restores the file from the hold link and stops the run.
func TestHoldLinkRestoresANukedFile(t *testing.T) {
	p := file(t, "precious content")
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	b.Nuke = true
	_, err := recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("%v", err)
	}
	got, rerr := os.ReadFile(p)
	if rerr != nil || string(got) != "precious content" {
		t.Fatalf("the file was not restored: %v", rerr)
	}
	if h := holdFiles(t, filepath.Dir(p)); len(h) != 0 {
		t.Fatalf("hold files left: %v", h)
	}
}

func TestHoldLinkIsRemoved(t *testing.T) {
	// A normal move.
	p := file(t, "x")
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	if _, err := recycle.New(b).Move(p); err != nil {
		t.Fatal(err)
	}
	if h := holdFiles(t, filepath.Dir(p)); len(h) != 0 {
		t.Fatalf("hold files after a move: %v", h)
	}
	if got, err := os.ReadFile(b.Where(p)); err != nil || string(got) != "x" {
		t.Fatalf("the file in the bin: %v", err)
	}
	// A failed move.
	p = file(t, "y")
	b.Refuse[env.Key(p)] = recycle.Keep(recycle.WhyInUse, errors.New("open"))
	if _, err := recycle.New(b).Move(p); recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyInUse {
		t.Fatalf("%v", err)
	}
	if h := holdFiles(t, filepath.Dir(p)); len(h) != 0 {
		t.Fatalf("hold files after a failed move: %v", h)
	}
	// A bin that lies (the file stays): the run stops, and no hold file is left.
	p = file(t, "z")
	b.Lie = true
	if _, err := recycle.New(b).Move(p); !recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if h := holdFiles(t, filepath.Dir(p)); len(h) != 0 {
		t.Fatalf("hold files after a lie: %v", h)
	}
}

// TestMoverNoLimit: a bin without a capacity limit (the Trash) skips the size barriers only. Each other barrier
// stays.
func TestMoverNoLimit(t *testing.T) {
	const g = int64(1) << 40
	cases := []struct {
		vol recycle.Volume
		why string
	}{
		// No capacity, no used size, an item larger than any bin: the move is permitted.
		{recycle.Volume{Fixed: true, NoLimit: true, Capacity: 0, Used: -1}, ""},
		{recycle.Volume{Fixed: true, NoLimit: true, Capacity: 10, Used: 10}, ""},
		{recycle.Volume{Fixed: false, NoLimit: true, Source: "nfs"}, recycle.WhyNotFixed},
		{recycle.Volume{Fixed: true, NoBin: true, NoLimit: true, Source: "no trash folder"}, recycle.WhyNoBin},
	}
	for _, c := range cases {
		b := fakebin.New(t.TempDir())
		b.Vol = c.vol
		_, err := recycle.New(b).Check(item(t), 100*g)
		if recycle.WhyOf(err) != c.why && !(c.why == "" && err == nil) {
			t.Errorf("%+v: %v, want %q", c.vol, err, c.why)
		}
		if err != nil && recycle.IsFatal(err) {
			t.Errorf("a barrier error must not be fatal: %v", err)
		}
		if c.vol.Source != "" && err != nil && !strings.Contains(err.Error(), c.vol.Source) {
			t.Errorf("the error does not tell the source: %v", err)
		}
	}
}

// TestMoverWithoutHold: a bin that asks for no hold link (the Trash). The mover makes no hold link, and each
// check after the move stays.
func TestMoverWithoutHold(t *testing.T) {
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	b.NoHold = true
	// A normal move of a file: no hold link at any time, and the data is in the bin.
	p := file(t, "x")
	links := 0
	spy := holdSpy{b, &links}
	if _, err := recycle.New(spy).Move(p); err != nil {
		t.Fatal(err)
	}
	if links != 0 {
		t.Fatalf("the mover made %d hold links", links)
	}
	if got, err := os.ReadFile(b.Where(p)); err != nil || string(got) != "x" {
		t.Fatalf("the file in the bin: %v", err)
	}
	// A refused file stays, and the error is not fatal.
	p = file(t, "y")
	b.Refuse[env.Key(p)] = recycle.Keep(recycle.WhyMoveFailed, errors.New("refused"))
	if _, err := recycle.New(b).Move(p); recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyMoveFailed {
		t.Fatalf("refuse: %v", err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != "y" {
		t.Fatal("the refused file changed")
	}
	// A bin that lies: the file is still there, and the run stops.
	p = file(t, "z")
	b.Lie = true
	if _, err := recycle.New(b).Move(p); !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck {
		t.Fatalf("lie: %v", err)
	}
	b.Lie = false
	// A bin that moves the file but has no record: the run stops. There is no hold link to restore from.
	p = file(t, "w")
	b.Forget = true
	_, err := recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck || strings.Contains(err.Error(), "restored") {
		t.Fatalf("forget: %v", err)
	}
	b.Forget = false
	// A bin that deletes the file: the run stops, and the error does not claim a restore.
	p = file(t, "v")
	b.Nuke = true
	_, err = recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck || strings.Contains(err.Error(), "restored") {
		t.Fatalf("nuke: %v", err)
	}
	b.Nuke = false
	// A bin that refuses the file, but the file is gone: the run stops.
	p = file(t, "u")
	if _, err := recycle.New(goneBin{b}).Move(p); !recycle.IsFatal(err) {
		t.Fatalf("gone: %v", err)
	}
	if h := holdFiles(t, filepath.Dir(p)); len(h) != 0 {
		t.Fatalf("hold files: %v", h)
	}
}

// holdSpy counts the hold links that are in the folder of the item when the bin moves it.
type holdSpy struct {
	*fakebin.Bin
	n *int
}

func (h holdSpy) Move(path string) (recycle.Receipt, error) {
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.ravager-hold-*"))
	*h.n += len(m)
	return h.Bin.Move(path)
}

// recordErrBin gives an *recycle.Error from Record, as the Trash does. The mover uses its text.
type recordErrBin struct{ *fakebin.Bin }

func (r recordErrBin) Record(path string, rc recycle.Receipt, since time.Time) (bool, error) {
	return false, recycle.Fatal(recycle.WhyAfterCheck, errors.New("the entry /t/files/x has another inode"))
}

func TestMoverUsesTheTextOfRecord(t *testing.T) {
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	b.NoHold = true
	_, err := recycle.New(recordErrBin{b}).Move(item(t))
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck || !strings.Contains(err.Error(), "/t/files/x") ||
		strings.Contains(err.Error(), "after_check: after_check") {
		t.Fatalf("%v", err)
	}
}
