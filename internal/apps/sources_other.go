//go:build !windows

package apps

// ReadSources gives nothing on other systems.
func ReadSources() Sources { return Sources{} }
