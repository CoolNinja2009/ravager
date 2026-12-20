package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/feedback"
)

// feedbackLines reads the lines of the feedback file of the fake environment.
func feedbackLines(t *testing.T, f *env.Fake) []feedback.Line {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.Folder(env.DataDir), feedback.FileName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []feedback.Line
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var x feedback.Line
		if err := json.Unmarshal([]byte(l), &x); err != nil {
			t.Fatalf("bad line %q", l)
		}
		out = append(out, x)
	}
	return out
}

func TestFeedbackUsage(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	for _, a := range [][]string{
		{"feedback"}, {"feedback", "bogus", dir}, {"feedback", "keep"}, {"feedback", "keep", dir, dir},
		{"feedback", "list", dir}, {"feedback", "keep", dir, "--category", "shader"}, {"feedback", "keep", dir, "--from", "x"},
		{"feedback", "keep", dir, "--orphan-days", "3"}, {"feedback", "keep", dir, "--bogus"},
		{"feedback", "forget", dir}, // not on the list
	} {
		if code, _, er := runCmd(t, f, a...); code != 1 {
			t.Errorf("%v: code %d %s", a, code, er)
		}
	}
	if l := feedbackLines(t, f); len(l) != 0 {
		t.Errorf("a usage error wrote a line: %+v", l)
	}
}

func TestFeedbackHelp(t *testing.T) {
	f := fakeProfile(t)
	code, o, _ := runCmd(t, f, "feedback", "--help")
	if code != 0 || !strings.HasPrefix(o, "Usage: ravager feedback") || !strings.Contains(o, "keep-always") ||
		!strings.Contains(o, "forget") {
		t.Errorf("help: %d %s", code, o)
	}
	if _, o, _ = runCmd(t, f); o != "" {
		t.Errorf("no args wrote to stdout: %q", o)
	}
	_, _, er := runCmd(t, f)
	if !strings.Contains(er, "ravager feedback <keep|clean|keep-always|forget> <path>") || strings.Contains(er, "not implemented") {
		t.Errorf("usage text: %q", er)
	}
}

func TestFeedbackKeepAndCleanFields(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	id, cat, _ := hostRules(f)
	code, o, er := runCmd(t, f, "feedback", "keep", dir)
	if code != 0 || !strings.HasPrefix(o, "Recorded keep: "+dir) || !strings.Contains(o, "(rule "+id+")") {
		t.Fatalf("keep: %d %q %q", code, o, er)
	}
	code, o, _ = runCmd(t, f, "feedback", "clean", dir, "--json")
	if code != 0 {
		t.Fatalf("clean: %d %s", code, o)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(o), &m); err != nil || m["v"] != float64(1) || m["type"] != "feedback" ||
		m["decision"] != "clean" || m["path"] != dir || m["rule"] != id || m["category"] != cat || m["group"] != "safe" {
		t.Fatalf("json: %s", o)
	}
	for _, k := range []string{"app", "category", "group", "rule"} {
		if _, ok := m[k]; !ok {
			t.Errorf("the line has no %q", k)
		}
	}
	ls := feedbackLines(t, f)
	if len(ls) != 2 || ls[0].Decision != "keep" || ls[1].Decision != "clean" || ls[0].Rule != id || ls[0].Category != cat ||
		ls[0].Group != "safe" || ls[0].V != 1 || ls[0].Time == "" {
		t.Fatalf("lines: %+v", ls)
	}

	// A path that is gone (after a clean): the rule that names it gives the fields.
	os.RemoveAll(dir)
	if code, o, _ = runCmd(t, f, "feedback", "clean", dir); code != 0 || !strings.Contains(o, "(rule "+id+")") {
		t.Errorf("missing path: %d %q", code, o)
	}
	// A path that no rule names: empty fields, still recorded.
	other := filepath.Join(f.Folder(env.Documents), "mine")
	if code, o, _ = runCmd(t, f, "feedback", "keep", other); code != 0 || strings.Contains(o, "rule") {
		t.Errorf("other: %d %q", code, o)
	}
	ls = feedbackLines(t, f)
	if last := ls[len(ls)-1]; last.Path != other || last.Rule != "" || last.Group != "" {
		t.Errorf("last: %+v", last)
	}
}

