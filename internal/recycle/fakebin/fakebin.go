// Package fakebin is a Recycle Bin for tests. It moves items to a folder of the test with a rename. It never
// touches the real Recycle Bin. Non-test code must not import it (internal/archtest).
package fakebin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// Bin is a fake Recycle Bin. The zero value is not usable: use New.
type Bin struct {
	Dir string // the folder that takes the items
	// Vol is the answer of Volume. New sets a fixed drive with a large capacity.
	Vol recycle.Volume
	// Refuse gives an error (an *recycle.Error) for the keys of paths that the bin must refuse.
	Refuse map[string]error
	// Lie makes Move report success without a move.
	Lie bool
	// Forget makes Move move the item, but Record finds no record.
	Forget bool
	// Limit is the answer of PathLimit (0: no limit). With a limit above 0, Move refuses an item that has a
	// relative path longer than Limit, as the Recycle Bin of Windows does (permanent_delete: the sink stops
	// the permanent delete). With a limit below 0, Move refuses each item.
	Limit int
	// Nuke makes Move delete the item and report success, as Windows does with a file that is too large for
	// the bin. Record finds no record.
	Nuke bool
	// NoHold is the opposite of the answer of Hold. The default (false) asks the mover for a hold link, as the
	// Recycle Bin of Windows does. True acts as the Trash: the mover makes no hold link.
	NoHold bool

	mu    sync.Mutex
	moved map[string]string // key of the original path -> path in Dir
	order []string          // the original paths in the order of the moves
	n     int
}

// New makes a fake bin that moves items to dir.
func New(dir string) *Bin {
	return &Bin{Dir: dir, Vol: recycle.Volume{Fixed: true, Capacity: 1 << 40, Used: 0, Source: "fake"},
		Refuse: map[string]error{}, moved: map[string]string{}}
}

// Volume returns Vol.
func (b *Bin) Volume(path string) (recycle.Volume, error) { return b.Vol, nil }

// Hold returns the opposite of NoHold.
func (b *Bin) Hold() bool { return !b.NoHold }

// PathLimit returns Limit.
func (b *Bin) PathLimit(path string) int { return b.Limit }

// Move renames the item into Dir.
func (b *Bin) Move(path string) (recycle.Receipt, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.Refuse[env.Key(path)]; err != nil {
		return recycle.Receipt{}, err
	}
	if b.Limit != 0 {
		if long := longestRel(path); b.Limit < 0 || long > b.Limit {
			return recycle.Receipt{}, recycle.Keep(recycle.WhyPermanent,
				fmt.Errorf("the fake bin takes relative paths of %d characters, and the item has %d", b.Limit, long))
		}
	}
	if b.Lie {
		return recycle.Receipt{}, nil
	}
	if b.Nuke {
		if err := os.RemoveAll(env.Long(path)); err != nil {
			return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, err)
		}
		return recycle.Receipt{}, nil
	}
	b.n++
	dst := filepath.Join(b.Dir, "$R"+strconv.Itoa(b.n)+"-"+filepath.Base(env.Short(path)))
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, err)
	}
	if err := os.Rename(env.Long(path), env.Long(dst)); err != nil {
		return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, err)
	}
	if !b.Forget {
		b.moved[env.Key(path)] = dst
	}
	b.order = append(b.order, path)
	return recycle.Receipt{BinPath: dst}, nil
}

// longestRel gives the length of the longest relative path in a folder. It does not enter links.
func longestRel(path string) int {
	long := 0
	filepath.WalkDir(env.Long(path), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(env.Long(path), p)
		if rerr == nil && rel != "." {
			if n := recycle.PathLen(rel); n > long {
				long = n
			}
		}
		return nil
	})
	return long
}

// Record tells if the bin moved the path.
func (b *Bin) Record(path string, r recycle.Receipt, since time.Time) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	dst, ok := b.moved[env.Key(path)]
	if !ok {
		return false, nil
	}
	if _, err := os.Lstat(env.Long(dst)); err != nil {
		return false, errors.New("the item is not in the fake bin")
	}
	return true, nil
}

// Moved returns the original paths in the order of the moves.
func (b *Bin) Moved() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.order...)
}

// Where returns the path in Dir of a moved item, or an empty string.
func (b *Bin) Where(path string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.moved[env.Key(path)]
}

// Direct is a fake bin that takes an item with one rename and a $I file, as the Recycle Bin of Windows does.
type Direct struct {
	*Bin
	// Slow makes MoveDirect refuse each item, so the mover uses Move.
	Slow bool
}

// Root gives one root for all paths.
func (d *Direct) Root(path string) (string, error) { return d.Dir, nil }

// MoveDirect moves the item with Move and writes a $I file.
func (d *Direct) MoveDirect(path string, size int64) (recycle.Receipt, bool) {
	if d.Slow {
		return recycle.Receipt{}, false
	}
	r, err := d.Move(path)
	if err != nil {
		return r, false
	}
	dir, base := filepath.Split(r.BinPath)
	b := recycle.IRecord{Size: size, Path: path, Deleted: time.Now()}.Bytes()
	return r, os.WriteFile(filepath.Join(dir, "$I"+base[2:]), b, 0o600) == nil
}
