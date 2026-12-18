//go:build !windows

package apps

// Running returns nothing on other systems.
func Running() []string { return nil }