func TestFeedbackKeepAlwaysExcludesAndForgetBringsBack(t *testing.T) {
	f := fakeProfile(t)
	bin := useFakeBin(t)
	dir := safeFolder(t, f)
	code, scanOut, _ := runCmd(t, f, "scan", "--json")
	if code != 0 || !strings.Contains(scanOut, `"type":"candidate"`) {
		t.Fatalf("scan: %d %s", code, scanOut)
	}
	list := filepath.Join(t.TempDir(), "scan.jsonl")
	os.WriteFile(list, []byte(scanOut), 0o644)

	if code, o, _ := runCmd(t, f, "feedback", "keep-always", dir); code != 0 || !strings.Contains(o, "Recorded keep-always") {
		t.Fatalf("keep-always: %d %q", code, o)
	}
	// list: text and JSON.
	code, o, _ := runCmd(t, f, "feedback", "list")
	if code != 0 || strings.TrimSpace(o) != dir {
		t.Fatalf("list: %d %q", code, o)
	}
	code, o, _ = runCmd(t, f, "feedback", "list", "--json")
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(o)), &m); code != 0 || err != nil || m["type"] != "exclude" ||
		m["v"] != float64(1) || m["path"] != dir || m["time"] == "" {
		t.Fatalf("list json: %d %q", code, o)
	}
	// scan and explain do not report it.
	if _, o, _ = runCmd(t, f, "scan", "--json"); strings.Contains(o, `"type":"candidate"`) && strings.Contains(o, filepath.Base(dir)) {
		t.Errorf("scan reports an excluded item: %s", o)
	}
	_, o, _ = runCmd(t, f, "explain", "--json", dir)
	if !strings.Contains(o, `"candidate":false`) || !strings.Contains(o, `"why":"excluded"`) {
		t.Errorf("explain: %s", o)
	}
	// clean keeps it, with the why.
	code, o, _ = runCmd(t, f, "clean", "--from", list, "--json")
	if code != 2 || !strings.Contains(o, `"result":"kept"`) || !strings.Contains(o, `"why":"excluded"`) || len(bin.Moved()) != 0 {
		t.Errorf("clean: %d %s", code, o)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
	// forget: the path comes back. The other decisions stay in the file.
	if code, o, er := runCmd(t, f, "feedback", "forget", dir); code != 0 || !strings.Contains(o, "Recorded forget") {
		t.Fatalf("forget: %d %q %q", code, o, er)
	}
	if code, o, _ = runCmd(t, f, "feedback", "list"); code != 0 || !strings.Contains(o, "empty") {
		t.Errorf("list after forget: %d %q", code, o)
	}
	if code, o, _ = runCmd(t, f, "feedback", "list", "--json"); code != 0 || strings.TrimSpace(o) != "" {
		t.Errorf("list json after forget: %d %q", code, o)
	}
	_, o, _ = runCmd(t, f, "explain", "--json", dir)
	if !strings.Contains(o, `"candidate":true`) {
		t.Errorf("explain after forget: %s", o)
	}
	code, o, _ = runCmd(t, f, "clean", "--from", list, "--json")
	if code != 0 || !strings.Contains(o, `"result":"cleaned"`) || len(bin.Moved()) != 1 {
		t.Errorf("clean after forget: %d %s", code, o)
	}
	ls := feedbackLines(t, f)
	if len(ls) != 2 || ls[0].Decision != "keep-always" || ls[1].Decision != "forget" || ls[1].Rule != "" {
		t.Errorf("lines: %+v", ls)
	}
	// Clean writes no line itself.
	if n := len(feedbackLines(t, f)); n != 2 {
		t.Errorf("clean wrote feedback lines: %d", n)
	}
}

func TestFeedbackForgetNeedsTheListedPath(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	runCmd(t, f, "feedback", "keep-always", dir)
	inner := filepath.Join(dir, "a")
	code, _, er := runCmd(t, f, "feedback", "forget", inner)
	if code != 1 || !strings.Contains(er, "inside "+dir) {
		t.Errorf("forget inside: %d %q", code, er)
	}
	if n := len(feedbackLines(t, f)); n != 1 {
		t.Errorf("lines: %d", n)
	}
}

