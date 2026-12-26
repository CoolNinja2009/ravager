package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/recycle"
	"ravager/internal/scan"
)

// The why codes of clean (DESIGN.md section 8). The engine and the recycle package give other codes too.
const (
	WhyIDMismatch   = "id_mismatch"
	WhyInsideOther  = "inside_other"
	WhyMissing      = "missing"
	WhyNotCandidate = "not_candidate"
	WhyRuleChanged  = "rule_changed"
	WhyGroupChanged = "group_changed"
	WhyKindChanged  = "kind_changed"
	WhyReviewFlag   = "review_needs_flag"
	WhyBlocked      = "blocked"
	WhyReparse      = "reparse"
	WhyCancelled    = "cancelled"
	// WhyMount: the item is a mount point, or has a mount point inside (macOS and Linux).
	WhyMount = scan.WhyMount
)

// CleanItem is one item of the file of clean --from.
type CleanItem struct {
	Line  int // the line number in the file
	ID    string
	Path  string
	Kind  string // optional
	Group string // optional
	Rule  string // optional
}

// The types of lines that the file can have and that clean ignores.
var ignoredTypes = map[string]bool{"hello": true, "progress": true, "skipped": true, "done": true, "explain": true,
	"rules": true, "rule": true, "detector": true, "builtin": true, "clean": true, "error": true, "part": true}

