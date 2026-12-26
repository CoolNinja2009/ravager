package recycle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"ravager/internal/env"
	"ravager/internal/scan"
)

// The permanent delete ("clean --delete-safe", DESIGN.md section 8). The item first goes to the bin with one
// rename (Direct), so the checks after the move are the same and a program never sees a folder that is half
// empty. Purge then deletes that one item of the bin. When the process ends in the middle, the rest is an item of
// the bin, and an empty of the bin removes it. No other item of the bin is touched.

// CheckDelete runs the barriers before a permanent delete. The size of the bin does not count, because the item
// stays there for a moment only. Long paths need no fold: the Shell does not see the item.
func (m *Mover) CheckDelete(path string) error {
	if _, ok := m.Bin.(Direct); !ok {
		return Keep(WhyNoDelete, errors.New("this system has no fast bin"))
	}
	v, _, err := m.volume(path)
	switch {
	case err != nil:
		return Keep(WhyBinUnknown, err)
	case !v.Fixed:
		return Keep(WhyNotFixed, nil)
	case v.NoBin:
		return Keep(WhyNoBin, fmt.Errorf("the Recycle Bin of the volume is off (%s)", v.Source))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ready == nil {
		m.ready = map[string]checked{}
	}
	m.ready[env.Key(path)] = checked{plan: &Plan{Item: path}, direct: true}
	return nil
}

// purgeSlots limits the threads that delete for all items of the process.
var purgeSlots = make(chan struct{}, min(max(2*runtime.NumCPU(), 8), 32))

// Purge deletes an item that Move gave to the bin in this run (binPath is the BinPath of its outcome). files, when
// it is not nil, counts the deleted files. It never enters a link: it removes the link only. An error means that a
// part of the item is still in the bin.
func (m *Mover) Purge(binPath string, files *atomic.Int64) error {
	m.mu.Lock()
	ok := m.purge[env.Key(binPath)]
	delete(m.purge, env.Key(binPath))
	m.mu.Unlock()
	dir, base := filepath.Split(binPath)
	if !ok || !strings.HasPrefix(strings.ToUpper(base), "$R") {
		return fmt.Errorf("%s is not an item of this run", binPath)
	}
	if files == nil {
		files = new(atomic.Int64)
	}
	e, err := scan.Stat(binPath)
	if err != nil {
		return err
	}
	if err := purge(binPath, e.Dir && !e.Reparse, files); err != nil {
		return err
	}
	return os.Remove(env.Long(filepath.Join(dir, "$I"+base[2:])))
}

// PurgeParts deletes what it can of a folder that cannot leave as a whole, because programs have some of its files
// open. Each part that is a folder leaves with one rename first, and a folder that cannot leave is entered. A file
// that is open stays. Use it only for a folder whose files do not need each other (a shader cache). The folder itself
// stays. The caller checked the folder with CheckDelete.
func (m *Mover) PurgeParts(path string, files *atomic.Int64) {
	entries, err := scan.ReadDir(path)
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	for _, e := range entries {
		p := filepath.Join(path, e.Name)
		wg.Add(1)
		purgeSlots <- struct{}{}
		go func() {
			defer wg.Done()
			sub := e.Dir && !e.Reparse
			if !sub {
				purge(p, false, files)
			} else if d, ok := m.Bin.(Direct); ok {
				if r, ok := d.MoveDirect(p, 0); ok {
					m.mu.Lock()
					if m.purge == nil {
						m.purge = map[string]bool{}
					}
					m.purge[env.Key(r.BinPath)] = true
					m.mu.Unlock()
					m.Purge(r.BinPath, files)
					sub = false
				}
			}
			<-purgeSlots // before the next level: a level never waits for the slot of its parent
			if sub {
				m.PurgeParts(p, files)
			}
		}()
	}
	wg.Wait()
}

func purge(path string, dir bool, files *atomic.Int64) error {
	if !dir {
		err := os.Remove(env.Long(path))
		if err == nil {
			files.Add(1)
		}
		return err
	}
	entries, err := scan.ReadDir(path)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	keep := func(err error) {
		if err != nil {
			mu.Lock()
			if first == nil {
				first = err
			}
			mu.Unlock()
		}
	}
	// A folder with many files is cut into parts, so one large folder uses all threads too.
	const part = 256
	run := func(f func()) {
		select {
		case purgeSlots <- struct{}{}:
			wg.Add(1)
			go func() {
				defer func() { <-purgeSlots; wg.Done() }()
				f()
			}()
		default:
			f()
		}
	}
	var plain []string
	flush := func() {
		if names := plain; len(names) > 0 {
			plain = nil
			run(func() {
				for _, n := range names {
					keep(purge(filepath.Join(path, n), false, files))
				}
			})
		}
	}
	for _, e := range entries {
		if e.Dir && !e.Reparse {
			run(func() { keep(purge(filepath.Join(path, e.Name), true, files)) })
			continue
		}
		if plain = append(plain, e.Name); len(plain) == part {
			flush()
		}
	}
	flush()
	wg.Wait()
	if first != nil {
		return first
	}
	return os.Remove(env.Long(path))
}
