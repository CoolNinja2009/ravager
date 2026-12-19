package engine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/scan"
)

// These tests need things that only Windows has: the process names with .exe, the rules with running_app and
// proof names (the Electron caches), the fixed drives, Program Files and the folder $Recycle.Bin.

func TestBlockedByRunningAndRunningApp(t *testing.T) {
	f := env.NewFake(t.TempDir())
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

func TestAllDrivesAndKnownFolderRoots(t *testing.T) {
	tmp := t.TempDir()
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

func TestProofUsesTheReaderOfTheEngine(t *testing.T) {
	f := env.NewFake(t.TempDir())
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
