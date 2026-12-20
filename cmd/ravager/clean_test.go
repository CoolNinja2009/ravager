package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

// useFakeBin makes clean use a fake bin in a folder of the test.
func useFakeBin(t *testing.T) *fakebin.Bin {
	t.Helper()
	b := fakebin.New(filepath.Join(t.TempDir(), "bin"))
	old := newBin
	newBin = func(env.Env) recycle.Bin { return b }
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
	d3d := safeFolder(t, f) // the safe rule of the host
	_, _, reviewID := hostRules(f)
	dumps := rulePath(t, f, reviewID) // the review rule of the host
	os.MkdirAll(dumps, 0o755)
	os.WriteFile(filepath.Join(dumps, "x.dmp"), make([]byte, 100), 0o644)
	old := f.Clock.AddDate(-1, 0, 0)
	os.Chtimes(filepath.Join(dumps, "x.dmp"), old, old)
	code, scanOut, _ := runCmd(t, f, "scan", "--json")
	if code != 0 || !strings.Contains(scanOut, filepath.Base(d3d)) || !strings.Contains(scanOut, filepath.Base(dumps)) {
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
		t.Fatal("the safe folder is still there")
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
	safeFolder(t, f)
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
	newBin(nil)
}

func TestScanOutAndEncodings(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	d3d := safeFolder(t, f)
	dir := t.TempDir()
	file := filepath.Join(dir, "scan.jsonl")
	// Without --json: the table on the screen, the JSON lines in the file.
	code, o, _ := runCmd(t, f, "scan", "--out", file)
	if code != 0 || !strings.Contains(o, filepath.Base(d3d)) || strings.Contains(o, `"type"`) {
		t.Fatalf("scan --out: %d %s", code, o)
	}
	data, err := os.ReadFile(file)
	if err != nil || !strings.HasPrefix(string(data), `{"v":1,"type":"hello"`) || !strings.Contains(string(data), `"type":"candidate"`) {
		t.Fatalf("the file: %v %s", err, data)
	}
	// A file that exists is refused and not changed.
	if code, _, er := runCmd(t, f, "scan", "--out", file, "--json"); code != 1 || !strings.Contains(er, "exists") {
		t.Fatalf("existing file: %d %s", code, er)
	}
	if again, _ := os.ReadFile(file); string(again) != string(data) {
		t.Fatal("the existing file changed")
	}
	// With --json: nothing on the screen.
	file2 := filepath.Join(dir, "scan2.jsonl")
	if code, o, _ := runCmd(t, f, "scan", "--out", file2, "--json"); code != 0 || o != "" {
		t.Fatalf("scan --out --json: %d %q", code, o)
	}
	if code, _, _ := runCmd(t, f, "explain", d3d, "--out", file2+"x"); code != 1 {
		t.Fatal("--out is only for scan")
	}
	// Each encoding of the file works in a dry run.
	utf16 := func(be bool) []byte {
		b := []byte{0xFF, 0xFE}
		if be {
			b = []byte{0xFE, 0xFF}
		}
		for _, r := range string(data) { // the data is ASCII and the path has no surrogate pair here
			if be {
				b = append(b, byte(r>>8), byte(r))
			} else {
				b = append(b, byte(r), byte(r>>8))
			}
		}
		return b
	}
	for name, content := range map[string][]byte{
		"utf8": data, "utf8bom": append([]byte{0xEF, 0xBB, 0xBF}, data...), "utf16le": utf16(false), "utf16be": utf16(true),
	} {
		p := filepath.Join(dir, name+".jsonl")
		os.WriteFile(p, content, 0o644)
		code, o, er := runCmd(t, f, "clean", "--from", p, "--dry-run", "--json")
		if code != 0 || !strings.Contains(o, `"result":"would_clean"`) {
			t.Errorf("%s: %d %s %s", name, code, o, er)
		}
	}
	// Bad text: an error before any move.
	for name, content := range map[string][]byte{
		"badutf8":   append([]byte{0xC3, 0x28}, data...),
		"oddutf16":  append(utf16(false), 0x41),
		"surrogate": append([]byte{0xFF, 0xFE, 0x00, 0xD8}, utf16(false)[2:]...),
	} {
		p := filepath.Join(dir, name+".jsonl")
		os.WriteFile(p, content, 0o644)
		if code, _, er := runCmd(t, f, "clean", "--from", p); code != 1 || !strings.Contains(er, "Nothing was moved") {
			t.Errorf("%s: %d %s", name, code, er)
		}
	}
	if len(bin.Moved()) != 0 {
		t.Fatal("a test moved an item")
	}
}

// twoItemList scans a profile with a safe folder and a review item and gives the clean list of both.
func twoItemList(t *testing.T, f *env.Fake) string {
	t.Helper()
	safeFolder(t, f)
	_, _, reviewID := hostRules(f)
	dumps := rulePath(t, f, reviewID)
	os.MkdirAll(dumps, 0o755)
	os.WriteFile(filepath.Join(dumps, "x.dmp"), make([]byte, 100), 0o644)
	old := f.Clock.AddDate(-1, 0, 0)
	os.Chtimes(filepath.Join(dumps, "x.dmp"), old, old)
	code, scanOut, _ := runCmd(t, f, "scan", "--json")
	if code != 0 {
		t.Fatalf("scan: %d %s", code, scanOut)
	}
	list := filepath.Join(t.TempDir(), "scan.jsonl")
	os.WriteFile(list, []byte(scanOut), 0o644)
	return list
}

// slowFirstWrite is a writer that waits at its first write. The first line of clean is the hello line, and clean
// writes it before the first item: the wait gives the stdin reader the time to cancel the run before item 1.
type slowFirstWrite struct {
	bytes.Buffer
	once sync.Once
}

func (w *slowFirstWrite) Write(p []byte) (int, error) {
	w.once.Do(func() { time.Sleep(300 * time.Millisecond) })
	return w.Buffer.Write(p)
}

// moveThenClose is a bin that runs a function after each move of the inner bin.
type moveThenClose struct {
	recycle.Bin
	after func()
}

func (m moveThenClose) Move(path string) (recycle.Receipt, error) {
	r, err := m.Bin.Move(path)
	if err == nil {
		m.after()
	}
	return r, err
}

// cancelledLines counts the clean lines that are kept with the why code cancelled.
func cancelledLines(t *testing.T, o string) int {
	t.Helper()
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(o), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad line %q", l)
		}
		if m["type"] == "clean" && m["result"] == "kept" && m["why"] == "cancelled" {
			n++
		}
	}
	return n
}

