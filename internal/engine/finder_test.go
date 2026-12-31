package engine

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/lnk"
	"ravager/internal/out"
	"ravager/internal/recycle"
	"ravager/tools/mkfixture/fixtime"
)

// oldDir makes a folder (and its parents) with an old time.
func oldDir(t *testing.T, days int, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func finderItems(got map[string]out.Detail, rule string) []string {
	var ps []string
	for _, d := range got {
		if d.Rule == rule {
			ps = append(ps, d.Path)
		}
	}
	return ps
}

func TestEmptyFolders(t *testing.T) {
	f := hostFake(t, t.TempDir())
	home, docs := f.Folder(env.Home), f.Folder(env.Documents)
	want := oldDir(t, 30, docs, "Old", "Empty")
	oldDir(t, 30, want, "a", "b")
	put(t, filepath.Join(docs, "Old", "file.txt"), 10)
	dl := oldDir(t, 30, f.Folder(env.Downloads), "unpacked")
	// These are not items.
	oldDir(t, 30, home, "Contacts")       // directly in the home
	oldDir(t, 30, home, ".tool", "cache") // a tool folder
	for _, dir := range f.Folders(env.SetOrphan) {
		oldDir(t, 30, dir, "App", "data") // the data of an app, also in LocalLow
		put(t, filepath.Join(dir, "Other", "x.txt"), 1)
	}
	oldDir(t, 30, docs, "repo", ".git")
	oldDir(t, 30, docs, "repo", "logs") // a git working tree
	put(t, filepath.Join(docs, "Full", "deep", "x.txt"), 1)
	oldDir(t, 30, docs, "Game", "Saved Games")
	age(t, home, 30)
	oldDir(t, 0, docs, "Old", "JustMade")
	// A program that extracts or copies a folder keeps its old write time.
	extracted := oldDir(t, 0, docs, "Old", "Extracted")
	old := time.Now().Add(-90 * 24 * time.Hour)
	if err := os.Chtimes(extracted, old, old); err != nil {
		t.Fatal(err)
	}
	// macOS moves the creation time back with an earlier write time, so give the creation time here.
	if err := fixtime.Default.SetCreated(extracted, time.Now()); err != nil {
		t.Fatal(err)
	}

	got, _ := scanSum(t, f, Options{}, nil)
	ps := finderItems(got, detect.EmptyID)
	if len(ps) != 2 {
		t.Fatalf("empty folders: %v", ps)
	}
	d := get(t, got, want)
	if d.Group != "review" || d.Regenerable || d.Category != "empty" || d.Level != "all" || d.Size != 0 || d.Files != 0 {
		t.Errorf("%+v", d)
	}
	sameAsScan(t, f, Options{}, nil, d)
	sameAsScan(t, f, Options{}, nil, get(t, got, dl))
	if ex := explainWhy(t, f, filepath.Join(docs, "Old", "JustMade"), nil); ex.Candidate || ex.Why != "too_new" {
		t.Errorf("new folder: %+v", ex)
	}
	if ex := explainWhy(t, f, extracted, nil); ex.Candidate || ex.Why != "too_new" {
		t.Errorf("extracted folder: %+v", ex)
	}
	if ex := explainWhy(t, f, docs, nil); ex.Candidate {
		t.Errorf("Documents is a candidate: %+v", ex)
	}
	got, _ = scanSum(t, f, Options{Categories: map[string]bool{"shader": true}}, nil)
	if ps := finderItems(got, detect.EmptyID); len(ps) != 0 {
		t.Errorf("--category shader gives %v", ps)
	}
	got, _ = scanSum(t, f, Options{Paths: []string{filepath.Join(docs, "Old")}}, nil)
	if ps := finderItems(got, detect.EmptyID); len(ps) != 1 {
		t.Errorf("a scan of one folder gives %v", ps)
	}
}

// TestEmptyFolderChecksBeforeTheMove: a folder that got a file after the scan stays.
func TestEmptyFolderChecksBeforeTheMove(t *testing.T) {
	f := hostFake(t, t.TempDir())
	docs := f.Folder(env.Documents)
	a, b := oldDir(t, 30, docs, "x", "a"), oldDir(t, 30, docs, "x", "b")
	put(t, filepath.Join(docs, "x", "keep.txt"), 3)
	age(t, docs, 30)
	var buf bytes.Buffer
	eng := newEngine(t, f, out.NewJSON(&buf, nil))
	eng.Scan(context.Background(), Options{})
	items, err := ReadCleanList(&buf)
	if err != nil || len(items) != 2 {
		t.Fatalf("%v %v", items, err)
	}
	put(t, filepath.Join(b, "new", "work.txt"), 5)
	bin := newBin(t)
	sum := eng.Clean(context.Background(), items, recycle.New(bin), CleanOptions{Review: true}, out.NewJSON(&bytes.Buffer{}, nil))
	if sum.Cleaned != 1 || sum.Kept != 1 || exists(a) || !exists(filepath.Join(b, "new", "work.txt")) {
		t.Errorf("%+v", sum)
	}
}

func TestBrokenShortcuts(t *testing.T) {
	if env.Host != env.Windows {
		t.Skip("shortcuts are for Windows")
	}
	f := hostFake(t, t.TempDir())
	drive := filepath.VolumeName(f.Folder(env.Home)) + `\`
	f.Drives = []string{drive}
	desk, home := f.Folder(env.Desktop), f.Folder(env.Home)
	menu := filepath.Join(f.Folder(env.AppData), `Microsoft\Windows\Start Menu\Programs`)
	live := filepath.Join(home, "live.exe")
	put(t, live, 10)
	inX86 := filepath.Join(f.Folder(env.ProgramFilesX86), "App", "a.exe")
	put(t, inX86, 10)
	gone := filepath.Join(home, "gone", "old.exe")
	link := func(dir, name, target string, drive uint32, envTarget string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, lnk.Make(target, drive, envTarget), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	broken := []string{link(desk, "Old app.lnk", gone, 3, ""), link(menu, "Old.lnk", gone, 3, ""),
		link(desk, "env.lnk", gone, 3, `%USERPROFILE%\gone\old.exe`)}
	kept := map[string]string{
		link(desk, "live.lnk", live, 3, ""):                                                      "target_exists",
		link(desk, "usb.lnk", gone, 2, ""):                                                       "no_target",
		link(desk, "other drive.lnk", `Q:\x\a.exe`, 3, ""):                                       "drive_missing",
		link(desk, "moved env.lnk", gone, 3, `%USERPROFILE%\live.exe`):                           "target_exists",
		link(desk, "no var.lnk", gone, 3, `%NOPE%\live.exe`):                                     "no_target",
		link(desk, "bits.lnk", filepath.Join(f.Folder(env.ProgramFiles), "App", "a.exe"), 3, ""): "target_exists",
	}
	bad := filepath.Join(desk, "damaged.lnk")
	if err := os.WriteFile(bad, []byte("no shortcut"), 0o644); err != nil {
		t.Fatal(err)
	}
	kept[bad] = "no_target"
	// A pin of the taskbar is never read.
	pin := link(filepath.Join(f.Folder(env.AppData), `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar`), "p.lnk", gone, 3, "")

	got, _ := scanSum(t, f, Options{}, nil)
	if ps := finderItems(got, detect.ShortcutID); len(ps) != len(broken) {
		t.Errorf("shortcuts: %v", ps)
	}
	for _, p := range broken {
		d := get(t, got, p)
		if d.Group != "review" || d.Kind != "file" || !strings.Contains(d.Text, "old.exe") {
			t.Errorf("%+v", d)
		}
		sameAsScan(t, f, Options{}, nil, d)
	}
	for p, why := range kept {
		if ex := explainWhy(t, f, p, nil); ex.Candidate || ex.Why != why {
			t.Errorf("%s: %+v, want %s", p, ex, why)
		}
	}
	if ex := explainWhy(t, f, pin, nil); ex.Candidate {
		t.Errorf("a pin of the taskbar is a candidate")
	}
	// A different disk has the drive letter now, or nobody knows which disk it is.
	for _, serial := range []func(string) (uint32, bool){func(string) (uint32, bool) { return 7, true }, func(string) (uint32, bool) { return 0, false }} {
		if ex := explainWhy(t, f, broken[0], func(e *Engine) { e.VolumeSerial = serial }); ex.Candidate || ex.Why != "drive_missing" {
			t.Errorf("another disk: %+v", ex)
		}
	}
	// A junction whose disk is away: the target is not gone.
	away := filepath.Join(home, "away")
	if err := os.MkdirAll(away, 0o755); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(home, "Games")
	if err := exec.Command("cmd", "/c", "mklink", "/J", junction, away).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(away); err != nil {
		t.Fatal(err)
	}
	p := link(desk, "junction.lnk", filepath.Join(junction, "sub", "x.exe"), 3, "")
	if ex := explainWhy(t, f, p, nil); ex.Candidate || ex.Why != "drive_missing" {
		t.Errorf("junction: %+v", ex)
	}
	f.Drives = nil // the drive is not a fixed drive that is here
	if got, _ = scanSum(t, f, Options{}, nil); len(finderItems(got, detect.ShortcutID)) != 0 {
		t.Error("a shortcut to a drive that is not here is a candidate")
	}
}
