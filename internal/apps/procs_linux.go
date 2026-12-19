//go:build linux

package apps

// Running returns the names of the processes that run now: comm, the first text of cmdline and the target of
// exe, from /proc. It returns nil when /proc cannot be read.
func Running() []string { return ScanProc("/proc") }
