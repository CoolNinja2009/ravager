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

// useFakeBin makes clean use a fake bin in a folder of the test.
func useFakeBin(t *testing.T) *fakebin.Bin {
	t.Helper()
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	old := newBin
	newBin = func() recycle.Bin { return b }
	t.Cleanup(func() { newBin = old })
	return b
}

func TestCleanUsage(t *testing.T) {
	f := fakeProfile(t)
	useFakeBin(t)
	bad := filepath.Join(t.TempDir(), "bad.jsonl")
	os.WriteFile(bad, []byte("{\"id\":\"c1\"}\n"), 0o644)
	for _, a := range [][]string{
		{"clean"}, {"clean", "--dry-run"}, {"clean", "--from"}, {"clean", "--from", "x", "C:\\path"},
		{"clean", "--from", "x", "--category", "shader"}, {"clean", "--from", "x", "--min-size", "1"},
		{"clean", "--from", filepath.Join(t.TempDir(), "none.jsonl")}, {"clean", "--from", bad},
		{"scan", "--from", "x"}, {"scan", "--dry-run"}, {"explain", "x", "--review"},
	} {
		if code, _, er := runCmd(t, f, a...); code != 1 {
			t.Errorf("%v: code %d %s", a, code, er)
		}
	}
	if code, o, _ := runCmd(t, f, "clean", "--help"); code != 0 || !strings.Contains(o, "--from") {
		t.Errorf("help: %d %s", code, o)
	}
}

func TestCleanCommand(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	la := f.Folder(env.LocalAppData)
	d3d := filepath.Join(la, "D3DSCache")
	os.MkdirAll(d3d, 0o755)
	os.WriteFile(filepath.Join(d3d, "a"), make([]byte, 100), 0o644)
	dumps := filepath.Join(la, "CrashDumps")
	os.MkdirAll(dumps, 0o755)
	os.WriteFile(filepath.Join(dumps, "x.dmp"), make([]byte, 100), 0o644)
	old := f.Clock.AddDate(-1, 0, 0)
	os.Chtimes(filepath.Join(dumps, "x.dmp"), old, old)
	code, scanOut, _ := runCmd(t, f, "scan", "--json")
	if code != 0 || !strings.Contains(scanOut, "D3DSCache") || !strings.Contains(scanOut, "CrashDumps") {
		t.Fatalf("scan: %d %s", code, scanOut)
	}
	list := filepath.Join(t.TempDir(), "scan.jsonl")
	os.WriteFile(list, []byte(scanOut), 0o644)

	// A dry run: the review item is kept, the safe item would move. Exit code 2: an item was kept.
	code, o, _ := runCmd(t, f, "clean", "--from", list, "--dry-run", "--json")
	if code != 2 || len(bin.Moved()) != 0 {
		t.Fatalf("dry run: %d %s", code, o)
	}
	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(o), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil || m["v"] != float64(1) {
			t.Fatalf("bad line %s", l)
		}
		lines = append(lines, m)
	}
	if lines[0]["type"] != "hello" || lines[len(lines)-1]["type"] != "done" || lines[len(lines)-1]["dry_run"] != true {
		t.Fatalf("lines: %v", lines)
	}
	if !strings.Contains(o, `"result":"would_clean"`) || !strings.Contains(o, `"why":"review_needs_flag"`) {
		t.Fatalf("dry run: %s", o)
	}
	// The table for people.
	code, o, _ = runCmd(t, f, "clean", "--from", list, "--dry-run")
	if code != 2 || !strings.Contains(o, "Dry run: nothing was changed") || !strings.Contains(o, "review_needs_flag") {
		t.Fatalf("table: %d %s", code, o)
	}
	// With --review, both move. Exit code 0.
	code, o, _ = runCmd(t, f, "clean", "--from", list, "--review")
	if code != 0 || len(bin.Moved()) != 2 || !strings.Contains(o, "Moved 2 items") {
		t.Fatalf("clean: %d %s %v", code, o, bin.Moved())
	}
	if _, err := os.Stat(d3d); !os.IsNotExist(err) {
		t.Fatal("D3DSCache is still there")
	}
	// Again: the items are gone now. They are kept with the why missing.
	code, o, _ = runCmd(t, f, "clean", "--from", list, "--review", "--json")
	if code != 2 || strings.Count(o, `"why":"missing"`) != 2 {
		t.Fatalf("again: %d %s", code, o)
	}
}

func TestCleanStopsWithExitCode3(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	bin.Lie = true
	d3d := filepath.Join(f.Folder(env.LocalAppData), "D3DSCache")
	os.MkdirAll(d3d, 0o755)
	os.WriteFile(filepath.Join(d3d, "a"), make([]byte, 100), 0o644)
	_, scanOut, _ := runCmd(t, f, "scan", "--json")
	list := filepath.Join(t.TempDir(), "scan.jsonl")
	os.WriteFile(list, []byte(scanOut), 0o644)
	code, o, er := runCmd(t, f, "clean", "--from", list, "--json")
	if code != 3 || !strings.Contains(o, `"type":"error"`) || !strings.Contains(o, `"stopped":true`) || !strings.Contains(er, "stopped") {
		t.Fatalf("%d %s %s", code, o, er)
	}
}

// TestCleanRealBinPanicsInTests: without the opt-in, the real bin cannot run in a test.
func TestCleanRealBinPanicsInTests(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("the real bin must panic in a test")
		}
	}()
	newBin()
}
