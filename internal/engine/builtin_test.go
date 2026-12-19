package engine

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/tools/mkfixture/fixture"
)

// age sets the write, access and creation times of a file or of all that a folder holds.
func age(t *testing.T, root string, days int) {
	t.Helper()
	tm := time.Now().Add(-time.Duration(days)*24*time.Hour - time.Hour) // one hour more: the fake clock is older
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := os.Chtimes(p, tm, tm); err != nil {
			return err
		}
		return fixture.SetCreated(p, tm)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// putOld writes a file with an age in days.
func putOld(t *testing.T, p string, n, days int) {
	t.Helper()
	put(t, p, n)
	age(t, p, days)
}

// evidenceOf makes an engine tweak with registry data and processes.
func evidenceOf(s apps.Sources, procs ...string) func(*Engine) {
	return func(e *Engine) {
		env := e.Env
		e.Procs = func() []string { return procs }
		e.Apps = func(p []string) *apps.Evidence { return apps.Build(s, env, p) }
	}
}

// sameAsScan checks that explain gives the same item as scan.
func sameAsScan(t *testing.T, f *env.Fake, opts Options, tweak func(*Engine), d out.Detail) {
	t.Helper()
	eng := newEngine(t, f, out.Discard{})
	if tweak != nil {
		tweak(eng)
	}
	ex := eng.ExplainWith(context.Background(), d.Path, opts)
	if ex.Item == nil {
		t.Errorf("explain %s: not a candidate: %+v", d.Path, ex)
		return
	}
	i := *ex.Item
	if i.Size != d.Size || i.Group != d.Group || i.Rule != d.Rule || i.Kind != d.Kind || i.LastUsed != d.LastUsed ||
		i.Category != d.Category || strings.Join(i.Reasons, ",") != strings.Join(d.Reasons, ",") || i.Text != d.Text {
		t.Errorf("explain differs from scan:\n%+v\n%+v", i, d)
	}
}

func explainWhy(t *testing.T, f *env.Fake, path string, tweak func(*Engine)) out.Explain {
	t.Helper()
	eng := newEngine(t, f, out.Discard{})
	if tweak != nil {
		tweak(eng)
	}
	return eng.ExplainWith(context.Background(), path, Options{})
}

func TestOrphanDetector(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	ap, la, low := f.Folder(env.AppData), f.Folder(env.LocalAppData), f.Folder(env.LocalLow)
	orphan := filepath.Join(ap, "OldTool")
	putOld(t, filepath.Join(orphan, "data.bin"), 5000, 300)
	lowOrphan := filepath.Join(low, "Old Game Studio")
	putOld(t, filepath.Join(lowOrphan, "x", "y.dat"), 3000, 400)
	fresh := filepath.Join(la, "NewTool")
	putOld(t, filepath.Join(fresh, "a"), 100, 10)
	system := filepath.Join(ap, "Microsoft", "Teams")
	putOld(t, filepath.Join(system, "a"), 100, 400)
	secret := filepath.Join(ap, "OldChat")
	putOld(t, filepath.Join(secret, "Local Storage", "leveldb", "x"), 100, 400)
	ruled := filepath.Join(ap, "OldElectron")
	putOld(t, filepath.Join(ruled, "Cache", "Cache_Data", "x"), 100, 400)

	got, _ := scanSum(t, f, Options{}, nil)
	d := get(t, got, orphan)
	if d.Group != "review" || d.Regenerable || d.Category != "orphan" || d.Rule != detect.OrphanID || d.Kind != "dir" ||
		strings.Join(d.Reasons, ",") != "detector,orphan,no_app,idle_days:300" ||
		d.Text != "No installed app has the name OldTool. Nobody used this folder for 10 months." {
		t.Errorf("orphan: %+v", d)
	}
	sameAsScan(t, f, Options{}, nil, d)
	get(t, got, lowOrphan)
	for _, p := range []string{fresh, filepath.Join(ap, "Microsoft"), secret, ruled} {
		if c, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("%s must not be an orphan: %+v", p, c)
		}
	}
	get(t, got, filepath.Join(ruled, "Cache")) // the rule wins
	for p, why := range map[string]string{fresh: "too_new", filepath.Join(ap, "Microsoft"): "system_folder",
		secret: "contains_secret", ruled: "rule_inside"} {
		if ex := explainWhy(t, f, p, nil); ex.Candidate || ex.Why != why {
			t.Errorf("explain %s: %+v, want %s", p, ex, why)
		}
	}

	// Each source of evidence keeps the folder.
	pf := filepath.Join(f.Folder(env.ProgramFiles), "Vendor", "OldTool")
	pkg := filepath.Join(la, "Packages", "Contoso.OldTool_8wekyb3d8bbwe")
	for name, c := range map[string]struct {
		tweak func(*Engine)
		dir   string
	}{
		"uninstall": {evidenceOf(apps.Sources{Uninstall: []apps.Uninstall{{DisplayName: "OldTool Pro 2"}}}), ""},
		"publisher": {evidenceOf(apps.Sources{Uninstall: []apps.Uninstall{{DisplayName: "X", Publisher: "OldTool Inc."}}}), ""},
		"program":   {nil, pf},
		"package":   {nil, pkg},
		"process":   {evidenceOf(apps.Sources{}, "OldTool.exe"), ""},
	} {
		if c.dir != "" {
			if err := os.MkdirAll(c.dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		got, _ := scanSum(t, f, Options{}, c.tweak)
		if _, ok := got[strings.ToLower(orphan)]; ok {
			t.Errorf("%s: the folder of an installed app is an orphan", name)
		}
		if ex := explainWhy(t, f, orphan, c.tweak); ex.Why != "app_installed" || ex.Evidence == "" {
			t.Errorf("%s: explain %+v", name, ex)
		}
		if c.dir != "" {
			if err := os.RemoveAll(c.dir); err != nil {
				t.Fatal(err)
			}
		}
	}
	// --orphan-days and --category.
	got, _ = scanSum(t, f, Options{Limits: detect.Thresholds{OrphanDays: 350}}, nil)
	if _, ok := got[strings.ToLower(orphan)]; ok {
		t.Error("--orphan-days 350 still gives the folder of 300 days")
	}
	got, _ = scanSum(t, f, Options{Categories: map[string]bool{"shader": true}}, func(e *Engine) {
		e.Apps = func([]string) *apps.Evidence {
			t.Error("the evidence was built for a scan without the detectors")
			return nil
		}
	})
	if len(got) != 0 {
		t.Errorf("category shader: %v", keys(got))
	}
}

func TestDownloadsDetectors(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	dl := f.Folder(env.Downloads)
	lim := Options{Limits: detect.Thresholds{StaleMinSize: 8000}}
	staleFile := filepath.Join(dl, "old.iso")
	putOld(t, staleFile, 20000, 300)
	staleDir := filepath.Join(dl, "old photos")
	putOld(t, filepath.Join(staleDir, "a.raw"), 10000, 300)
	putOld(t, filepath.Join(staleDir, "b", "c.raw"), 10000, 250)
	small := filepath.Join(dl, "small.bin")
	putOld(t, small, 100, 300)
	fresh := filepath.Join(dl, "fresh.bin")
	put(t, fresh, 20000)
	old := time.Now().Add(-300 * 24 * time.Hour)
	if err := os.Chtimes(fresh, old, old); err != nil { // only the creation time is new
		t.Fatal(err)
	}
	pem := filepath.Join(dl, "server.pem")
	putOld(t, pem, 20000, 300)
	vhd := filepath.Join(dl, "disk.vhdx")
	putOld(t, vhd, 20000, 300)
	inst := filepath.Join(dl, "LiveApp-Setup-2.3.1.exe")
	putOld(t, inst, 1<<20+10, 60)
	instOld := filepath.Join(dl, "LiveApp Setup 1.0.msi")
	putOld(t, instOld, 1<<20+10, 400)
	noApp := filepath.Join(dl, "OtherApp-Setup-1.0.exe")
	putOld(t, noApp, 1<<20+10, 60)
	if err := os.MkdirAll(filepath.Join(f.Folder(env.ProgramFiles), "LiveApp"), 0o755); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(dl, "webproj")
	putOld(t, filepath.Join(proj, "package.json"), 100, 300)
	putOld(t, filepath.Join(proj, "node_modules", "x", "i.js"), 20000, 300)
	newProj := filepath.Join(dl, "newproj")
	putOld(t, filepath.Join(newProj, "package.json"), 100, 10)
	putOld(t, filepath.Join(newProj, "node_modules", "x", "i.js"), 20000, 10)

	got, _ := scanSum(t, f, lim, nil)
	for _, p := range []string{staleFile, staleDir} {
		d := get(t, got, p)
		wantKind := "file"
		if p == staleDir {
			wantKind = "dir"
		}
		if d.Category != "stale" || d.Rule != detect.StaleID || d.Group != "review" || d.Kind != wantKind || d.Regenerable ||
			!has(d.Reasons, "stale") || d.Text == "" {
			t.Errorf("stale %s: %+v", p, d)
		}
		sameAsScan(t, f, lim, nil, d)
	}
	if d := get(t, got, staleDir); !has(d.Reasons, "idle_days:250") || d.Files != 2 {
		t.Errorf("the newest in the tree: %+v", d)
	}
	for _, p := range []string{inst, instOld} {
		d := get(t, got, p)
		if d.Category != "leftover" || d.Rule != detect.InstallerID || d.App != "LiveApp" || d.Kind != "file" ||
			!has(d.Reasons, "installer") || !has(d.Reasons, "app_installed") || d.Text != "The installer of LiveApp, which is installed." {
			t.Errorf("installer %s: %+v", p, d)
		}
		sameAsScan(t, f, lim, nil, d)
	}
	// A stale folder of Downloads wins over the project folders inside it. A project in a folder that is not
	// stale keeps its candidate.
	if d := get(t, got, proj); d.Category != "stale" {
		t.Errorf("the stale project folder: %+v", d)
	}
	get(t, got, filepath.Join(newProj, "node_modules"))
	for p, why := range map[string]string{small: "too_small", fresh: "too_new", pem: "secret", vhd: "vm_disk",
		noApp: "too_new", filepath.Join(proj, "node_modules"): "", newProj: ""} {
		if _, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("%s must not be a candidate", p)
		}
		if why == "" {
			continue
		}
		eng := newEngine(t, f, out.Discard{})
		if ex := eng.ExplainWith(context.Background(), p, lim); ex.Candidate || ex.Why != why {
			t.Errorf("explain %s: %+v, want %s", p, ex, why)
		}
	}
	// The default size limit (100 MiB) refuses all stale items here. Installers stay.
	got, _ = scanSum(t, f, Options{}, nil)
	if _, ok := got[strings.ToLower(staleFile)]; ok {
		t.Error("the default size limit")
	}
	get(t, got, inst)
	// A scan with paths reports only the entries inside them.
	got, _ = scanSum(t, f, Options{Paths: []string{staleDir}, Limits: lim.Limits}, nil)
	if len(got) != 1 {
		t.Errorf("paths: %v", keys(got))
	}
	// --category stale: no installer, and the installers are not stale (too new or reported as installer).
	got, _ = scanSum(t, f, Options{Categories: map[string]bool{"stale": true}, Limits: lim.Limits}, nil)
	for p, d := range got {
		if d.Category != "stale" {
			t.Errorf("category stale gave %s %s", p, d.Category)
		}
	}
	if _, ok := got[strings.ToLower(instOld)]; ok {
		t.Error("an installer that is also stale must be reported as an installer only")
	}
}

func TestBulkAccessIsNotAUse(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	f.LastAccess = true
	dl := f.Folder(env.Downloads)
	lim := Options{Limits: detect.Thresholds{StaleMinSize: 4000}}
	yesterday := time.Now().Add(-24 * time.Hour)
	old := time.Now().Add(-300 * 24 * time.Hour)
	touch := func(p string, at time.Time) {
		t.Helper()
		if err := os.Chtimes(p, at, old); err != nil {
			t.Fatal(err)
		}
	}
	var scanned []string
	for i := 0; i < 12; i++ {
		p := filepath.Join(dl, "old"+itoa(i)+".bin")
		putOld(t, p, 5000, 300)
		touch(p, yesterday) // a bulk reader read them all yesterday
		scanned = append(scanned, p)
	}
	used := filepath.Join(dl, "used.bin")
	putOld(t, used, 5000, 300)
	touch(used, time.Now().Add(-3*24*time.Hour)) // a person opened this one file
	dir := filepath.Join(dl, "old folder")
	putOld(t, filepath.Join(dir, "a.bin"), 5000, 300)
	touch(filepath.Join(dir, "a.bin"), yesterday) // too small to show a bulk day itself
	putOld(t, filepath.Join(dir, "b.bin"), 5000, 300)

	got, _ := scanSum(t, f, lim, nil)
	for _, p := range append(scanned, dir) {
		d := get(t, got, p)
		if d.Category != "stale" || !has(d.Reasons, "bulk_access") || has(d.Reasons, "last_access") {
			t.Errorf("%s: %+v", p, d)
		}
		sameAsScan(t, f, lim, nil, d)
	}
	if _, ok := got[strings.ToLower(used)]; ok {
		t.Error("a file that a person opened 3 days ago is stale")
	}
	ex := newEngine(t, f, out.Discard{}).ExplainWith(context.Background(), used, lim)
	if ex.Why != "too_new" {
		t.Errorf("explain used.bin: %+v", ex)
	}
	// A rule candidate whose files were all read on one day keeps the write time, with bulk_access.
	d3d := filepath.Join(f.Folder(env.LocalAppData), "D3DSCache")
	for i := 0; i < 12; i++ {
		p := filepath.Join(d3d, "s"+itoa(i))
		putOld(t, p, 100, 200)
		touch(p, yesterday)
	}
	got, _ = scanSum(t, f, Options{}, nil)
	if d := get(t, got, d3d); !has(d.Reasons, "bulk_access") || has(d.Reasons, "last_access") || d.LastUsed != d.NewestWrite {
		t.Errorf("rule candidate: %+v", d)
	}
	// Without the bulk reader, a recent access counts, and only then last_access is a reason.
	f.LastAccess = false
	got, _ = scanSum(t, f, Options{}, nil)
	if d := get(t, got, d3d); has(d.Reasons, "bulk_access") || has(d.Reasons, "last_access") {
		t.Errorf("access not recorded: %+v", d.Reasons)
	}
}
