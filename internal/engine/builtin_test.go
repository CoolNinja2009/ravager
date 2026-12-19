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
	"ravager/tools/mkfixture/fixtime"
)

// age sets the write, access and creation times of a file or of all that a folder holds.
func age(t *testing.T, root string, days int) {
	t.Helper()
	tm := time.Now().Add(-time.Duration(days)*24*time.Hour - time.Hour) // one hour more: the fake clock is older
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := fixtime.Default.SetTimes(p, tm, tm); err != nil {
			return err
		}
		return fixtime.Default.SetCreated(p, tm)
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
		en := e.Env
		e.Procs = func() []string { return procs }
		e.Apps = func(p []string) *apps.Evidence {
			src := s
			if src.Roots == nil && en.OS() != env.Windows {
				// macOS and Linux: the folders of the set apps of the fake profile, never the real system.
				src.Roots = &apps.Roots{OS: en.OS(), AppFolders: en.Folders(env.SetApps)}
			}
			return apps.Build(src, en, p)
		}
	}
}

// installApp makes the folder of an installed app in the folder of the set apps of the fake profile of the
// host (Program Files on Windows, /Applications on macOS, /opt on Linux). The evidence of macOS and Linux needs
// at least one app to be reliable.
func installApp(t *testing.T, f *env.Fake, name string) string {
	t.Helper()
	var dir string
	switch f.OS() {
	case env.Windows:
		dir = filepath.Join(f.Folder(env.ProgramFiles), name)
	case env.Darwin:
		dir = filepath.Join(appsFolder(t, f, "Applications"), name+".app")
	default:
		dir = filepath.Join(appsFolder(t, f, "opt"), name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// appsFolder gives the folder of the set apps with a base name.
func appsFolder(t *testing.T, f *env.Fake, base string) string {
	t.Helper()
	for _, p := range f.Folders(env.SetApps) {
		if filepath.Base(p) == base {
			return p
		}
	}
	t.Fatalf("the set apps of %s has no folder %s", f.OS(), base)
	return ""
}

// hostSafeRule gives the path of a safe rule folder of the host. Its rule is old-safe in the fixture.
func hostSafeRule(t *testing.T, f *env.Fake) string {
	t.Helper()
	if f.OS() == env.Windows {
		return rulePath(t, f, "d3d-shader-cache", 0)
	}
	return rulePath(t, f, "go-build-cache", 0)
}

// installerNames gives the names of installers for the host: an installer of an app that is installed, an
// older one, and one of an app that is not installed.
func installerNames(os env.OS) (live, old, other string) {
	switch os {
	case env.Darwin:
		return "LiveApp-2.3.1-macOS-universal.dmg", "LiveApp-1.0.0-arm64.pkg", "OtherApp-1.0.0-arm64.pkg"
	case env.Linux:
		return "liveapp_2.3.1_amd64.deb", "liveapp-1.0.0.x86_64.rpm", "otherapp_1.0.0_amd64.deb"
	}
	return "LiveApp-Setup-2.3.1.exe", "LiveApp Setup 1.0.msi", "OtherApp-Setup-1.0.exe"
}

// liveAppName is the name of the folder of the installed app on the host.
func liveAppName(os env.OS) string {
	if os == env.Linux {
		return "liveapp"
	}
	return "LiveApp"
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

func TestDownloadsDetectors(t *testing.T) {
	liveName, oldName, otherName := installerNames(env.Host)
	f := hostFake(t, t.TempDir())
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
	if err := fixtime.Default.SetCreated(fresh, time.Now()); err != nil {
		t.Fatal(err)
	}
	pem := filepath.Join(dl, "server.pem")
	putOld(t, pem, 20000, 300)
	vhd := filepath.Join(dl, "disk.vhdx")
	putOld(t, vhd, 20000, 300)
	inst := filepath.Join(dl, liveName)
	putOld(t, inst, 1<<20+10, 60)
	instOld := filepath.Join(dl, oldName)
	putOld(t, instOld, 1<<20+10, 400)
	noApp := filepath.Join(dl, otherName)
	putOld(t, noApp, 1<<20+10, 60)
	installApp(t, f, liveAppName(f.OS()))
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
	wantApp := detect.InstallerAppFor(f.OS(), liveName)
	for _, p := range []string{inst, instOld} {
		d := get(t, got, p)
		if d.Category != "leftover" || d.Rule != detect.InstallerID || d.App != wantApp || d.Kind != "file" ||
			!has(d.Reasons, "installer") || !has(d.Reasons, "app_installed") || d.Text != "The installer of "+wantApp+", which is installed." {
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
	f := hostFake(t, t.TempDir())
	f.LastAccess = true
	dl := f.Folder(env.Downloads)
	lim := Options{Limits: detect.Thresholds{StaleMinSize: 4000}}
	yesterday := time.Now().Add(-24 * time.Hour)
	old := time.Now().Add(-300 * 24 * time.Hour)
	touch := func(p string, at time.Time) {
		t.Helper()
		if err := fixtime.Default.SetTimes(p, at, old); err != nil {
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
	d3d := hostSafeRule(t, f)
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

// TestOrphanDetectorOnEachSystem is the orphan test of the host. Windows has more cases (TestOrphanDetectorWindows).
// On macOS and Linux an installed app must be in the fake profile, because the evidence needs a main source.
func TestOrphanDetectorOnEachSystem(t *testing.T) {
	f := hostFake(t, t.TempDir())
	data := f.Folder(env.Data)
	if f.OS() == env.Windows {
		data = f.Folder(env.AppData)
	}
	installApp(t, f, "OtherInstalledApp") // the evidence needs one app that is installed
	orphan := filepath.Join(data, "OldTool")
	putOld(t, filepath.Join(orphan, "data.bin"), 5000, 300)
	fresh := filepath.Join(data, "NewTool")
	putOld(t, filepath.Join(fresh, "a"), 100, 10)
	secret := filepath.Join(data, "OldChat")
	putOld(t, filepath.Join(secret, "Local Storage", "leveldb", "x"), 100, 400)

	got, _ := scanSum(t, f, Options{}, nil)
	d := get(t, got, orphan)
	if d.Group != "review" || d.Regenerable || d.Category != "orphan" || d.Rule != detect.OrphanID || d.Kind != "dir" ||
		strings.Join(d.Reasons, ",") != "detector,orphan,no_app,idle_days:300" ||
		d.Text != "No installed app has the name OldTool. Nobody used this folder for 10 months." {
		t.Errorf("orphan: %+v", d)
	}
	sameAsScan(t, f, Options{}, nil, d)
	for _, p := range []string{fresh, secret} {
		if c, ok := got[strings.ToLower(p)]; ok {
			t.Errorf("%s must not be an orphan: %+v", p, c)
		}
	}
	for p, why := range map[string]string{fresh: "too_new", secret: "contains_secret"} {
		if ex := explainWhy(t, f, p, nil); ex.Candidate || ex.Why != why {
			t.Errorf("explain %s: %+v, want %s", p, ex, why)
		}
	}
	// Each source of evidence keeps the folder: an app folder, and a process.
	app := installApp(t, f, "OldTool")
	got, _ = scanSum(t, f, Options{}, nil)
	if _, ok := got[strings.ToLower(orphan)]; ok {
		t.Error("the folder of an installed app is an orphan")
	}
	if ex := explainWhy(t, f, orphan, nil); ex.Why != "app_installed" || ex.Evidence == "" {
		t.Errorf("app folder: explain %+v", ex)
	}
	if err := os.RemoveAll(app); err != nil {
		t.Fatal(err)
	}
	tweak := evidenceOf(apps.Sources{}, "OldTool")
	got, _ = scanSum(t, f, Options{}, tweak)
	if _, ok := got[strings.ToLower(orphan)]; ok {
		t.Error("the folder of a running app is an orphan")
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

// TestNoEvidenceGivesNoOrphan: on macOS and Linux a fake profile with no installed app gives no orphan, because
// the evidence has no main source. Windows keeps its old behavior (an empty list is a valid list).
func TestNoEvidenceGivesNoOrphan(t *testing.T) {
	f := hostFake(t, t.TempDir())
	data := f.Folder(env.Data)
	if f.OS() == env.Windows {
		data = f.Folder(env.AppData)
	}
	orphan := filepath.Join(data, "OldTool")
	putOld(t, filepath.Join(orphan, "data.bin"), 5000, 300)
	got, _ := scanSum(t, f, Options{}, nil)
	_, found := got[strings.ToLower(orphan)]
	if want := f.OS() == env.Windows; found != want {
		t.Errorf("orphan found = %v, want %v", found, want)
	}
}
