// Package recycle moves items to the Recycle Bin. It is the only package that can delete, move or rename a
// file of the user (DESIGN.md section 4).
//
// A Bin is the mover of one kind: the Windows Shell (package recycle/shell), the Trash of Linux and macOS
// (package recycle/trash) or a folder of a test (package recycle/fakebin). The Mover puts the barriers around a
// Bin:
//
//   - Before the move (Check): the volume is a fixed local drive, its bin is not set to delete immediately (or
//     the volume has a usable Trash), the item is not larger than the capacity of the bin, and the item fits in
//     the free part of the bin (else Windows removes older items of the bin permanently). A bin without a
//     capacity limit (Volume.NoLimit, the Trash) skips the two size barriers only.
//   - After the move (Move): the original path does not exist, and the bin has a record for the original
//     path. When this check fails, the error is fatal and the clean run must stop.
//
// When a bin has a path limit (the Recycle Bin of Windows), a folder with a path that is too long is folded
// before the move: renames inside the item make all paths short (fold.go, DESIGN.md section 8, "Long
// paths"). When the move does not succeed, the fold is undone.
//
// Only Purge deletes permanently, and only an item that the caller checked with CheckDelete (clean --delete-safe).
// No code here falls back to a delete when the bin refuses an item.
package recycle

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"ravager/internal/env"
)

// The why codes of a kept item.
const (
	// WhyNotFixed: the item is not on a fixed local drive (a network or removable drive has no Recycle Bin).
	WhyNotFixed = "not_fixed_drive"
	// WhyNoBin: the Recycle Bin of the volume is off (NukeOnDelete or the policy NoRecycleFiles).
	WhyNoBin = "no_recycle_bin"
	// WhyTooLarge: the item is larger than the capacity of the Recycle Bin. Windows would delete it permanently.
	WhyTooLarge = "too_large_for_bin"
	// WhyBinFull: the item does not fit in the free part of the bin. Windows would permanently remove older
	// items of the bin to make space.
	WhyBinFull = "bin_full"
	// WhyBinUnknown: the settings of the Recycle Bin of the volume could not be read.
	WhyBinUnknown = "bin_unknown"
	// WhyPermanent: Windows was about to delete the item permanently, and the progress sink stopped it.
	WhyPermanent = "permanent_delete"
	// WhyPathTooLong: a path in the item is too long for the Recycle Bin.
	WhyPathTooLong = "path_too_long"
	// WhyNoHold: the hold link of a file (a hard link that keeps the data while the file moves) cannot be made.
	WhyNoHold = "no_hold_link"
	// WhyUnexpected: Windows announced an operation on another item, or an operation that is not a delete.
	WhyUnexpected = "unexpected_item"
	// WhyInUse: a process keeps a file of the item open.
	WhyInUse = "in_use"
	// WhyNeedsAdmin: this process has no right to move the item. An elevated clean can move it (NeedsAdmin).
	WhyNeedsAdmin = "needs_admin"
	// WhyMoveFailed: the move failed for another reason. Error has the details.
	WhyMoveFailed = "move_failed"
	// WhyReparse: a path is a link (a junction, a symbolic link or another reparse point). Unfold and the Trash
	// use it.
	WhyReparse = "reparse"
	// WhyMount: the item is the root of another file system (macOS and Linux). The Trash uses it. It is the
	// same code as the why "mount" of the engine.
	WhyMount = "mount"
	// WhyNoFold: the folder has no fold to undo (no folder .ravager-long or no manifest). Unfold uses it.
	WhyNoFold = "no_fold"
	// WhyBadManifest: the manifest of a fold is not valid. Unfold changes nothing.
	WhyBadManifest = "bad_manifest"
	// WhyAfterCheck: the check after the move failed. This error is always fatal.
	WhyAfterCheck = "after_check"
	// WhyPartial: the move failed, but a part of the item is gone. This error is always fatal.
	WhyPartial = "partial_move"
	// WhyNoDelete: the bin of this system cannot take an item for a permanent delete (Purge).
	WhyNoDelete = "no_delete"
)