// ReadCleanList reads the file of clean --from: JSON lines. It takes the lines of type candidate, and the
// lines that have no type but an id and a path. It ignores the other known types and empty lines. Any other
// line is an error, and the caller must not move anything.
//
// The text can be UTF-8, UTF-8 with a BOM, or UTF-16 LE or BE with a BOM (Windows PowerShell 5.1 writes
// "ravager scan --json > file" as UTF-16 LE). Text that is not valid is an error.
func ReadCleanList(r io.Reader) ([]CleanItem, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	text, err := decodeText(raw)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var items []CleanItem
	n := 0
	for sc.Scan() {
		n++
		line := sc.Bytes()
		if len(trimSpace(line)) == 0 {
			continue
		}
		var m struct {
			V     *int    `json:"v"`
			Type  *string `json:"type"`
			ID    string  `json:"id"`
			Path  string  `json:"path"`
			Kind  string  `json:"kind"`
			Group string  `json:"group"`
			Rule  string  `json:"rule"`
		}
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, fmt.Errorf("line %d: not a JSON object: %v", n, err)
		}
		if m.V != nil && *m.V != out.Version {
			return nil, fmt.Errorf("line %d: format version %d is not known", n, *m.V)
		}
		if m.Type != nil && *m.Type != "candidate" {
			if ignoredTypes[*m.Type] {
				continue
			}
			return nil, fmt.Errorf("line %d: type %q is not known", n, *m.Type)
		}
		if m.ID == "" || m.Path == "" {
			return nil, fmt.Errorf("line %d: an item needs an id and a path", n)
		}
		if !env.IsAbs(m.Path) {
			return nil, fmt.Errorf("line %d: the path %q is not absolute", n, m.Path)
		}
		if m.Group != "" && m.Group != "safe" && m.Group != "review" {
			return nil, fmt.Errorf("line %d: group %q is not known", n, m.Group)
		}
		items = append(items, CleanItem{Line: n, ID: m.ID, Path: m.Path, Kind: m.Kind, Group: m.Group, Rule: m.Rule})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

// CleanOptions are the options of clean.
type CleanOptions struct {
	Limits detect.Thresholds // the thresholds of the built-in detectors, as for explain
	DryRun bool              // do the checks and the barriers before the move, but move nothing
	Review bool              // also move items of the group review
	// DeleteSafe deletes the items that are safe and that a program makes again (Detail.Regenerable)
	// permanently. The other items go to the Recycle Bin.
	DeleteSafe bool
	// DeleteMade deletes each item that a program makes again permanently, also of the group review.
	DeleteMade bool
}

// CleanSummary is the result of clean.
type CleanSummary struct {
	Cleaned, WouldClean, Kept           int
	BytesCleaned, BytesWould, BytesKept int64
	Stopped                             bool // a fatal error stopped the run
}

// Clean moves the listed items to the Recycle Bin through the mover. For each item, immediately before the
// move, it runs the checks of DESIGN.md section 8 again. A fatal error of the mover stops the run at once.
func (e *Engine) Clean(ctx context.Context, items []CleanItem, m *recycle.Mover, o CleanOptions, sink out.CleanSink) CleanSummary {
	t0 := time.Now()
	sink.Hello(out.Hello{Tool: "ravager", Version: Version, Rules: e.Pack.Version, Models: e.modelsName(),
		OS: string(e.Env.OS())})
	var sum CleanSummary
	// Each path one time, in the order of the file.
	seen := map[string]bool{}
	var list []CleanItem
	for _, it := range items {
		k := env.Key(it.Path)
		if !seen[k] {
			seen[k] = true
			list = append(list, it)
		}
	}
	e.shared = &shared{}
	defer func() { e.shared = nil }()
	// An item is inside another listed item when a folder above it is in the list.
	insideOther := func(p string) bool {
		k := env.Key(p)
		for up := filepath.Dir(k); up != k; k, up = up, filepath.Dir(up) {
			if seen[up] {
				return true
			}
		}
		return false
	}
	var mu sync.Mutex // sum, again and the lines
	var again []CleanItem
	// one does the work of an item. alone: no other item changes the disk at the same time.
	one := func(it CleanItem, alone bool) {
		if e.shared.isStopped() {
			return
		}
		if ctx.Err() != nil {
			// A cancel (Ctrl+C, or the end of standard input with --stdin-cancel): each item that remains is kept
			// with the values of the file, so each item of the file gets one line.
			mu.Lock()
			defer mu.Unlock()
			sum.Stopped = true
			sum.Kept++
			sink.CleanItem(out.CleanLine{ID: it.ID, Path: filepath.Clean(env.Short(it.Path)), Kind: it.Kind,
				Group: it.Group, Rule: it.Rule, Result: out.ResultKept, Why: WhyCancelled, BlockedBy: []string{}})
			return
		}
		line, fatal := e.cleanOne(ctx, it, insideOther(it.Path), m, o)
		mu.Lock()
		defer mu.Unlock()
		if fatal == errStopped {
			return
		}
		if fatal != nil {
			sink.CleanError(out.CleanError{Path: line.Path, Why: recycle.WhyOf(fatal), Error: fatal.Error()})
			sum.Stopped = true
			return
		}
		if !alone && line.Result == out.ResultKept && unsteady[line.Why] {
			again = append(again, it)
			return
		}
		if line.Why == WhyCancelled {
			sum.Stopped = true
		}
		switch line.Result {
		case out.ResultCleaned:
			sum.Cleaned++
			sum.BytesCleaned += line.Size
		case out.ResultWouldClean:
			sum.WouldClean++
			sum.BytesWould += line.Size
		default:
			sum.Kept++
			sum.BytesKept += line.Size
		}
		sink.CleanItem(line)
	}
	defer e.reportRemoved(sink, o)()
	if n := e.cleanWorkers(len(list)); n <= 1 {
		for _, it := range list {
			one(it, true)
		}
	} else {
		next := make(chan CleanItem)
		var wg sync.WaitGroup
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for it := range next {
					one(it, false)
				}
			}()
		}
		for _, it := range list {
			next <- it
		}
		close(next)
		wg.Wait()
		for _, it := range again {
			one(it, true)
		}
	}
	if d, ok := m.Bin.(interface{ Done() }); ok && sum.Cleaned > 0 {
		d.Done()
	}
	sink.CleanDone(out.CleanDone{DryRun: o.DryRun, Cleaned: sum.Cleaned, WouldClean: sum.WouldClean, Kept: sum.Kept,
		BytesCleaned: sum.BytesCleaned, BytesWouldClean: sum.BytesWould, BytesKept: sum.BytesKept, Stopped: sum.Stopped,
		ElapsedMS: time.Since(t0).Milliseconds()})
	return sum
}

