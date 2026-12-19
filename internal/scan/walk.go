// Package scan walks folders fast and in parallel (phase 1 of the scanner). It reads only the folder
// listing: names, sizes, times and attributes. It never opens a file, never goes into a reparse point or a
// mount point below its start folder, and keeps one small record for each folder.
package scan

import (
	"context"
	"errors"
	"io/fs"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"ravager/internal/env"
)

// Skip reasons.
const (
	WhyReparse = "reparse"
	WhyDenied  = "denied"
	WhyError   = "error"
	// WhyMount: the entry is the root of another file system (macOS and Linux). The walker does not enter it.
	WhyMount = "mount"
)

// Expected tells if a skip reason is expected and is not a read error: a link (reparse) or a mount point
// (mount). An expected skip does not change the exit code.
func Expected(why string) bool { return why == WhyReparse || why == WhyMount }

// Dir is one folder that the walker has read.
type Dir struct {
	Path    string  // the path without the prefix \\?\
	Entries []Entry // all entries of the folder
	Rec     Rec     // the record of the files in this folder (not of the sub folders)
	Inherit any     // the value that the Visit function of the parent folder returned
}

// Decision is the answer of Visit.
type Decision struct {
	// Skip lists names of sub folders that the walker must not enter. The keys have the form of env.NameKey:
	// lower case on Windows and macOS, and as they are on Linux. They are names of rules and detectors.
	Skip map[string]bool
	// Child goes to the Dir.Inherit of all sub folders.
	Child any
}

// Config tells the walker what to do.
type Config struct {
	Workers int
	// SkipNames are protective names of folders that the walker never enters (for example ".git"). The case is
	// not important on any system (env.MatchFold). A name can have the wildcards * and ?.
	SkipNames []string
	// Complete makes the walker enter the folders of NeverEnter too. A measure of a candidate sets it, so the
	// tree is complete: the size and the checks for secrets must see all that a clean moves.
	Complete bool
	// Visit runs for each folder, on a worker. It can be nil.
	Visit func(d *Dir) Decision
	// OnSkip runs when the walker does not read something. It can be nil.
	OnSkip func(path, why string, err error)
	// ReadDir replaces the folder reader. Tests use it to make errors. It can be nil.
	ReadDir func(path string) ([]Entry, error)
	Stats   *Stats
}

// Stats counts the work of the walker. The counters are safe for many goroutines.
type Stats struct {
	Dirs         atomic.Int64
	Files        atomic.Int64
	Bytes        atomic.Int64
	Reparse      atomic.Int64 // reparse points that the walker did not enter
	Mounts       atomic.Int64 // mount points (other file systems) that the walker did not enter
	ReadErrors   atomic.Int64 // folders or entries that the walker could not read
	cur          atomic.Value
	sinceCurTick atomic.Int64
}

// Current returns a path that the walker read lately.
func (s *Stats) Current() string {
	v, _ := s.cur.Load().(string)
	return v
}

type job struct {
	path    string
	inherit any
}

type queue struct {
	mu      sync.Mutex
	cond    *sync.Cond
	items   []job
	pending int
	closed  bool
}

func newQueue() *queue {
	q := &queue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *queue) push(j job) {
	q.mu.Lock()
	q.items = append(q.items, j)
	q.pending++
	q.mu.Unlock()
	q.cond.Signal()
}

// pop waits for a job. It returns false when the work is done or closed.
func (q *queue) pop() (job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 && q.pending > 0 && !q.closed {
		q.cond.Wait()
	}
	if q.closed || len(q.items) == 0 {
		return job{}, false
	}
	n := len(q.items) - 1
	j := q.items[n]
	q.items = q.items[:n]
	return j, true
}

func (q *queue) done() {
	q.mu.Lock()
	q.pending--
	empty := q.pending == 0
	q.mu.Unlock()
	if empty {
		q.cond.Broadcast()
	}
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}

// Walk reads all folders below the roots. It returns when all folders are read or ctx is cancelled.
func Walk(ctx context.Context, roots []string, cfg Config) error {
	if cfg.Stats == nil {
		cfg.Stats = &Stats{}
	}
	if cfg.ReadDir == nil {
		cfg.ReadDir = ReadDir
	}
	n := cfg.Workers
	if n <= 0 {
		n = min(runtime.NumCPU(), 16)
	}
	w := &walker{cfg: cfg, skipExact: map[string]bool{}, q: newQueue()}
	for _, s := range cfg.SkipNames {
		if env.HasWild(s) {
			w.skipWild = append(w.skipWild, s)
		} else {
			w.skipExact[strings.ToLower(s)] = true
		}
	}
	for _, r := range roots {
		r = env.Short(r)
		e, err := Stat(r)
		switch {
		case err != nil:
			w.skip(r, errWhy(err), err)
		case e.Reparse:
			w.cfg.Stats.Reparse.Add(1)
			w.skip(r, WhyReparse, nil)
		case !e.Dir:
			w.skip(r, WhyError, errors.New("not a folder"))
		default:
			w.q.push(job{path: r})
		}
	}
	stop := context.AfterFunc(ctx, w.q.close)
	defer stop()
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				j, ok := w.q.pop()
				if !ok {
					return
				}
				if ctx.Err() == nil {
					w.process(j)
				}
				w.q.done()
			}
		}()
	}
	wg.Wait()
	return ctx.Err()
}