func TestFeedbackFileErrors(t *testing.T) {
	f := fakeProfile(t)
	useFakeBin(t)
	dir := safeFolder(t, f)
	// A folder in place of the file: no command can use it.
	if err := os.MkdirAll(filepath.Join(f.Folder(env.DataDir), feedback.FileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, er := runCmd(t, f, "feedback", "keep", dir); code != 3 {
		t.Errorf("keep: %d %s", code, er)
	}
	if code, _, er := runCmd(t, f, "feedback", "list"); code != 3 {
		t.Errorf("list: %d %s", code, er)
	}
	// Scan and explain warn and go on.
	code, o, er := runCmd(t, f, "scan", "--json")
	if code != 0 || !strings.Contains(er, "warning") || !strings.Contains(o, `"type":"candidate"`) {
		t.Errorf("scan: %d %q", code, er)
	}
	if code, _, er = runCmd(t, f, "explain", dir); code != 0 || !strings.Contains(er, "warning") {
		t.Errorf("explain: %d %q", code, er)
	}
	// Clean stops: it could move an excluded item.
	list := filepath.Join(t.TempDir(), "scan.jsonl")
	os.WriteFile(list, []byte(o), 0o644)
	if code, _, er = runCmd(t, f, "clean", "--from", list); code != 3 || !strings.Contains(er, "Nothing was moved") {
		t.Errorf("clean: %d %q", code, er)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
}

// TestFeedbackCaseOfExclusion: the exclusion list ignores the case on each system.
func TestFeedbackCaseOfExclusion(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	flipped := filepath.Join(filepath.Dir(dir), strings.ToUpper(filepath.Base(dir)))
	if flipped == dir {
		t.Skip("the name has no letters")
	}
	if code, _, er := runCmd(t, f, "feedback", "keep-always", flipped); code != 0 {
		t.Fatalf("%d %s", code, er)
	}
	_, o, _ := runCmd(t, f, "explain", "--json", dir)
	if !strings.Contains(o, `"why":"excluded"`) {
		t.Errorf("the case changed the exclusion: %s", o)
	}
}

// TestFeedbackDataDirVariable: RAVAGER_DATA_DIR replaces the data folder. A value that is not absolute stops
// the command with exit code 1, and nothing is written (not in the default folder either).
func TestFeedbackDataDirVariable(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	def := f.Folder(env.DataDir)
	over := filepath.Join(t.TempDir(), "elsewhere")
	f.SetVar(env.DataDirVar, over)
	if code, _, er := runCmd(t, f, "feedback", "keep", dir); code != 0 {
		t.Fatalf("code %d %s", code, er)
	}
	if _, err := os.Stat(filepath.Join(over, feedback.FileName)); err != nil {
		t.Fatalf("the file is not in the new folder: %v", err)
	}
	if _, err := os.Stat(def); !os.IsNotExist(err) {
		t.Fatalf("the default folder was used: %v", err)
	}
	// A relative value: exit code 1, an error line with --json, no write.
	f.SetVar(env.DataDirVar, "relative/data")
	for _, a := range [][]string{{"feedback", "keep", dir}, {"feedback", "list"}, {"scan"}, {"explain", dir}, {"rules"}, {"version"},
		{"clean", "--from", "x"}} {
		code, o, er := runCmd(t, f, a...)
		if code != 1 || !strings.Contains(er, env.DataDirVar) {
			t.Errorf("%v: code %d %s", a, code, er)
		}
		if o != "" {
			t.Errorf("%v: output %q", a, o)
		}
	}
	code, o, _ := runCmd(t, f, "feedback", "keep", dir, "--json")
	if code != 1 || !strings.Contains(o, `"type":"error"`) || !strings.Contains(o, "bad_data_dir") {
		t.Errorf("json: %d %s", code, o)
	}
	if _, err := os.Stat(def); !os.IsNotExist(err) {
		t.Fatalf("a relative value wrote to the default folder: %v", err)
	}
	if got := feedbackLines(t, f); len(got) != 0 {
		t.Fatalf("lines in the default folder: %+v", got)
	}
}
