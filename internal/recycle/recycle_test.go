package recycle_test

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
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
	cases := []struct {
		vol  recycle.Volume
		size int64
		why  string
	}{
		{recycle.Volume{Fixed: true, Capacity: 1000, Used: 0}, 1000, ""},
		{recycle.Volume{Fixed: false, Capacity: 1000}, 10, recycle.WhyNotFixed},
		{recycle.Volume{Fixed: true, NoBin: true, Capacity: 1000}, 10, recycle.WhyNoBin},
		{recycle.Volume{Fixed: true, Capacity: 1000}, 1001, recycle.WhyTooLarge},
		{recycle.Volume{Fixed: true, Capacity: 1000, Used: 991}, 10, recycle.WhyBinFull},
		{recycle.Volume{Fixed: true, Capacity: 1000, Used: -1}, 999, ""}, // the used size is not known
		{recycle.Volume{Fixed: true, Capacity: 0}, 1, recycle.WhyBinUnknown},
	}
	for _, c := range cases {
		b := fakebin.New(t.TempDir())
		b.Vol = c.vol
		err := recycle.New(b).Check("C:\\x", c.size)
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
	if err := recycle.New(b).Move(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) || b.Where(p) == "" {
		t.Fatal("not moved")
	}
	// A bin that lies: the item is still there.
	p = item(t)
	b.Lie = true
	err := recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck {
		t.Fatalf("lie: %v", err)
	}
	// A bin that moves but keeps no record.
	b.Lie, b.Forget = false, true
	err = recycle.New(b).Move(p)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck {
		t.Fatalf("forget: %v", err)
	}
	// A refused item stays and the error is not fatal.
	p = item(t)
	b.Forget = false
	b.Refuse[env.Key(p)] = recycle.Keep(recycle.WhyInUse, errors.New("open"))
	err = recycle.New(b).Move(p)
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
	err := recycle.New(goneBin{fakebin.New(t.TempDir())}).Move(p)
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