// unsteady are the answers that can come from a folder of the same project that left at the same time. These
// items get their check again, alone, at the end.
var unsteady = map[string]bool{WhyNotCandidate: true, WhyRuleChanged: true, WhyGroupChanged: true, WhyKindChanged: true,
	WhyReviewFlag: true, whyWaited: true}

// whyWaited: the item waited longer than maxWait for its move. It never comes out of Clean.
const (
	whyWaited = "waited"
	maxWait   = 2 * time.Second
)

// errStopped: a fatal error of another item stopped the run before this item moved.
var errStopped = errors.New("the run stopped")

// cleanWorkers gives the number of items that a clean checks and moves at the same time. The time is mostly
// reads of the disk.
func (e *Engine) cleanWorkers(items int) int {
	n := e.CleanWorkers
	if n == 0 {
		n = min(max(runtime.NumCPU(), 4), 16)
	}
	return min(n, items)
}

// shared is what the items of a clean use together. The processes and the installed apps are not older than
// sharedAge, because an app can start during the run.
type shared struct {
	mu    sync.Mutex
	at    time.Time
	procs []string
	ev    *apps.Evidence
	keys  sync.Once
	rules []string

	moving  sync.Mutex // held during a move
	stopped bool       // a move had a fatal error; with moving

	removed atomic.Int64 // the files that Purge deleted
}

func (s *shared) isStopped() bool {
	s.moving.Lock()
	defer s.moving.Unlock()
	return s.stopped
}

// loose are the categories with files that do not need each other: a program that has one open loses nothing when the
// others go. A folder of a project is not loose.
var loose = map[string]bool{"shader": true, "temp": true}

const sharedAge = time.Second

// reportRemoved writes a progress line four times a second while files go permanently, because one item can have a
// million files. The returned function ends it.
func (e *Engine) reportRemoved(sink out.CleanSink, o CleanOptions) func() {
	p, ok := sink.(interface{ Progress(out.Progress) })
	if !ok || !(o.DeleteSafe || o.DeleteMade) || o.DryRun {
		return func() {}
	}
	s, stop, done := e.shared, make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		var last int64
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if n := s.removed.Load(); n != last {
					last = n
					p.Progress(out.Progress{Files: n})
				}
			}
		}
	}()
	return func() { close(stop); <-done }
}

func (s *shared) read(e *Engine, evidence bool) ([]string, *apps.Evidence) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at.IsZero() || time.Since(s.at) > sharedAge {
		s.procs, s.ev = nil, nil
		if e.Procs != nil {
			s.procs = e.Procs()
		}
		s.at = time.Now()
	}
	if evidence && s.ev == nil && e.Apps != nil {
		s.ev = e.Apps(s.procs)
	}
	return s.procs, s.ev
}

