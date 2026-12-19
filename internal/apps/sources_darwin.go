//go:build darwin

package apps

import "ravager/internal/env"

// ReadSources makes the roots of macOS from the environment. The disk is read later, by Build.
func ReadSources(e env.Env) Sources { return Sources{Roots: RootsFor(e)} }
