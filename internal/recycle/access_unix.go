//go:build !windows

package recycle

// NeedsAdmin is false on macOS and Linux: Ravager has no elevated clean there, and a rename that is not
// permitted gives its own error.
func NeedsAdmin(path string) bool { return false }
