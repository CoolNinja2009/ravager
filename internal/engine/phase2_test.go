package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/scan"
)

// scanSum scans a fake profile with a changed engine and returns the candidates by lower case path and the
// done line.
func scanSum(t *testing.T, f *env.Fake, opts Options, tweak func(*Engine)) (map[string]out.Detail, out.Done) {
	t.Helper()
	var buf bytes.Buffer
	eng := newEngine(t, f, out.NewJSON(&buf, nil))
	eng.Workers = 2
	if tweak != nil {
		tweak(eng)
	}
	eng.Scan(context.Background(), opts)
	got := map[string]out.Detail{}
	var done out.Done
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var c out.Candidate
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			t.Fatal(err)
		}
		switch c.Type {
		case "candidate":
			got[strings.ToLower(c.Path)] = c.Detail
		case "done":
			if err := json.Unmarshal([]byte(l), &done); err != nil {
				t.Fatal(err)
			}
		}
	}
	return got, done
}

func get(t *testing.T, m map[string]out.Detail, path string) out.Detail {
	t.Helper()
	d, ok := m[strings.ToLower(path)]
	if !ok {
		t.Fatalf("%s is not a candidate: %v", path, keys(m))
	}
	return d
}

func TestLastUsedWithAndWithoutAccessTime(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	dir := filepath.Join(f.Folder(env.LocalAppData), "D3DSCache")
	p := filepath.Join(dir, "a.bin")
	put(t, p, 5000)
	write := f.Clock.Add(-100 * 24 * time.Hour).Truncate(time.Second)
	access := f.Clock.Add(-2 * 24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(p, access, write); err != nil {
		t.Fatal(err)
	}
	for _, recorded := range []bool{false, true} {
		f.LastAccess = recorded
		got, _ := scanSum(t, f, Options{}, nil)
		d := get(t, got, dir)
		want := write
		if recorded {
			want = access
		}
		if d.LastUsed != want.UTC().Format(time.RFC3339) || d.NewestWrite != write.UTC().Format(time.RFC3339) {
			t.Errorf("recorded=%v: last_used %s newest_write %s", recorded, d.LastUsed, d.NewestWrite)
		}
		if has(d.Reasons, "last_access") != recorded || !has(d.Reasons, "age_days:100") {
			t.Errorf("recorded=%v: reasons %v", recorded, d.Reasons)
		}
		ex := newEngine(t, f, out.Discard{}).Explain(context.Background(), dir)
		if ex.Item == nil || ex.Item.LastUsed != d.LastUsed || ex.Item.Size != d.Size {
			t.Errorf("explain differs from scan: %+v", ex.Item)
		}
	}
}

func TestBlockedByRunningAndRunningApp(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	home, ap := f.Folder(env.Home), f.Folder(env.AppData)
	snaps := filepath.Join(home, ".claude", "shell-snapshots")
	put(t, filepath.Join(snaps, "s.sh"), 3000)
	slack := filepath.Join(ap, "Slack Like", "Cache")
	put(t, filepath.Join(slack, "Cache_Data", "x"), 2000)
	short := filepath.Join(ap, "ab", "Cache")
	put(t, filepath.Join(short, "Cache_Data", "x"), 1000)
	other := filepath.Join(ap, "Quiet", "Code Cache")
	put(t, filepath.Join(other, "js", "x"), 1000)
	// A name of fewer than 6 characters needs an equal process name: codex-... does not block Code.
	code := filepath.Join(ap, "Code", "GPUCache")
	put(t, filepath.Join(code, "data_1"), 1000)
	procs := []string{"CLAUDE.EXE", "SlackLike Helper.exe", "slacklike.exe", "ab.exe", "abc.exe", "explorer.exe",
		"codex-windows-sandbox-service.exe", "Code.exe"}
	tweak := func(e *Engine) { e.Procs = func() []string { return procs } }
	got, done := scanSum(t, f, Options{}, tweak)

	d := get(t, got, snaps)
	if strings.Join(d.BlockedBy, ",") != "claude.exe" || !has(d.Reasons, "blocked") || d.Group != "safe" {
		t.Errorf("running: %+v", d)
	}
	d2 := get(t, got, slack)
	if strings.Join(d2.BlockedBy, ",") != "SlackLike Helper.exe,slacklike.exe" || !has(d2.Reasons, "blocked") || d2.Group != "review" {
		t.Errorf("running_app: %+v", d2)
	}
	d3 := get(t, got, code)
	if strings.Join(d3.BlockedBy, ",") != "Code.exe" {
		t.Errorf("Code: %+v", d3.BlockedBy)
	}
	for _, p := range []string{short, other} {
		if d := get(t, got, p); len(d.BlockedBy) != 0 || has(d.Reasons, "blocked") {
			t.Errorf("%s must not be blocked: %+v", p, d)
		}
	}
	if done.BytesBlocked != d.Size+d2.Size+d3.Size || done.BytesBlocked == 0 {
		t.Errorf("bytes_blocked %d, want %d", done.BytesBlocked, d.Size+d2.Size+d3.Size)
	}
	if done.BytesSafe+done.BytesReview < done.BytesBlocked {
		t.Errorf("the blocked bytes must stay in the sums: %+v", done)
	}
	// explain gives the same names.
	eng := newEngine(t, f, out.Discard{})
	tweak(eng)
	ex := eng.Explain(context.Background(), slack)
	if ex.Item == nil || strings.Join(ex.Item.BlockedBy, ",") != strings.Join(d2.BlockedBy, ",") || ex.Item.Size != d2.Size {
		t.Errorf("explain: %+v", ex.Item)
	}
	// No process: no block.
	got, done = scanSum(t, f, Options{}, nil)
	if d := get(t, got, snaps); len(d.BlockedBy) != 0 || done.BytesBlocked != 0 {
		t.Errorf("no process: %+v %+v", d, done)
	}
}

func TestBlockedTableColumn(t *testing.T) {
	var buf bytes.Buffer
	tb := out.NewTable(&buf, &buf)
	tb.Candidate(out.Candidate{Detail: out.Detail{Path: `C:\a\x`, Size: 10, Group: "safe", App: "A", Rule: "r", BlockedBy: []string{"b.exe"}}})
	tb.Candidate(out.Candidate{Detail: out.Detail{Path: `C:\a\y`, Size: 10, Group: "safe", App: "A", Rule: "r", BlockedBy: []string{"a.exe", "B.exe"}}})
	tb.Done(out.Done{Candidates: 2, BytesBlocked: 20})
	s := buf.String()
	if !strings.Contains(s, "BLOCKED BY") || !strings.Contains(s, "a.exe, b.exe") || !strings.Contains(s, "Blocked by a process") {
		t.Fatalf("table:\n%s", s)
	}
	buf.Reset()
	tb = out.NewTable(&buf, &buf)
	tb.Candidate(out.Candidate{Detail: out.Detail{Path: `C:\a\x`, Size: 10, Group: "safe", App: "A", Rule: "r"}})
	tb.Done(out.Done{Candidates: 1})
	if strings.Contains(buf.String(), "BLOCKED") {
		t.Fatalf("a column with no value:\n%s", buf.String())
	}
}

// project makes a Node project with an old marker and a node_modules folder.
func project(t *testing.T, dir string) string {
	t.Helper()
	put(t, filepath.Join(dir, "package.json"), 10)
	old := time.Now().Add(-60 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "package.json"), old, old); err != nil {
		t.Fatal(err)
	}
	nm := filepath.Join(dir, "node_modules")
	put(t, filepath.Join(nm, "x", "index.js"), 100)
	return nm
}

