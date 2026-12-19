//go:build !windows && !linux && !darwin

package recycle

import (
	"errors"
	"time"
)

var errNoRename = errors.New("a rename that never replaces an entry is not supported on this system")

// renameNoReplace refuses: this system has no rename that never replaces an entry.
func renameNoReplace(src, dst string) error { return errNoRename }

func whyOfRename(err error) string { return WhyMoveFailed }

func noFlag(err error) bool { return false }

func setDirTime(path string, t time.Time) error { return errNoRename }
