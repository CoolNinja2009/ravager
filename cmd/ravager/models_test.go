package main

import (
	"strings"
	"testing"

	"ravager/internal/rank"
)

// TestModelsAreUsed checks that the program uses the embedded models when RAVAGER_MODELS is not "none".
func TestModelsAreUsed(t *testing.T) {
	r, err := rank.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	f := fakeProfile(t)
	delete(f.Vars, "RAVAGER_MODELS")
	code, o, _ := runCmd(t, f, "version")
	if code != 0 || !strings.Contains(o, "models "+r.Models()) {
		t.Fatalf("%d %q", code, o)
	}
	safeFolder(t, f)
	code, o, _ = runCmd(t, f, "scan", "--json")
	if code != 0 || !strings.Contains(o, `"models":"`+r.Models()+`"`) || !strings.Contains(o, `"model:`) {
		t.Fatalf("%d %s", code, o)
	}
	f.Vars["RAVAGER_MODELS"] = "none"
	if _, o, _ = runCmd(t, f, "scan", "--json"); !strings.Contains(o, `"models":"none"`) {
		t.Fatalf("RAVAGER_MODELS=none: %s", o)
	}
}
