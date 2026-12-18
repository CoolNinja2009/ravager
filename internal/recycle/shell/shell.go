package shell

import (
	"sync/atomic"
	"testing"
)

// Shell is the Recycle Bin of Windows. It implements recycle.Bin.
type Shell struct{}

var realInTests atomic.Bool

// AllowInTests lets a test use the real Recycle Bin. Only the tests with the opt-in RAVAGER_REAL_BIN=1 call
// it, and they use fixture items only.
func AllowInTests() { realInTests.Store(true) }

// New makes the real bin. It panics under "go test" without AllowInTests, so a test cannot move a file to
// the real Recycle Bin by mistake.
func New() *Shell {
	if testing.Testing() && !realInTests.Load() {
		panic("shell: the real Recycle Bin must not be used in a test. Use recycle/fakebin.")
	}
	return &Shell{}
}
