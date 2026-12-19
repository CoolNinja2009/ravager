//go:build darwin || linux

// Package fixtime sets the times of the files of a fixture. See times_windows.go.
package fixtime

import "time"

// Settable is false on macOS and Linux: a program cannot set the creation time of a file there (the effect of
// utimes on the birth time is not sure on macOS, and Linux has no call for it). SetCreated does nothing. A
// test gives the creation time to the reader of the engine through Times.
const Settable = false

// SetCreated does nothing on macOS and Linux. It always returns nil. Use Times.SetCreated to keep the time.
func SetCreated(path string, t time.Time) error { return nil }