// Error is the error of a check or a move. A fatal error stops the complete clean run.
type Error struct {
	Why   string
	Fatal bool
	Err   error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Why
	}
	return e.Why + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Keep makes the error of a kept item.
func Keep(why string, err error) *Error { return &Error{Why: why, Err: err} }

// Fatal makes an error that stops the run.
func Fatal(why string, err error) *Error { return &Error{Why: why, Fatal: true, Err: err} }

// IsFatal tells if an error must stop the run. An error that is not an *Error is fatal, because its effect is
// not known.
func IsFatal(err error) bool {
	if err == nil {
		return false
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Fatal
	}
	return true
}

// WhyOf gives the why code of an error.
func WhyOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Why
	}
	return WhyMoveFailed
}

// Volume tells what the Recycle Bin of the volume of a path can take.
type Volume struct {
	Fixed bool // the volume is a fixed local drive
	// NoBin is true when the bin of the volume deletes items immediately (NukeOnDelete, or the policy
	// NoRecycleFiles), or when the volume has no usable Trash (macOS and Linux; Source tells why).
	NoBin bool
	// NoLimit is true when the bin has no capacity limit (the Trash of macOS and Linux). Check then skips the
	// size barriers and keeps each other barrier. Capacity and Used are not used.
	NoLimit bool
	// Capacity is the maximum size of the bin in bytes. 0 means that it is not known.
	Capacity int64
	// Used is the size of the items that are in the bin now, in bytes. -1 means that it is not known.
	Used int64
	// Source tells where the values came from (for the messages).
	Source string
}

// Receipt is what a Bin knows after a move.
type Receipt struct {
	// BinPath is the path of the item in the bin (for the Windows bin: ...\$Recycle.Bin\<SID>\$R...; for the
	// Trash: the path in the trash folder). It is empty when the bin did not tell it.
	BinPath string
}

// Outcome tells what a check or a move did, or what a move would do.
type Outcome struct {
	// Folded is the number of parts of the fold of the item (0: no fold). After a check, it is the number
	// of parts that the move would fold.
	Folded int
	// BinPath is the path of the item in the bin after a move, when the bin tells it.
	BinPath string
}

// Bin is one kind of Recycle Bin.
type Bin interface {
	// Volume reads the settings of the bin of the volume of a path. It changes nothing. An error that is an
	// *Error (not fatal) keeps the item with its why code; another error keeps it with bin_unknown.
	Volume(path string) (Volume, error)
	// PathLimit gives the largest length (in UTF-16 code units) of a relative path inside the item that the
	// bin takes for this item, with a margin. 0 means no limit. A value below 0 means that the path of the
	// item itself is too long for the bin. It changes nothing.
	PathLimit(path string) int
	// Move moves one item to the bin. It returns an *Error for an item that it did not move. It never deletes
	// permanently.
	Move(path string) (Receipt, error)
	// Record tells if the bin has a record of an item with this original path that was moved at or after
	// the time since. An error that is an *Error has the full text of the failed check.
	Record(path string, r Receipt, since time.Time) (bool, error)
	// Hold tells if the mover must make a hold link before the move of a regular file. The Recycle Bin of
	// Windows needs it (it can delete a file permanently). The Trash does not: one rename cannot delete a file.
	Hold() bool
}

// Direct is a Bin that can move an item with one rename into the folder of the bin (the Recycle Bin of
// Windows). The time does not depend on the number of files in the item, and one rename cannot delete a file.
type Direct interface {
	// Root gives the root of the volume of a path. The settings and the used size of the bin are read one time
	// for each root and mover.
	Root(path string) (string, error)
	// MoveDirect moves the item. False means that it changed nothing: the mover then uses Move.
	MoveDirect(path string, size int64) (Receipt, bool)
}

