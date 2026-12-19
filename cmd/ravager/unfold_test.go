package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

func TestUnfoldCommand(t *testing.T) {
	f := fakeProfile(t)
	// A folder with a deep path, folded and moved to a fake bin (as clean does).
	item := filepath.Join(t.TempDir(), "_cacache")
	deep := item
	for _, c := range []string{"a", "b", "c", "d"} {
		deep = filepath.Join(deep, strings.Repeat(c, 40))
	}
	deep = filepath.Join(deep, "deep.bin")
	os.MkdirAll(env.Long(filepath.Dir(deep)), 0o755)
	os.WriteFile(env.Long(deep), []byte("deep"), 0o644)
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	b.Limit = 100
	moved, err := recycle.New(b).Move(item)
	if err != nil || moved.Folded == 0 {
		t.Fatalf("%+v %v", moved, err)
	}
	rel, _ := filepath.Rel(item, deep)
	restored := filepath.Join(moved.BinPath, rel)

	code, o, er := runCmd(t, f, "unfold", moved.BinPath, "--json")
	if code != 0 {
		t.Fatalf("code %d: %s %s", code, o, er)
	}
	lines := strings.Split(strings.TrimSpace(o), "\n")
	var types []string
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil || m["v"] != float64(1) {
			t.Fatalf("bad line %q", l)
		}
		types = append(types, m["type"].(string))
		if m["type"] == "part" && (m["result"] != "restored" || m["path"] == "") {
			t.Errorf("part: %s", l)
		}
		if m["type"] == "done" && (m["removed"] != true || m["restored"] != float64(moved.Folded)) {
			t.Errorf("done: %s", l)
		}
	}
	if types[0] != "hello" || types[len(types)-1] != "done" || len(types) != 2+moved.Folded {
		t.Fatalf("lines: %v", types)
	}
	if got, err := os.ReadFile(env.Long(restored)); err != nil || string(got) != "deep" {
		t.Fatalf("the deep file is not back: %v", err)
	}
	// Again: there is no fold now. The command refuses and changes nothing.
	code, o, _ = runCmd(t, f, "unfold", moved.BinPath, "--json")
	if code != 3 || !strings.Contains(o, `"why":"no_fold"`) {
		t.Fatalf("no fold: %d %s", code, o)
	}
	code, _, er = runCmd(t, f, "unfold", moved.BinPath)
	if code != 3 || !strings.Contains(er, "Nothing was changed") {
		t.Fatalf("no fold, table: %d %s", code, er)
	}
	// Wrong usage.
	for _, a := range [][]string{{"unfold"}, {"unfold", "a", "b"}, {"unfold", "a", "--review"}, {"unfold", "a", "--min-size", "1"},
		{"unfold", "a", "--orphan-days", "3"}} {
		if code, _, er := runCmd(t, f, a...); code != 1 {
			t.Errorf("%v: code %d %s", a, code, er)
		}
	}
	if code, o, _ := runCmd(t, f, "unfold", "--help"); code != 0 || !strings.Contains(o, "manifest") {
		t.Errorf("help: %d %s", code, o)
	}
}

// TestUnfoldCommandKeepsAPart: an entry has the original path of a part. The table tells it, and the exit
// code is 2.
func TestUnfoldCommandKeepsAPart(t *testing.T) {
	f := fakeProfile(t)
	dir := filepath.Join(t.TempDir(), "item")
	os.MkdirAll(filepath.Join(dir, recycle.FoldDir), 0o755)
	os.WriteFile(filepath.Join(dir, recycle.FoldDir, "1"), []byte("part"), 0o644)
	os.WriteFile(filepath.Join(dir, recycle.FoldDir, recycle.ManifestName),
		[]byte("{\"v\":1,\"type\":\"fold\"}\n{\"type\":\"part\",\"n\":1,\"path\":[\"x\"]}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "x"), []byte("new"), 0o644)
	code, o, er := runCmd(t, f, "unfold", dir)
	if code != 2 || !strings.Contains(o, "KEPT") || !strings.Contains(o, "exists") || !strings.Contains(o, "stays") {
		t.Fatalf("%d %s %s", code, o, er)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "x")); string(got) != "new" {
		t.Fatal("unfold replaced an entry")
	}
}
