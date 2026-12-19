package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
)

// TestOrphanDetectorWindows is the orphan test of Windows: LocalLow, the registry, the Store packages, the
// folder Program Files and the folders of Microsoft. The test of each system is TestOrphanDetectorOnEachSystem.
func TestOrphanDetectorWindows(t *testing.T) {
	f := env.NewFake(t.TempDir())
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

// TestOrphanGateDoesNotChangeWindows: on Windows an empty list of evidence is a valid list, so the result is
// the old one (the folder does not exist here, so it is empty).
func TestOrphanGateDoesNotChangeWindows(t *testing.T) {
	f := env.NewFake(t.TempDir())
	p := filepath.Join(f.Folder(env.AppData), "NoSuchTool")
	if why := orphanWhy(t, f, &apps.Evidence{}, p); why == "no_evidence" || why != "empty" {
		t.Errorf("Windows, empty evidence: why %q", why)
	}
}
