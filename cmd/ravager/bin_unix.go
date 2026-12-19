//go:build darwin || linux

package main

import (
	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/trash"
)

// realBin makes the Trash of the user of the environment. It panics in a test unless the environment is a
// fake one in the temporary folder.
func realBin(e env.Env) recycle.Bin { return trash.New(e) }
