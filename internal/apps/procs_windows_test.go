//go:build windows

package apps

import (
	"strings"
	"testing"
)

func TestRunningHasNames(t *testing.T) {
	list := Running()
	if len(list) == 0 {
		t.Fatal("no process runs: the list is wrong")
	}
	found := false
	for _, n := range list {
		if n == "" {
			t.Fatal("an empty name")
		}
		if strings.HasSuffix(strings.ToLower(n), ".exe") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no name ends with .exe: %v", list[:min(5, len(list))])
	}
}
