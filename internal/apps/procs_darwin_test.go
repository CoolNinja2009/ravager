//go:build darwin

package apps

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
)

// These tests read the real process table and the real app folders. They only read. They must pass on a system
// with no third-party apps. They did not run when they were written (no macOS system was available).

func TestRealRunningHasThisProcess(t *testing.T) {
	me := filepath.Base(os.Args[0])
	list := Running()
	if len(list) == 0 {
		t.Fatal("the process list is empty")
	}
	for _, n := range list {
		if RunningMatches(env.Darwin, me, n) {
			return
		}
	}
	t.Fatalf("the process %q is not in the list of %d names", me, len(list))
}

func TestRealProcArgs2OfThisProcess(t *testing.T) {
	raw, err := unix.SysctlRaw("kern.procargs2", os.Getpid())
	if err != nil {
		t.Skip("the system refuses kern.procargs2: " + err.Error())
	}
	p, ok := ParseProcArgs2(raw)
	if !ok {
		t.Fatalf("no program path in %d bytes", len(raw))
	}
	if filepath.Base(p) != filepath.Base(os.Args[0]) {
		t.Errorf("the program path is %q, the test is %q", p, os.Args[0])
	}
}

func TestRealSourcesGiveNoPanic(t *testing.T) {
	e := env.NewFakeOS(env.Darwin, t.TempDir())
	e.Vars["PATH"] = os.Getenv("PATH")
	s := ReadSources(e)
	if s.Roots == nil || s.Roots.ReceiptsDir == "" {
		t.Fatalf("no roots: %+v", s.Roots)
	}
	// The fake has app folders below the temporary folder. Add the real ones for this read.
	s.Roots.AppFolders = append(s.Roots.AppFolders, "/Applications", "/System/Applications")
	ev := Build(s, e, Running())
	if ev.Len() == 0 {
		t.Error("the evidence is empty")
	}
}
