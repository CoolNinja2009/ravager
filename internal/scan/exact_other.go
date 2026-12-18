//go:build !windows

package scan

import "errors"

// ReadDirExact uses the fast reader on other systems: Alloc = Size, ID = 0 and Exact = false.
func ReadDirExact(path string) ([]Entry, error) { return ReadDir(path) }

// FileLinks is not supported on other systems.
func FileLinks(path string) (links uint32, id uint64, err error) { return 0, 0, errors.ErrUnsupported }

// quietLinkError is true for each error, because the link check does not exist on other systems.
func quietLinkError(error) bool { return true }
