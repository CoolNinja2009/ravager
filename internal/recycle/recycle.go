// Package recycle moves items to the Recycle Bin. It is the only package that can delete, move or rename a
// file of the user (DESIGN.md section 4).
//
// A Bin is the mover of one kind: the Windows Shell (package recycle/shell) or a folder of a test (package
// recycle/fakebin). The Mover puts the barriers around a Bin:
//
//   - Before the move (Check): the volume is a fixed local drive, its Recycle Bin is not set to delete
//     immediately, the item is not larger than the capacity of the bin, and the item fits in the free part of
//     the bin (else Windows removes older items of the bin permanently).
//   - After the move (Move): the original path does not exist, and the Recycle Bin has a record for the
//     original path. When this check fails, the error is fatal and the clean run must stop.
//
// Ravager never deletes permanently. No code here falls back to a delete when the bin refuses an item.
package recycle

import (
	"errors"
	"fmt"
	"os"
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
	// WhyInUse: a process keeps a file of the item open.
	WhyInUse = "in_use"
	// WhyMoveFailed: the move failed for another reason. Error has the details.
	WhyMoveFailed = "move_failed"
	// WhyAfterCheck: the check after the move failed. This error is always fatal.
	WhyAfterCheck = "after_check"
	// WhyPartial: the move failed, but a part of the item is gone. This error is always fatal.
	WhyPartial = "partial_move"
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
	// NoRecycleFiles).
	NoBin bool
	// Capacity is the maximum size of the bin in bytes. 0 means that it is not known.
	Capacity int64
	// Used is the size of the items that are in the bin now, in bytes. -1 means that it is not known.
	Used int64
	// Source tells where the values came from (for the messages).
	Source string
}

// Receipt is what a Bin knows after a move.
type Receipt struct {
	// BinPath is the path of the item in the bin (for the Windows bin: ...\$Recycle.Bin\<SID>\$R...). It is
	// empty when the bin did not tell it.
	BinPath string
}

// Bin is one kind of Recycle Bin.
type Bin interface {
	// Volume reads the settings of the bin of the volume of a path. It changes nothing.
	Volume(path string) (Volume, error)
	// Move moves one item to the bin. It returns an *Error for an item that it did not move. It never deletes
	// permanently.
	Move(path string) (Receipt, error)
	// Record tells if the bin has a record of an item with this original path that was moved at or after
	// the time since.
	Record(path string, r Receipt, since time.Time) (bool, error)
}

// Mover moves items through a Bin, with the barriers before and after the move.
type Mover struct {
	Bin Bin
	// Now gives the time. The default is time.Now.
	Now func() time.Time
}

// New makes a mover for a bin.
func New(b Bin) *Mover { return &Mover{Bin: b, Now: time.Now} }

// Check runs the barriers before the move. size is the larger of the logical and the allocated size of the
// item. It changes nothing. A dry run calls it too.
func (m *Mover) Check(path string, size int64) error {
	v, err := m.Bin.Volume(path)
	if err != nil {
		return Keep(WhyBinUnknown, err)
	}
	switch {
	case !v.Fixed:
		return Keep(WhyNotFixed, nil)
	case v.NoBin:
		return Keep(WhyNoBin, fmt.Errorf("the Recycle Bin of the volume deletes items immediately (%s)", v.Source))
	case v.Capacity <= 0:
		// For a file that is too large for the bin, Windows announces a recycle and then deletes the file
		// permanently (DESIGN.md section 12, item 7). Only this barrier stops it, so it needs the capacity.
		return Keep(WhyBinUnknown, fmt.Errorf("the capacity of the Recycle Bin is not known (%s)", v.Source))
	case size > v.Capacity:
		return Keep(WhyTooLarge, fmt.Errorf("%d bytes, the bin takes %d bytes (%s)", size, v.Capacity, v.Source))
	case v.Used >= 0 && size > v.Capacity-v.Used:
		return Keep(WhyBinFull, fmt.Errorf("%d bytes, the bin has %d free bytes (%s)", size, v.Capacity-v.Used, v.Source))
	}
	return nil
}

// Move moves the item and runs the checks after the move. An error with Fatal set means that the result on
// the disk is not the expected one: the caller must stop the complete run.
func (m *Mover) Move(path string) error {
	now := time.Now
	if m.Now != nil {
		now = m.Now
	}
	// The time of a record can be a little before the time here (other clocks, rounding).
	since := now().Add(-2 * time.Second)
	r, err := m.Bin.Move(path)
	_, statErr := os.Lstat(env.Long(path))
	gone := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !gone {
		return Fatal(WhyAfterCheck, fmt.Errorf("cannot read the original path after the move: %w", statErr))
	}
	if err != nil {
		if IsFatal(err) {
			return err
		}
		if gone {
			// The bin refused the item, but the item is gone: maybe Windows deleted it.
			return Fatal(WhyAfterCheck, fmt.Errorf("the move failed (%v), but the item is gone", err))
		}
		return err
	}
	if !gone {
		return Fatal(WhyAfterCheck, errors.New("the move reported success, but the item is still there"))
	}
	ok, err := m.Bin.Record(path, r, since)
	if err != nil {
		return Fatal(WhyAfterCheck, fmt.Errorf("cannot read the Recycle Bin: %w", err))
	}
	if !ok {
		return Fatal(WhyAfterCheck, errors.New("the item is gone, but the Recycle Bin has no record of it"))
	}
	return nil
}
