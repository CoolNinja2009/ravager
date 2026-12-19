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
	"ravager/tools/mkfixture/fixtime"
	"ravager/tools/mkfixture/fixture"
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
	f := hostFake(t, t.TempDir())
	dir := hostSafeRule(t, f)
	p := filepath.Join(dir, "a.bin")
	put(t, p, 5000)
	write := f.Clock.Add(-100 * 24 * time.Hour).Truncate(time.Second)
	access := f.Clock.Add(-2 * 24 * time.Hour).Truncate(time.Second)
	if err := fixtime.Default.SetTimes(p, access, write); err != nil {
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

func TestDisjoint(t *testing.T) {
	got := disjoint(env.StyleOf(env.Windows), []string{`C:\`, `C:\Users\u`, `D:\Docs`, `d:\docs`, `D:\Docs\x`, `E:\a`})
	if strings.Join(got, "|") != `C:\|D:\Docs|E:\a` {
		t.Fatalf("disjoint = %v", got)
	}
}

// TestBlockedTableColumn checks the table of each system. The text has no path of another system.
func TestBlockedTableColumn(t *testing.T) {
	for _, sys := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		dir, sep, exe := `C:\a`, `\`, ".exe"
		if sys != env.Windows {
			dir, sep, exe = "/a", "/", ""
		}
		var buf bytes.Buffer
		tb := out.NewTableFor(&buf, &buf, sys)
		tb.Candidate(out.Candidate{Detail: out.Detail{Path: dir + sep + "x", Size: 10, Group: "safe", App: "A", Rule: "r", BlockedBy: []string{"b" + exe}}})
		tb.Candidate(out.Candidate{Detail: out.Detail{Path: dir + sep + "y", Size: 10, Group: "safe", App: "A", Rule: "r", BlockedBy: []string{"a" + exe, "B" + exe}}})
		tb.Done(out.Done{Candidates: 2, BytesBlocked: 20})
		s := buf.String()
		if !strings.Contains(s, "BLOCKED BY") || !strings.Contains(s, "a"+exe+", b"+exe) || !strings.Contains(s, "Blocked by a process") {
			t.Fatalf("%s table:\n%s", sys, s)
		}
		buf.Reset()
		tb = out.NewTableFor(&buf, &buf, sys)
		tb.Candidate(out.Candidate{Detail: out.Detail{Path: dir + sep + "x", Size: 10, Group: "safe", App: "A", Rule: "r"}})
		tb.Done(out.Done{Candidates: 1})
		if strings.Contains(buf.String(), "BLOCKED") {
			t.Fatalf("%s: a column with no value:\n%s", sys, buf.String())
		}
	}
}

// TestBlockedByRunningProcess: a process that a rule names blocks the candidate. The rule claude-shell-snapshots
// names claude.exe on Windows (the compare ignores the case) and claude on macOS and Linux.
func TestBlockedByRunningProcess(t *testing.T) {
	f := hostFake(t, t.TempDir())
	snaps := rulePath(t, f, "claude-shell-snapshots", 0)
	put(t, filepath.Join(snaps, "s.sh"), 3000)
	proc, want := "claude", "claude"
	if f.OS() == env.Windows {
		proc, want = "CLAUDE.EXE", "claude.exe"
	}
	tweak := func(e *Engine) { e.Procs = func() []string { return []string{proc, "explorer", "launchd"} } }
	got, done := scanSum(t, f, Options{}, tweak)
	d := get(t, got, snaps)
	if strings.Join(d.BlockedBy, ",") != want || !has(d.Reasons, "blocked") || d.Group != "safe" {
		t.Errorf("running: %+v", d)
	}
	if done.BytesBlocked != d.Size || done.BytesBlocked == 0 || done.BytesSafe+done.BytesReview < done.BytesBlocked {
		t.Errorf("bytes_blocked %d, want %d: %+v", done.BytesBlocked, d.Size, done)
	}
	eng := newEngine(t, f, out.Discard{})
	tweak(eng)
	ex := eng.Explain(context.Background(), snaps)
	if ex.Item == nil || strings.Join(ex.Item.BlockedBy, ",") != want || ex.Item.Size != d.Size {
		t.Errorf("explain: %+v", ex.Item)
	}
	got, done = scanSum(t, f, Options{}, nil)
	if d := get(t, got, snaps); len(d.BlockedBy) != 0 || done.BytesBlocked != 0 {
		t.Errorf("no process: %+v %+v", d, done)
	}
}

// TestProjectRootsOfTheHost: without --all-drives the walk starts in the home folder and in each user-work
// folder outside it. A folder that does not exist is left out. The walk with the fixed drives starts in each
// drive, and it never enters the folders that the sets of the system close.
func TestProjectRootsOfTheHost(t *testing.T) {
	tmp := fixture.Resolve(t.TempDir())
	d1, d2 := filepath.Join(tmp, "D1"), filepath.Join(tmp, "D2")
	f := env.NewFake(d1)
	docs := filepath.Join(d2, "Docs")
	f.SetFolder(env.Documents, docs)
	f.Drives = []string{d1, d2}
	home := f.Folder(env.Home)
	inHome := project(t, filepath.Join(home, "src", "p1"))
	inDocs := project(t, filepath.Join(docs, "p2"))
	onD1 := project(t, filepath.Join(d1, "work", "p3"))
	onD2 := project(t, filepath.Join(d2, "other", "p4"))
	never := []string{project(t, filepath.Join(home, ".vscode", "p"))}
	if f.OS() != env.Windows {
		never = append(never, project(t, filepath.Join(f.Folder(env.Cache), "p")), project(t, filepath.Join(f.Folder(env.Data), "p")),
			project(t, filepath.Join(f.Folder(env.Config), "p")))
	}
	got, _ := scanSum(t, f, Options{}, nil)
	for _, p := range []string{inHome, inDocs} {
		get(t, got, p)
	}
	for _, p := range append([]string{onD1, onD2}, never...) {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("without --all-drives: %s", p)
		}
	}
	got, _ = scanSum(t, f, Options{AllDrives: true}, nil)
	for _, p := range []string{inHome, inDocs, onD1, onD2} {
		get(t, got, p)
	}
	for _, p := range never {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("with --all-drives: %s", p)
		}
	}
	r := newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{AllDrives: true})
	if roots := r.projectRoots(); len(roots) != 2 || env.Key(roots[0]) != env.Key(d1) || env.Key(roots[1]) != env.Key(d2) {
		t.Errorf("roots = %v", roots)
	}
	r = newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{})
	if roots := r.projectRoots(); len(roots) != 2 || env.Key(roots[0]) != env.Key(home) || env.Key(roots[1]) != env.Key(docs) {
		t.Errorf("roots = %v", roots)
	}
	f.Drives = append(f.Drives, filepath.Join(tmp, "missing"))
	f.SetFolder(env.Music, filepath.Join(tmp, "nomusic"))
	r = newRun(newEngine(t, f, out.Discard{}), context.Background(), Options{AllDrives: true})
	if roots := r.projectRoots(); len(roots) != 2 {
		t.Errorf("roots = %v", roots)
	}
}