func TestAllDrivesAndKnownFolderRoots(t *testing.T) {
	tmp := t.TempDir()
	d1, d2 := filepath.Join(tmp, "D1"), filepath.Join(tmp, "D2")
	f := windowsFake(t, d1)
	docs := filepath.Join(d2, "Docs")
	f.SetFolder(env.Documents, docs)
	f.Drives = []string{d1, d2}
	home := f.Folder(env.Home)
	inHome := project(t, filepath.Join(home, "src", "p1"))
	inDocs := project(t, filepath.Join(docs, "p2"))
	onD1 := project(t, filepath.Join(d1, "work", "p3"))
	onD2 := project(t, filepath.Join(d2, "other", "p4"))
	never := []string{
		project(t, filepath.Join(f.Folder(env.SystemRoot), "p")),
		project(t, filepath.Join(f.Folder(env.ProgramFiles), "p")),
		project(t, filepath.Join(f.Folder(env.ProgramFilesX86), "p")),
		project(t, filepath.Join(f.Folder(env.ProgramData), "p")),
		project(t, filepath.Join(d1, "$Recycle.Bin", "p")),
		project(t, filepath.Join(d2, "System Volume Information", "p")),
		project(t, filepath.Join(f.Folder(env.LocalAppData), "Programs", "p")),
		project(t, filepath.Join(home, ".vscode", "p")),
		project(t, filepath.Join(home, "scoop", "p")),
	}
	// Without --all-drives: the profile and the Documents folder outside it.
	got, _ := scanSum(t, f, Options{}, nil)
	for _, p := range []string{inHome, inDocs} {
		get(t, got, p)
	}
	for _, p := range append([]string{onD1, onD2}, never...) {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("without --all-drives: %s", p)
		}
	}
	// With --all-drives: each drive too, but never the system folders.
	got, _ = scanSum(t, f, Options{AllDrives: true}, nil)
	for _, p := range []string{inHome, inDocs, onD1, onD2} {
		get(t, got, p)
	}
	for _, p := range never {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("with --all-drives: %s", p)
		}
	}
	// The roots do not overlap: the drives replace the profile and the Documents folder.
	r := newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{AllDrives: true})
	roots := r.projectRoots()
	if len(roots) != 2 || env.Key(roots[0]) != env.Key(d1) || env.Key(roots[1]) != env.Key(d2) {
		t.Errorf("roots = %v", roots)
	}
	r = newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{})
	roots = r.projectRoots()
	if len(roots) != 2 || env.Key(roots[0]) != env.Key(home) || env.Key(roots[1]) != env.Key(docs) {
		t.Errorf("roots = %v", roots)
	}
	// A drive or a known folder that does not exist is left out.
	f.Drives = append(f.Drives, filepath.Join(tmp, "missing"))
	f.SetFolder(env.Music, filepath.Join(tmp, "nomusic"))
	r = newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{AllDrives: true})
	if roots := r.projectRoots(); len(roots) != 2 {
		t.Errorf("roots = %v", roots)
	}
}

func TestDisjoint(t *testing.T) {
	got := disjoint(env.StyleOf(env.Windows), []string{`C:\`, `C:\Users\u`, `D:\Docs`, `d:\docs`, `D:\Docs\x`, `E:\a`})
	if strings.Join(got, "|") != `C:\|D:\Docs|E:\a` {
		t.Fatalf("disjoint = %v", got)
	}
}

func TestProofUsesTheReaderOfTheEngine(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	slack := filepath.Join(f.Folder(env.AppData), "SlackLike", "Cache")
	put(t, filepath.Join(slack, "Cache_Data", "x"), 2000)
	eng := newEngine(t, f, out.Discard{})
	eng.ReadDir = func(p string) ([]scan.Entry, error) {
		es, err := scan.ReadDir(p)
		var keep []scan.Entry
		for _, e := range es {
			if e.Name != "Cache_Data" {
				keep = append(keep, e)
			}
		}
		return keep, err
	}
	if ex := eng.Explain(context.Background(), slack); ex.Candidate || ex.Why != "no_proof" {
		t.Fatalf("the proof did not use the reader of the engine: %+v", ex)
	}
}