// cleanOne checks and moves one item. A non-nil error is fatal: the run must stop.
func (e *Engine) cleanOne(ctx context.Context, it CleanItem, inside bool, m *recycle.Mover, o CleanOptions) (out.CleanLine, error) {
	path := filepath.Clean(env.Short(it.Path))
	line := out.CleanLine{ID: it.ID, Path: path, Kind: it.Kind, Group: it.Group, Rule: it.Rule, Result: out.ResultKept,
		BlockedBy: []string{}}
	keep := func(why string, err error) (out.CleanLine, error) {
		line.Why = why
		if err != nil {
			line.Error = err.Error()
		}
		return line, nil
	}
	// 0. The id must be the id of the path. An item inside another listed item is not moved alone.
	if it.ID != idOf(path) {
		return keep(WhyIDMismatch, nil)
	}
	if inside {
		return keep(WhyInsideOther, nil)
	}
	// 1. The normalised path, and the Protected check again.
	if _, err := scan.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return keep(WhyMissing, nil)
		}
		return keep(WhyMissing, err)
	}
	if p := e.admit(path, protect.FromProject, nil); p.Protected {
		return keep(p.Why, nil)
	}
	// 2. The same evaluation as explain. The item must be a candidate of the same rule and group.
	ex, res := e.explain(ctx, path, Options{Limits: o.Limits})
	if ctx.Err() != nil {
		return keep(WhyCancelled, nil)
	}
	switch {
	case ex.Protected:
		return keep(ex.Why, nil)
	case !ex.Candidate || ex.Item == nil || res == nil:
		why := ex.Why
		if why == "" || why == "no_rule" {
			why = WhyNotCandidate
		}
		return keep(why, nil)
	}
	d := *ex.Item
	line.Kind, line.Size, line.Group, line.Rule = d.Kind, d.Size, d.Group, d.Rule
	// A mount point inside the item (also one that came after the scan: the measure of explain uses the same
	// reader): a move to the Trash would take the files of the other file system. Also with --review.
	if slices.Contains(d.Reasons, ReasonMountInside) {
		return keep(WhyMount, fmt.Errorf("another file system is mounted inside the item"))
	}
	switch {
	case it.Rule != "" && it.Rule != d.Rule:
		return keep(WhyRuleChanged, fmt.Errorf("the rule is now %s", d.Rule))
	case it.Group != "" && it.Group != d.Group:
		return keep(WhyGroupChanged, fmt.Errorf("the group is now %s", d.Group))
	case it.Kind != "" && it.Kind != d.Kind:
		return keep(WhyKindChanged, fmt.Errorf("the kind is now %s", d.Kind))
	case d.Group == "review" && !o.Review:
		return keep(WhyReviewFlag, nil)
	}
	// 3. No process of the rule runs.
	if len(d.BlockedBy) > 0 {
		line.BlockedBy = d.BlockedBy
		return keep(WhyBlocked, nil)
	}
	// 4. No link in the path, and the final path of an open handle is the path.
	if part := scan.ReparseInChain(path); part != "" {
		return keep(WhyReparse, fmt.Errorf("%s is a link", part))
	}
	fp, err := scan.FinalPath(path)
	if err != nil {
		return keep(WhyReparse, fmt.Errorf("cannot read the final path: %w", err))
	}
	if env.Key(fp) != env.Key(path) {
		return keep(WhyReparse, fmt.Errorf("the final path is %s", fp))
	}
	// 5. The barriers before the move, then the move.
	size := d.Size
	if res.rec.Size > size {
		size = res.rec.Size
	}
	line.Deleted = d.Regenerable && (o.DeleteMade || o.DeleteSafe && d.Group == "safe")
	var plan recycle.Outcome
	if line.Deleted {
		err = m.CheckDelete(path)
	} else {
		plan, err = m.Check(path, size)
	}
	if err != nil {
		line.Deleted = false
		return keep(recycle.WhyOf(err), err)
	}
	// The rights: the dry run and the clean give the same answer, and the clean starts no move that must fail.
	if recycle.NeedsAdmin(path) {
		line.Deleted = false
		return keep(recycle.WhyNeedsAdmin, nil)
	}
	if o.DryRun {
		line.Result, line.Folded = out.ResultWouldClean, plan.Folded
		return line, nil
	}
	// One move at a time: after a fatal error no other item leaves its place. An item that waited too long for its
	// turn gets its checks again.
	del := line.Deleted
	line.Deleted = false // until the item left its place
	moved, line, err := e.moveOne(ctx, m, path, line, d.Kind, res.rec.Files)
	if err == nil && del && line.Why == recycle.WhyInUse && d.Kind == "dir" && loose[d.Category] {
		// Programs have some files open. The other files go.
		cfg := scan.Config{Workers: e.Workers, ReadDir: e.ReadDir}
		m.PurgeParts(path, &e.shared.removed)
		now, merr := scan.MeasureExact(context.WithoutCancel(ctx), path, cfg, false)
		if merr == nil && now.Rec.Files < res.rec.Files {
			line.Result, line.Why, line.Error, line.Deleted = out.ResultCleaned, "", "", true
			line.Size, line.Left = max(d.Size-now.Alloc, 0), now.Alloc
			return line, nil
		}
	}
	if err != nil || line.Result != out.ResultCleaned || !del {
		return line, err
	}
	// The threads of several items delete at the same time.
	line.Deleted, line.BinPath = true, ""
	if err := m.Purge(moved.BinPath, &e.shared.removed); err != nil {
		line.Error = "a part is still in the Recycle Bin: " + err.Error()
	}
	return line, nil
}

