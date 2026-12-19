//go:build linux

package apps

import "ravager/internal/env"

// ReadSources makes the roots of Linux from the environment and asks rpm for the package names. The disk is
// read later, by Build. A source that is not there gives nothing.
func ReadSources(e env.Env) Sources {
	r := RootsFor(e)
	r.RPMNames, r.RPMFailed = queryRPM(e.LookPath)
	return Sources{Roots: r}
}
