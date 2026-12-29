package engine

import (
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
)

// TestAppCaches scans a fake profile with the folders of Discord, VS Code and an app with old logs.
func TestAppCaches(t *testing.T) {
	f := env.NewFake(t.TempDir())
	roam := f.Folder(env.AppData)
	putOld(t, filepath.Join(roam, "discord", "Cache", "Cache_Data", "f_1"), 9000, 3)
	putOld(t, filepath.Join(roam, "discord", "Local Storage", "leveldb", "x"), 9000, 3)
	putOld(t, filepath.Join(roam, "Slack", "Cache", "images", "x"), 9000, 3) // not a Chromium cache
	putOld(t, filepath.Join(roam, "Code", "CachedData", "abc", "x"), 9000, 3)
	putOld(t, filepath.Join(roam, "Live", "logs", "a.log"), 9000, 60)
	putOld(t, filepath.Join(roam, "Live", "new.txt"), 100, 1)
	putOld(t, filepath.Join(roam, "Fresh", "logs", "a.log"), 9000, 3)
	putOld(t, filepath.Join(roam, "NotLogs", "logs", "a.dat"), 9000, 60)
	putOld(t, filepath.Join(roam, "NotLogs", "new.txt"), 100, 1)
	putOld(t, filepath.Join(roam, "GoneTool", "logs", "a.log"), 9000, 300)

	got, _ := scanSum(t, f, Options{}, nil)
	if d := get(t, got, filepath.Join(roam, "discord", "Cache")); d.Group != "safe" || d.App != "Discord" || len(d.BlockedBy) != 0 {
		t.Errorf("discord: %+v", d)
	}
	get(t, got, filepath.Join(roam, "Code", "CachedData"))
	if d := get(t, got, filepath.Join(roam, "Live", "logs")); d.Rule != "app-logs" || d.Group != "review" || d.Regenerable {
		t.Errorf("logs: %+v", d)
	}
	// An old log folder does not hide the orphan that holds it.
	if d := get(t, got, filepath.Join(roam, "GoneTool")); d.Rule != "orphan" {
		t.Errorf("orphan: %+v", d)
	}
	for _, p := range []string{`Slack\Cache`, `Fresh\logs`, `NotLogs\logs`, `discord\Local Storage`, `GoneTool\logs`} {
		if d, ok := got[strings.ToLower(filepath.Join(roam, p))]; ok {
			t.Errorf("%s is a candidate: %+v", p, d)
		}
	}
	got, _ = scanSum(t, f, Options{}, func(e *Engine) { e.Procs = func() []string { return []string{"Discord.exe"} } })
	if d := get(t, got, filepath.Join(roam, "discord", "Cache")); len(d.BlockedBy) != 1 {
		t.Errorf("Discord runs, but the item is not blocked: %+v", d)
	}
}

// TestSteamCaches finds the caches of a library in Program Files and of a library on another drive, and never a game.
func TestSteamCaches(t *testing.T) {
	root := t.TempDir()
	f := env.NewFake(root)
	drive := filepath.Join(root, "drive")
	f.Sets[env.SetSteam] = append(f.Sets[env.SetSteam], filepath.Join(drive, "*"))
	pf := filepath.Join(f.Folder(env.ProgramFilesX86), "Steam", "steamapps")
	other := filepath.Join(drive, "SteamLibrary", "steamapps")
	for _, base := range []string{pf, other} {
		putOld(t, filepath.Join(base, "shadercache", "730", "x.foz"), 9000, 3)
		putOld(t, filepath.Join(base, "downloading", "440", "x"), 9000, 60)
		putOld(t, filepath.Join(base, "common", "Game", "x"), 9000, 600)
	}
	got, _ := scanSum(t, f, Options{}, nil)
	for _, base := range []string{pf, other} {
		get(t, got, filepath.Join(base, "shadercache"))
		get(t, got, filepath.Join(base, "downloading"))
	}
	for k := range got {
		if strings.Contains(k, "common") {
			t.Errorf("a game is a candidate: %s", k)
		}
	}
}
