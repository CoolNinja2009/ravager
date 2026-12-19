//go:build windows

package main

import (
	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/shell"
)

// realBin makes the Recycle Bin of Windows. It panics in a test without the opt-in of the real-bin tests.
func realBin(env.Env) recycle.Bin { return shell.New() }
