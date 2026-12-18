//go:build !windows

package fixture

import "time"

// SetCreated does nothing on other systems: they have no creation time that a program can set.
func SetCreated(path string, t time.Time) error { return nil }