func lastLine(t *testing.T, o string) map[string]any {
	t.Helper()
	ls := strings.Split(strings.TrimSpace(o), "\n")
	var m map[string]any
	if err := json.Unmarshal([]byte(ls[len(ls)-1]), &m); err != nil {
		t.Fatalf("bad line %q", ls[len(ls)-1])
	}
	return m
}

func TestCleanStdinCancelClosedBeforeRun(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	list := twoItemList(t, f)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	pw.Close()
	var o slowFirstWrite
	var er bytes.Buffer
	code := run(context.Background(), []string{"clean", "--from", list, "--review", "--json", "--stdin-cancel"}, pr, &o, &er, f)
	if code != 3 || len(bin.Moved()) != 0 {
		t.Fatalf("code %d moved %v %s %s", code, bin.Moved(), o.String(), er.String())
	}
	if d := lastLine(t, o.String()); d["type"] != "done" || d["stopped"] != true || d["kept"] != float64(2) {
		t.Fatalf("last line %v", d)
	}
	// Each item of the file gets a line.
	if n := cancelledLines(t, o.String()); n != 2 {
		t.Fatalf("%d cancelled lines: %s", n, o.String())
	}
}

func TestCleanStdinCancelClosesDuringRun(t *testing.T) {
	f := fakeProfile(t)
	inner := useFakeBin(t)
	list := twoItemList(t, f)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	old := newBin
	// After the first move, the host closes the pipe. The wait gives the reader the time to cancel the run before
	// the next item. The item in work has finished at that time.
	newBin = func(env.Env) recycle.Bin {
		return moveThenClose{inner, func() { pw.Close(); time.Sleep(300 * time.Millisecond) }}
	}
	t.Cleanup(func() { newBin = old })
	var o, er bytes.Buffer
	code := run(context.Background(), []string{"clean", "--from", list, "--review", "--json", "--stdin-cancel"}, pr, &o, &er, f)
	if code != 3 || len(inner.Moved()) != 1 {
		t.Fatalf("code %d moved %v %s %s", code, inner.Moved(), o.String(), er.String())
	}
	if d := lastLine(t, o.String()); d["type"] != "done" || d["stopped"] != true || d["cleaned"] != float64(1) {
		t.Fatalf("last line %v", d)
	}
	if n := cancelledLines(t, o.String()); n != 1 {
		t.Fatalf("%d cancelled lines: %s", n, o.String())
	}
}

func TestCleanStdinCancelOpenPipeEndsNormally(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	list := twoItemList(t, f)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// The pipe stays open to the end of the test, so the read in the reader goroutine never returns.
	defer pr.Close()
	defer pw.Close()
	res := make(chan int, 1)
	var o, er bytes.Buffer
	go func() {
		res <- run(context.Background(), []string{"clean", "--from", list, "--review", "--json", "--stdin-cancel"}, pr, &o, &er, f)
	}()
	select {
	case code := <-res:
		if code != 0 || len(bin.Moved()) != 2 {
			t.Fatalf("code %d moved %v %s %s", code, bin.Moved(), o.String(), er.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not return")
	}
}

func TestCleanWithoutStdinCancelDoesNotReadStdin(t *testing.T) {
	f := fakeProfile(t)
	useFakeBin(t)
	list := twoItemList(t, f)
	var o, er bytes.Buffer
	// noStdin fails the test at the first Read. Give the run time to read if it would.
	code := run(context.Background(), []string{"clean", "--from", list, "--review", "--dry-run"}, noStdin{t}, &o, &er, f)
	time.Sleep(50 * time.Millisecond)
	if code != 0 {
		t.Fatalf("code %d %s %s", code, o.String(), er.String())
	}
	// The option is refused for other commands.
	if code, _, _ := runCmd(t, f, "scan", "--stdin-cancel"); code != 1 {
		t.Fatalf("scan: code %d", code)
	}
}

func TestCleanStdinCancelDryRun(t *testing.T) {
	f := fakeProfile(t)
	useFakeBin(t)
	list := twoItemList(t, f)
	var o slowFirstWrite
	var er bytes.Buffer
	code := run(context.Background(), []string{"clean", "--from", list, "--review", "--dry-run", "--json", "--stdin-cancel"}, strings.NewReader(""), &o, &er, f)
	if d := lastLine(t, o.String()); code != 3 || d["type"] != "done" || d["stopped"] != true || d["dry_run"] != true {
		t.Fatalf("code %d %s %s", code, o.String(), er.String())
	}
}