// moveOne moves an item that passed its checks.
func (e *Engine) moveOne(ctx context.Context, m *recycle.Mover, path string, line out.CleanLine, kind string, files int64) (recycle.Outcome, out.CleanLine, error) {
	keep := func(why string, err error) (recycle.Outcome, out.CleanLine, error) {
		line.Why = why
		if err != nil {
			line.Error = err.Error()
		}
		return recycle.Outcome{}, line, nil
	}
	checked := time.Now()
	e.shared.moving.Lock()
	defer e.shared.moving.Unlock()
	switch {
	case e.shared.stopped:
		return recycle.Outcome{}, line, errStopped
	case ctx.Err() != nil:
		return keep(WhyCancelled, nil)
	case time.Since(checked) > maxWait:
		return keep(whyWaited, nil)
	}
	moved, err := m.Move(path)
	if err != nil {
		if recycle.IsFatal(err) {
			e.shared.stopped = true
			return recycle.Outcome{}, line, err
		}
		// The move failed and the item is there. A folder must still have all its files.
		if kind == "dir" {
			now, _ := scan.MeasureExact(ctx, path, scan.Config{Workers: e.Workers, ReadDir: e.ReadDir}, false)
			if now.Rec.Files < files {
				e.shared.stopped = true
				return recycle.Outcome{}, line, recycle.Fatal(recycle.WhyPartial, fmt.Errorf("the move failed (%v), and the folder has %d of %d files",
					err, now.Rec.Files, files))
			}
		}
		return keep(recycle.WhyOf(err), err)
	}
	line.Result, line.Folded, line.BinPath = out.ResultCleaned, moved.Folded, moved.BinPath
	return moved, line, nil
}

// decodeText gives the text of a file as UTF-8. It knows UTF-8 (with or without a BOM) and UTF-16 with a BOM.
func decodeText(b []byte) (string, error) {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		b = b[3:]
	case len(b) >= 2 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF)):
		le := b[0] == 0xFF
		b = b[2:]
		if len(b)%2 != 0 {
			return "", errors.New("the file is not valid UTF-16 text (an odd number of bytes)")
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			}
		}
		for i := 0; i < len(u); i++ {
			switch c := u[i]; {
			case c >= 0xD800 && c < 0xDC00:
				if i+1 >= len(u) || u[i+1] < 0xDC00 || u[i+1] >= 0xE000 {
					return "", errors.New("the file is not valid UTF-16 text (a broken surrogate pair)")
				}
				i++
			case c >= 0xDC00 && c < 0xE000:
				return "", errors.New("the file is not valid UTF-16 text (a broken surrogate pair)")
			}
		}
		return string(utf16.Decode(u)), nil
	}
	if !utf8.Valid(b) {
		return "", errors.New("the file is not valid UTF-8 text. Use UTF-8 or UTF-16 with a BOM")
	}
	return string(b), nil
}
