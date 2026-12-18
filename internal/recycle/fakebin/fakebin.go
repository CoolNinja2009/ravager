// Package fakebin is a Recycle Bin for tests. It moves items to a folder of the test with a rename. It never
// touches the real Recycle Bin. Non-test code must not import it (internal/archtest).
package fakebin

import (
	"errors"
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
	// Nuke makes Move delete the item and report success, as Windows does with a file that is too large for
	// the bin. Record finds no record.
	Nuke bool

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

// Move renames the item into Dir.
func (b *Bin) Move(path string) (recycle.Receipt, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.Refuse[env.Key(path)]; err != nil {
		return recycle.Receipt{}, err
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