// Mover moves items through a Bin, with the barriers before and after the move. Check and Move can run at the
// same time for different items.
type Mover struct {
	Bin Bin
	// Now gives the time. The default is time.Now.
	Now func() time.Time

	mu    sync.Mutex
	vols  map[string]Volume  // a Direct bin: the settings of each root
	taken map[string]int64   // the space of the bin that the items of this mover take, for each root
	ready map[string]checked // the items that passed Check
	purge map[string]bool    // the items in the bin that Purge can delete
}

// checked is what Check keeps for Move.
type checked struct {
	root string
	size int64
	plan *Plan
	// direct: the item is for Purge. When the rename is not possible, it stays.
	direct bool
}

// volume gives the settings of the bin for an item, and the root of a Direct bin.
func (m *Mover) volume(path string) (Volume, string, error) {
	d, ok := m.Bin.(Direct)
	if !ok {
		v, err := m.Bin.Volume(path)
		return v, "", err
	}
	root, err := d.Root(path)
	if err != nil {
		return Volume{}, "", err
	}
	root = env.Key(root)
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.vols[root]
	if !ok {
		if v, err = m.Bin.Volume(path); err != nil {
			return v, "", err
		}
		if m.vols == nil {
			m.vols, m.taken = map[string]Volume{}, map[string]int64{}
		}
		m.vols[root] = v
	}
	return v, root, nil
}

// take keeps space in the bin for an item. False: another item took it.
func (m *Mover) take(path, root string, v Volume, size int64, p *Plan) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if root != "" && !v.NoLimit {
		if size > v.Capacity-v.Used-m.taken[root]-Margin(v.Capacity) {
			return false
		}
		m.taken[root] += size
	}
	if m.ready == nil {
		m.ready = map[string]checked{}
	}
	m.ready[env.Key(path)] = checked{root: root, size: size, plan: p}
	return true
}

// New makes a mover for a bin.
func New(b Bin) *Mover { return &Mover{Bin: b, Now: time.Now} }

// Margin gives the space that must stay free in the bin after the move: 1 % of the capacity or 16 MiB, the
// larger of the two. MaxCapacity is in megabytes, and Windows does not document its comparison.
func Margin(capacity int64) int64 {
	m := capacity / 100
	if m < 16<<20 {
		m = 16 << 20
	}
	return m
}

// Check runs the barriers before the move. size is the larger of the logical and the allocated size of the
// item. It also makes the plan of the fold, so the outcome tells how many parts a move would fold. It
// changes nothing. A dry run calls it too.
func (m *Mover) Check(path string, size int64) (Outcome, error) {
	v, root, err := m.volume(path)
	if err != nil {
		// A bin can refuse the item itself with a why code (the Trash: reparse or mount). It keeps the item.
		var re *Error
		if errors.As(err, &re) && !re.Fatal {
			return Outcome{}, re
		}
		return Outcome{}, Keep(WhyBinUnknown, err)
	}
	switch {
	case !v.Fixed:
		if v.Source != "" && v.NoLimit {
			return Outcome{}, Keep(WhyNotFixed, errors.New(v.Source))
		}
		return Outcome{}, Keep(WhyNotFixed, nil)
	case v.NoBin && v.NoLimit:
		return Outcome{}, Keep(WhyNoBin, fmt.Errorf("the volume has no usable Trash: %s", v.Source))
	case v.NoBin:
		return Outcome{}, Keep(WhyNoBin, fmt.Errorf("the Recycle Bin of the volume deletes items immediately (%s)", v.Source))
	case v.NoLimit:
		// The Trash: one rename on the same file system. It needs no free space, and nothing removes older
		// items to make space. Only the size barriers are skipped.
	case v.Capacity <= 0:
		// For a file that is too large for the bin, Windows announces a recycle and then deletes the file
		// permanently (DESIGN.md section 12, item 7). The barriers need the capacity.
		return Outcome{}, Keep(WhyBinUnknown, fmt.Errorf("the capacity of the Recycle Bin is not known (%s)", v.Source))
	case v.Used < 0:
		return Outcome{}, Keep(WhyBinUnknown, fmt.Errorf("the used size of the Recycle Bin is not known (%s)", v.Source))
	case size > v.Capacity:
		return Outcome{}, Keep(WhyTooLarge, fmt.Errorf("%d bytes, the bin takes %d bytes (%s)", size, v.Capacity, v.Source))
	}
	if free := v.Capacity - v.Used - Margin(v.Capacity); !v.NoLimit && size > free {
		return Outcome{}, Keep(WhyBinFull, fmt.Errorf("%d bytes, the bin has %d free bytes after a margin of %d bytes (%s)",
			size, v.Capacity-v.Used, Margin(v.Capacity), v.Source))
	}
	p, err := m.plan(path)
	if err != nil {
		return Outcome{}, err
	}
	if !m.take(path, root, v, size, p) {
		return Outcome{}, Keep(WhyBinFull, fmt.Errorf("%d bytes, and the other items of this run need the free part of the bin (%s)", size, v.Source))
	}
	return Outcome{Folded: len(p.Parts)}, nil
}

