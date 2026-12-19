package engine

import (
	"testing"

	"ravager/internal/env"
)

// skipUnlessWindows skips a test that needs a Windows profile (the fixture and the fake profile have the
// folders AppData, ProgramFiles and so on, which other systems do not have). Step P9 ports these tests.
func skipUnlessWindows(t *testing.T) {
	t.Helper()
	if env.Host != env.Windows {
		t.Skip("this test needs a Windows profile; step P9 ports it to the other systems")
	}
}

// windowsFake makes the fake profile of the host under root. It skips the test on a host that is not Windows.
func windowsFake(t *testing.T, root string) *env.Fake {
	t.Helper()
	skipUnlessWindows(t)
	return env.NewFake(root)
}