type walker struct {
	cfg       Config
	skipExact map[string]bool // protective names without a wildcard, in lower case
	skipWild  []string        // protective names with a wildcard
	q         *queue
}

// NeverEnter tells if the walker never enters a folder with this name, on any system: the trash folders (.Trash,
// .Trashes and .Trash-<number>), lost+found, $Recycle.Bin and System Volume Information. The case is not
// important.
func NeverEnter(name string) bool {
	low := strings.ToLower(name)
	switch low {
	case ".trash", ".trashes", "lost+found", "$recycle.bin", "system volume information":
		return true
	}
	n, ok := strings.CutPrefix(low, ".trash-")
	if !ok || n == "" {
		return false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// skips tells if the walker must not enter the sub folder with this name. The protective names ignore the case
// on each system.
func (w *walker) skips(name string) bool {
	if w.skipExact[strings.ToLower(name)] {
		return true
	}
	for _, p := range w.skipWild {
		if env.MatchFold(p, name) {
			return true
		}
	}
	return !w.cfg.Complete && NeverEnter(name)
}

func errWhy(err error) string {
	if errors.Is(err, ErrFolderReparse) {
		return WhyReparse
	}
	if errors.Is(err, fs.ErrPermission) {
		return WhyDenied
	}
	return WhyError
}

func (w *walker) skip(path, why string, err error) {
	if !Expected(why) {
		w.cfg.Stats.ReadErrors.Add(1)
	}
	if w.cfg.OnSkip != nil {
		w.cfg.OnSkip(path, why, err)
	}
}

func (w *walker) process(j job) {
	st := w.cfg.Stats
	entries, err := w.cfg.ReadDir(j.path)
	if err != nil {
		w.skip(j.path, errWhy(err), err)
	}
	d := Dir{Path: j.path, Entries: entries, Inherit: j.inherit}
	for i := range entries {
		e := &entries[i]
		if e.Err == nil && IsSecretName(e.Name) {
			d.Rec.Secrets++
		}
		switch {
		case e.Err != nil:
			w.skip(env.Join(j.path, e.Name), errWhy(e.Err), e.Err)
		case e.Reparse:
			st.Reparse.Add(1)
			if e.Dir {
				w.skip(env.Join(j.path, e.Name), WhyReparse, nil)
			}
		case e.Mount:
			// The root of another file system below the start folder: the size, the file IDs and a move to the
			// Trash are valid on one volume only. A mount point above the start folder is not a problem.
			st.Mounts.Add(1)
			w.skip(env.Join(j.path, e.Name), WhyMount, nil)
		case e.Dir:
			d.Rec.Dirs++
		case e.Cloud:
			d.Rec.AddFile(e.Name, 0, e.Mod)
		default:
			d.Rec.AddFile(e.Name, e.Size, e.Mod)
		}
	}
	st.Dirs.Add(1)
	st.Files.Add(d.Rec.Files)
	st.Bytes.Add(d.Rec.Size)
	if st.sinceCurTick.Add(1)%64 == 1 {
		st.cur.Store(j.path)
	}
	var dec Decision
	if w.cfg.Visit != nil {
		dec = w.cfg.Visit(&d)
	}
	for i := range entries {
		e := &entries[i]
		if !e.Dir || e.Reparse || e.Mount || e.Err != nil {
			continue
		}
		if w.skips(e.Name) || dec.Skip[env.NameKey(e.Name)] {
			continue
		}
		w.q.push(job{path: env.Join(j.path, e.Name), inherit: dec.Child})
	}
}

// Measure adds up all files below one folder with the fast reader (phase 1). It obeys the same rules as Walk: no reparse point is
// entered. The walk starts at the folder and the record has the totals of the whole tree.
func Measure(ctx context.Context, path string, cfg Config) (Rec, error) {
	var mu sync.Mutex
	var total Rec
	cfg.Complete = true
	inner := cfg.Visit
	cfg.Visit = func(d *Dir) Decision {
		mu.Lock()
		total.Merge(&d.Rec)
		mu.Unlock()
		if inner != nil {
			return inner(d)
		}
		return Decision{}
	}
	err := Walk(ctx, []string{path}, cfg)
	return total, err
}