// plan makes the plan of the fold for the limit of the bin. A plan with no parts means: no fold.
func (m *Mover) plan(path string) (*Plan, error) {
	limit := m.Bin.PathLimit(path)
	if limit == 0 {
		return &Plan{Item: path}, nil
	}
	return PlanFold(path, limit)
}

// Move moves the item and runs the checks after the move. An error with Fatal set means that the result on
// the disk is not the expected one: the caller must stop the complete run.
//
// For a regular file, when the bin asks for it (Bin.Hold), Move first makes a hold link: a hard link to the
// file in the same folder. When the file is gone after the move and the bin has no record of it (Windows
// deleted it permanently), the hold link still has the data, and Move renames it back to the original name.
// The sink of the shell cannot stop the permanent delete of a single file that is too large for the bin
// (DESIGN.md section 8). A bin without a hold link (the Trash) gets the same checks after the move: an item
// that is gone without a record stops the run, but there is no hold link to restore from.
//
// For a folder with a path that is too long for the bin, Move first folds the item (fold.go). When the move
// does not succeed and the item is still there, Move undoes the fold. When the undo fails, the error is fatal,
// and the manifest stays in the item for "ravager unfold".
//
// A Direct bin gets the item with one rename. When that is not possible, the item goes through Bin.Move.
func (m *Mover) Move(path string) (Outcome, error) {
	m.mu.Lock()
	c, isChecked := m.ready[env.Key(path)]
	delete(m.ready, env.Key(path))
	m.mu.Unlock()
	o, err := m.move(path, c)
	if err != nil && isChecked && c.root != "" {
		m.mu.Lock()
		m.taken[c.root] -= c.size
		m.mu.Unlock()
	}
	if err == nil && c.direct {
		m.mu.Lock()
		if m.purge == nil {
			m.purge = map[string]bool{}
		}
		m.purge[env.Key(o.BinPath)] = true
		m.mu.Unlock()
	}
	return o, err
}

