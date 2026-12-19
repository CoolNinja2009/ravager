//go:build !windows

package shell

import (
	"errors"
	"time"

	"ravager/internal/recycle"
)

var errNoBin = errors.New("the Recycle Bin is not supported on this system")

// Volume reports that there is no Recycle Bin.
func (s *Shell) Volume(path string) (recycle.Volume, error) { return recycle.Volume{}, errNoBin }

// Hold asks for a hold link.
func (s *Shell) Hold() bool { return true }

// PathLimit reports no limit.
func (s *Shell) PathLimit(path string) int { return 0 }

// Move refuses every item.
func (s *Shell) Move(path string) (recycle.Receipt, error) {
	return recycle.Receipt{}, recycle.Keep(recycle.WhyNoBin, errNoBin)
}

// Record finds nothing.
func (s *Shell) Record(path string, r recycle.Receipt, since time.Time) (bool, error) {
	return false, errNoBin
}
