//go:build windows

package engine

import (
	"path/filepath"
	"testing"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
)

// After an uninstall, the folders of the app need no age. Nothing else changes.
func TestRemovedAppNeedsNoAge(t *testing.T) {
	f := env.NewFake(t.TempDir())
	ap, la := f.Folder(env.AppData), f.Folder(env.LocalAppData)
	left := filepath.Join(ap, "Photo Tool")
	putOld(t, filepath.Join(left, "data.bin"), 5000, 0)
	word := filepath.Join(la, "Contoso")
	putOld(t, filepath.Join(word, "data.bin"), 5000, detect.RemovedDays+5)
	inUse := filepath.Join(ap, "Contoso") // one word of the name, and something uses it: it is not only for this app
	putOld(t, filepath.Join(inUse, "data.bin"), 5000, 3)
	putOld(t, filepath.Join(la, "Android", "Sdk", "a.jar"), 5000, 300)
	other := filepath.Join(la, "Photoshelf")
	putOld(t, filepath.Join(other, "a"), 5000, 0)
	secret := filepath.Join(la, "Photo Tool")
	putOld(t, filepath.Join(secret, "Local Storage", "leveldb", "x"), 100, 0)

	got, _ := scanSum(t, f, Options{}, nil)
	if len(got) != 0 {
		t.Fatalf("no option: %v", got)
	}
	o := Options{Limits: detect.Thresholds{Removed: "Contoso Photo Tool 3.1"}}
	got, _ = scanSum(t, f, o, nil)
	if len(got) != 2 {
		t.Errorf("found %d items: %v", len(got), got)
	}
	d := get(t, got, left)
	if d.Group != "review" || d.Regenerable || d.Category != "orphan" || d.Reasons[len(d.Reasons)-1] != "removed" ||
		d.Text != "You removed Contoso Photo Tool 3.1, and no installed app has the name Photo Tool." {
		t.Errorf("%+v", d)
	}
	sameAsScan(t, f, o, nil, d)
	get(t, got, word)
}

func TestFullName(t *testing.T) {
	for _, c := range []struct {
		folder, app string
		want        bool
	}{{"Discord", "Discord 1.0.9", true}, {"photo tool", "Contoso Photo Tool 3.1", true}, {"ContosoPhotoTool", "Contoso Photo Tool (x64)", true},
		{"Android", "Android Studio", false}, {"Studio", "Android Studio", false}, {"Discord PTB", "Discord", false}, {"Discord", "Discord PTB", false},
		{"Visual Studio", "Microsoft Visual Studio Code (User)", false}, {"7-Zip", "7-Zip 24.08 (x64)", true}, {"24.08", "7-Zip 24.08", false}, {"", "", false}} {
		if got := apps.FullName(c.folder, c.app); got != c.want {
			t.Errorf("%q, %q: %v", c.folder, c.app, got)
		}
	}
	if !detect.IsSystemFolder("Android") {
		t.Error("the SDK of Android can be an orphan")
	}
}

func TestSameApp(t *testing.T) {
	for _, c := range []struct {
		folder, app string
		want        bool
	}{{"Mozilla", "Mozilla Firefox", true}, {"mozilla firefox", "Mozilla Firefox (x64)", true}, {"Fire", "Mozilla Firefox", false},
		{"App", "My App", false}, {"", "My App", false}, {"7z", "7z", false}, {"Photoshelf", "Contoso Photo Tool", false}} {
		if got := apps.SameApp(c.folder, c.app); got != c.want {
			t.Errorf("%q, %q: %v", c.folder, c.app, got)
		}
	}
}