func (m *Mover) move(path string, c checked) (Outcome, error) {
	now := time.Now
	if m.Now != nil {
		now = m.Now
	}
	fi, err := os.Lstat(env.Long(path))
	if err != nil {
		return Outcome{}, Keep(WhyMoveFailed, err)
	}
	p := c.plan
	if p == nil {
		if p, err = m.plan(path); err != nil {
			return Outcome{}, err
		}
	}
	var fd *folding
	if len(p.Parts) > 0 {
		fd, err = fold(p)
		if err != nil {
			return Outcome{}, err
		}
	}
	// The time of a record can be a little before the time here (other clocks, rounding).
	since := now().Add(-2 * time.Second)
	var r Receipt
	var moveErr error
	direct := false
	if d, ok := m.Bin.(Direct); ok && c.plan != nil {
		r, direct = d.MoveDirect(path, c.size)
	}
	if c.direct && !direct {
		return Outcome{}, Keep(WhyInUse, errors.New("the item could not leave its place in one step"))
	}
	hold := ""
	if !direct && fi.Mode().IsRegular() && m.Bin.Hold() {
		hold, err = makeHold(path)
		if err != nil {
			return Outcome{}, Keep(WhyNoHold, err)
		}
	}
	if !direct {
		r, moveErr = m.Bin.Move(path)
	}
	_, statErr := os.Lstat(env.Long(path))
	gone := errors.Is(statErr, os.ErrNotExist)
	var result error
	recorded := false
	switch {
	case statErr != nil && !gone:
		result = Fatal(WhyAfterCheck, fmt.Errorf("cannot read the original path after the move: %w", statErr))
	case moveErr != nil && IsFatal(moveErr):
		result = moveErr
	case moveErr != nil && gone:
		// The bin refused the item, but the item is gone: maybe Windows deleted it.
		result = Fatal(WhyAfterCheck, fmt.Errorf("the move failed (%v), but the item is gone", moveErr))
	case moveErr != nil:
		result = moveErr
	case !gone:
		result = Fatal(WhyAfterCheck, errors.New("the move reported success, but the item is still there"))
	default:
		ok, err := m.Bin.Record(path, r, since)
		switch {
		case err != nil:
			var re *Error
			if errors.As(err, &re) && re.Err != nil {
				// The bin tells the failed check itself (the Trash names the path in the trash folder).
				result = Fatal(WhyAfterCheck, re.Err)
			} else {
				result = Fatal(WhyAfterCheck, fmt.Errorf("cannot read the Recycle Bin: %w", err))
			}
		case !ok:
			result = Fatal(WhyAfterCheck, errors.New("the item is gone, but the Recycle Bin has no record of it"))
		default:
			recorded = true
		}
	}
	out := Outcome{BinPath: r.BinPath}
	if fd != nil {
		out.Folded = len(fd.parts)
		switch {
		case result == nil:
		case statErr == nil:
			// The item is still at its place: put the parts back.
			if uerr := fd.undo(); uerr != nil {
				result = Fatal(WhyAfterCheck, fmt.Errorf("%v. The undo of the fold failed: %v. The manifest %s stays. Run \"ravager unfold %s\"",
					result, uerr, fd.manifest(), path))
			}
		default:
			result = Fatal(WhyAfterCheck, fmt.Errorf("%v. The item was folded: the manifest is %s", result, fd.manifest()))
		}
	}
	if result != nil {
		out.BinPath = ""
	}
	if hold == "" {
		return out, result
	}
	if statErr != nil && !gone {
		// The state of the file is not known: keep the hold link.
		return out, Fatal(WhyAfterCheck, fmt.Errorf("%v. The hold link %s keeps the data", result, hold))
	}
	return out, releaseHold(path, hold, gone, recorded, result)
}

// makeHold makes the hold link of a file: <name>.ravager-hold-<hex> in the same folder.
func makeHold(path string) (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	hold := path + ".ravager-hold-" + hex.EncodeToString(b)
	if err := os.Link(env.Long(path), env.Long(hold)); err != nil {
		return "", fmt.Errorf("cannot make the hold link %s: %w", hold, err)
	}
	return hold, nil
}

// releaseHold removes the hold link when the file is in the bin or still in its place. When the file is gone
// and the bin has no record of it, it renames the hold link back to the original name.
func releaseHold(path, hold string, gone, recorded bool, result error) error {
	if !gone || recorded {
		if err := os.Remove(env.Long(hold)); err != nil {
			if result == nil {
				result = Fatal(WhyAfterCheck, fmt.Errorf("the item is in the Recycle Bin, but the hold link %s cannot be removed: %w", hold, err))
			}
		}
		return result
	}
	if result == nil {
		result = Fatal(WhyAfterCheck, errors.New("the item is gone without a record in the Recycle Bin"))
	}
	why := WhyOf(result)
	var re *Error
	if errors.As(result, &re) && re.Err != nil {
		result = re.Err
	}
	if err := RenameNoReplace(hold, path); err != nil {
		return Fatal(why, fmt.Errorf("%v. Ravager could not restore the file: the data is in %s (%v)", result, hold, err))
	}
	return Fatal(why, fmt.Errorf("%v. Ravager restored the file from its hold link", result))
}
