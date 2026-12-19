package shell

import (
	"testing"

	"ravager/internal/env"

	"ravager/internal/recycle"
)

func TestPreDeleteAnswer(t *testing.T) {
	cases := []struct {
		flags uint32
		want  uint32
	}{
		{0, eAbort},                       // a permanent delete: stop it
		{tsfDeleteRecycleIfPossible, sOK}, // a move to the Recycle Bin
		{tsfDeleteRecycleIfPossible | 0x40, sOK},
		{0x40 | 0x400, eAbort}, // other flags, no recycle flag
		{^uint32(tsfDeleteRecycleIfPossible), eAbort},
	}
	for _, c := range cases {
		if got := preDeleteAnswer(c.flags); got != c.want {
			t.Errorf("flags 0x%X: 0x%X, want 0x%X", c.flags, got, c.want)
		}
	}
	if opFlags&fofxRecycleOnDelete == 0 || opFlags&fofAllowUndo == 0 || opFlags&fofNoUI != fofNoUI {
		t.Errorf("operation flags 0x%X", opFlags)
	}
	if fofNoUI != 0x614 {
		t.Errorf("FOF_NO_UI is 0x%X", fofNoUI)
	}
}

func TestWhyOfHR(t *testing.T) {
	for hr, want := range map[uint32]string{
		hrSharing: recycle.WhyInUse, hrSharingSrc: recycle.WhyInUse, hrRecycleTooBig: recycle.WhyTooLarge,
		hrRecycleForceNuke: recycle.WhyNoBin, hrRecyclePathLong: recycle.WhyPathTooLong, 0x80004005: recycle.WhyMoveFailed,
	} {
		if got := whyOfHR(hr); got != want {
			t.Errorf("0x%X: %s, want %s", hr, got, want)
		}
	}
}

func TestNewPanicsInTests(t *testing.T) {
	if realInTests.Load() {
		t.Skip("the opt-in is on")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("New must panic in a test without the opt-in")
		}
	}()
	New()
}

func TestInsideTarget(t *testing.T) {
	target := env.Key(`C:\x\cache`)
	for p, want := range map[string]bool{
		``: true, `C:\x\cache`: true, `c:\X\Cache\sub\a`: env.Host == env.Windows, `C:\x\cache2`: false, `C:\x`: false, `D:\other`: false,
	} {
		if got := insideTarget(p, target); got != want {
			t.Errorf("%q: %v", p, got)
		}
	}
	if smaller(0, 5) != 5 || smaller(5, 3) != 3 || smaller(3, 5) != 3 || smaller(5, 0) != 5 {
		t.Error("smaller")
	}
}
