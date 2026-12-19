//go:build linux

package apps

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
)

// These tests read the real /proc and the real package lists. They only read. They must pass on a system with no
// apps. They did not run when they were written (no Linux system was available).

func TestRealRunningHasThisProcess(t *testing.T) {
	me := filepath.Base(os.Args[0])
	list := Running()
	if len(list) == 0 {
		t.Fatal("the process list is empty")
	}
	for _, n := range list {
		if RunningMatches(env.Linux, me, n) {
			return
		}
	}
	t.Fatalf("the process %q is not in the list of %d names", me, len(list))
}

func TestRealSourcesGiveNoPanic(t *testing.T) {
	e := env.NewFakeOS(env.Linux, t.TempDir())
	e.Vars["PATH"] = os.Getenv("PATH")
	s := ReadSources(e)
	if s.Roots == nil || s.Roots.DpkgInfoDir == "" {
		t.Fatalf("no roots: %+v", s.Roots)
	}
	ev := Build(s, e, Running())
	if _, ok := ev.Match(filepath.Base(os.Args[0])); !ok {
		t.Error("the running test program is not evidence")
	}
	_ = Reliable(env.Linux, ev) // can be false on a minimal system
}
