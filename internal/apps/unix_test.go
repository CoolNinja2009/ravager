package apps

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ravager/internal/env"
)

// put writes a file with its folders.
func put(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func plistText(id, name, exe string) string {
	return `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + id +
		`</string><key>CFBundleName</key><string>` + name + `</string><key>CFBundleExecutable</key><string>` + exe +
		`</string></dict></plist>`
}

func want(t *testing.T, ev *Evidence, yes, no []string) {
	t.Helper()
	for _, n := range yes {
		if _, ok := ev.Match(n); !ok {
			t.Errorf("%q is not evidence", n)
		}
	}
	for _, n := range no {
		if got, ok := ev.Match(n); ok {
			t.Errorf("%q matched the evidence %q", n, got)
		}
	}
}

func TestFillDarwin(t *testing.T) {
	root := t.TempDir()
	apps1, apps2 := filepath.Join(root, "Applications"), filepath.Join(root, "Home", "Applications")
	cellar, cask := filepath.Join(root, "opt", "homebrew", "Cellar"), filepath.Join(root, "opt", "homebrew", "Caskroom")
	receipts, bin := filepath.Join(root, "receipts"), filepath.Join(root, "usr", "bin")
	// A bundle with an Info.plist, a bundle in a sub folder, a bundle with a bad plist, a plain folder.
	put(t, filepath.Join(apps1, "Paintbox.app", "Contents", "Info.plist"), plistText("com.example.Paintbox", "PB", "pbexec"))
	put(t, filepath.Join(apps1, "Utilities", "Disk Tool.app", "Contents", "Info.plist"), plistText("com.example.disktool", "Disk Tool", "dt"))
	put(t, filepath.Join(apps1, "Broken.app", "Contents", "Info.plist"), "\x00\x01 not a plist")
	mkdir(t, filepath.Join(apps1, "Vendor Suite"))
	put(t, filepath.Join(apps1, "Vendor Suite", "Deep", "Too Deep.app", "Contents", "Info.plist"), plistText("com.example.toodeep", "TooDeep", "td"))
	put(t, filepath.Join(apps1, ".hidden.app", "x"), "x")
	put(t, filepath.Join(apps1, "readme.txt"), "x") // a file is not an app
	put(t, filepath.Join(apps2, "Mine.app", "Contents", "Info.plist"), plistText("org.me.mine", "Mine", "mine"))
	// Homebrew.
	mkdir(t, filepath.Join(cellar, "wget", "1.21.4", "bin"))
	put(t, filepath.Join(cask, "fancybrowser", "126.0.1", "Fancy Browser.app", "Contents", "Info.plist"), plistText("com.fancy.browser", "Fancy", "fancy"))
	mkdir(t, filepath.Join(cask, "fancybrowser", ".metadata"))
	// Receipts and PATH.
	put(t, filepath.Join(receipts, "com.vendor.pkg.Suite.bom"), "")
	put(t, filepath.Join(receipts, "com.vendor.pkg.Suite.plist"), "")
	put(t, filepath.Join(receipts, "junk.txt"), "")
	put(t, filepath.Join(bin, "toolbinary"), "")

	ev := &Evidence{}
	fillUnix(ev, &Roots{OS: env.Darwin, AppFolders: []string{apps1, apps2, cellar, cask, filepath.Join(root, "missing")},
		ReceiptsDir: receipts, PathDirs: []string{bin, filepath.Join(root, "no", "such")}})
	want(t, ev, []string{"Paintbox", "PB", "pbexec", "com.example.Paintbox", "Disk Tool", "disktool", "Broken", "Vendor Suite",
		"Mine", "org.me.mine", "wget", "fancybrowser", "Fancy Browser", "com.fancy.browser", "Suite", "toolbinary"},
		[]string{"Too Deep", "hidden", "readme", "1.21.4", "126.0.1", "junk", "Nothing"})
	if !Reliable(env.Darwin, ev) {
		t.Error("the evidence of a system with apps is not reliable")
	}
}

func TestFillDarwinLinkIsNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	put(t, filepath.Join(outside, "Contents", "Info.plist"), plistText("com.secret.Outside", "Outside", "o"))
	mkdir(t, filepath.Join(outside, "Inner", "Inside Link Target.app"))
	apps1 := filepath.Join(root, "Applications")
	mkdir(t, apps1)
	if err := os.Symlink(outside, filepath.Join(apps1, "Linked.app")); err != nil {
		t.Skip("no symbolic link here: " + err.Error())
	}
	if err := os.Symlink(outside, filepath.Join(apps1, "LinkedFolder")); err != nil {
		t.Skip("no symbolic link here: " + err.Error())
	}
	ev := &Evidence{}
	fillUnix(ev, &Roots{OS: env.Darwin, AppFolders: []string{apps1}})
	// The link counts by its name, and its target is not read.
	want(t, ev, []string{"Linked", "LinkedFolder"}, []string{"com.secret.Outside", "Inside Link Target", "Inner"})
}

func TestFillLinux(t *testing.T) {
	root := t.TempDir()
	opt, snap := filepath.Join(root, "opt"), filepath.Join(root, "snap")
	flat, home := filepath.Join(root, "flatpak", "app"), filepath.Join(root, "home", "Applications")
	dpkg, pacman := filepath.Join(root, "dpkg", "info"), filepath.Join(root, "pacman", "local")
	share1, share2 := filepath.Join(root, "share1", "applications"), filepath.Join(root, "share2", "applications")
	bin := filepath.Join(root, "bin")
	mkdir(t, filepath.Join(opt, "VendorSuite"))
	mkdir(t, filepath.Join(snap, "bin"))
	put(t, filepath.Join(snap, "README"), "x")
	mkdir(t, filepath.Join(snap, "snapapp"))
	mkdir(t, filepath.Join(flat, "org.example.FlatThing", "x86_64"))
	put(t, filepath.Join(home, "Portable-1.0.AppImage"), "")
	put(t, filepath.Join(dpkg, "dpkgtool.list"), "")
	put(t, filepath.Join(dpkg, "libmulti.list"), "")
	put(t, filepath.Join(dpkg, "dpkgtool.md5sums"), "")
	mkdir(t, filepath.Join(pacman, "archtool-1.2-3"))
	put(t, filepath.Join(pacman, "ALPM_DB_VERSION"), "9")
	put(t, filepath.Join(share1, "paintbox.desktop"), "[Desktop Entry]\nName=Paintbox Studio\nExec=env X=1 /opt/paint/bin/paintrun %U\n")
	put(t, filepath.Join(share2, "org.gnome.Nautilus.desktop"), "[Desktop Entry]\nName=Files\nExec=nautilus --new-window %U\n")
	put(t, filepath.Join(bin, "pathprog"), "")

	ev := &Evidence{}
	fillUnix(ev, &Roots{OS: env.Linux, AppFolders: []string{opt, snap, flat, home}, DpkgInfoDir: dpkg, PacmanLocalDir: pacman,
		DesktopDirs: []string{share1, share2, filepath.Join(root, "none")}, PathDirs: []string{bin},
		RPMNames: []string{"rpmtool", "gpg-pubkey"}})
	want(t, ev, []string{"VendorSuite", "snapapp", "org.example.FlatThing", "FlatThing", "Portable-1.0", "dpkgtool", "libmulti",
		"archtool", "paintbox", "Paintbox Studio", "paintrun", "nautilus", "Nautilus", "pathprog", "rpmtool"},
		[]string{"README", "ALPM_DB_VERSION", "AppImage", "Nothing"})
	if !Reliable(env.Linux, ev) {
		t.Error("the evidence of a system with apps is not reliable")
	}
	// A folder that is not on the system is not a failure. A failed rpm is.
	ev2 := &Evidence{}
	fillUnix(ev2, &Roots{OS: env.Linux, AppFolders: []string{opt}, RPMFailed: true})
	if Reliable(env.Linux, ev2) {
		t.Error("a failed rpm must make the evidence not reliable")
	}
}

func TestEvidenceFailsOnATooLongList(t *testing.T) {
	root := t.TempDir()
	old := entryLimit
	entryLimit = 5
	defer func() { entryLimit = old }()
	for i := 0; i < 8; i++ {
		mkdir(t, filepath.Join(root, "App"+strings.Repeat("x", i)+".app"))
	}
	ev := &Evidence{}
	fillUnix(ev, &Roots{OS: env.Darwin, AppFolders: []string{root}})
	if Reliable(env.Darwin, ev) || ev.main != 5 {
		t.Errorf("a list over the limit: reliable %v, main %d", Reliable(env.Darwin, ev), ev.main)
	}
}

func TestEvidenceFailsOnAFileThatIsNotAFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file as a missing folder")
	}
	root := t.TempDir()
	put(t, filepath.Join(root, "afile"), "x")
	mkdir(t, filepath.Join(root, "Good.app"))
	ev := &Evidence{}
	fillUnix(ev, &Roots{OS: env.Darwin, AppFolders: []string{root, filepath.Join(root, "afile")}})
	if Reliable(env.Darwin, ev) {
		t.Error("a root that cannot be read as a folder must make the evidence not reliable")
	}
}

func TestReliable(t *testing.T) {
	good := &Evidence{}
	good.Add("x")
	good.main = 3
	failed := &Evidence{main: 3, failed: true}
	empty := &Evidence{}
	empty.Add("only a process") // a process name is not a main source
	for _, c := range []struct {
		os   env.OS
		ev   *Evidence
		want bool
	}{
		{env.Windows, nil, true},
		{env.Windows, empty, true},
		{env.Windows, failed, true},
		{env.Darwin, good, true},
		{env.Linux, good, true},
		{env.Darwin, nil, false},
		{env.Darwin, empty, false},
		{env.Linux, empty, false},
		{env.Linux, &Evidence{}, false},
		{env.Darwin, failed, false},
		{env.Linux, failed, false},
	} {
		if got := Reliable(c.os, c.ev); got != c.want {
			t.Errorf("Reliable(%s, %+v) = %v, want %v", c.os, c.ev, got, c.want)
		}
	}
}

func TestBuildWithNoRootsIsNotReliable(t *testing.T) {
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		e := env.NewFakeOS(os, t.TempDir())
		ev := Build(Sources{}, e, []string{"runner"})
		if Reliable(os, ev) {
			t.Errorf("%s: a run with no source must not be reliable", os)
		}
		if _, ok := ev.Match("runner"); !ok {
			t.Errorf("%s: a process is evidence", os)
		}
	}
}

func TestRootsFor(t *testing.T) {
	e := env.NewFakeOS(env.Linux, t.TempDir())
	e.Vars["PATH"] = "/usr/local/bin:/usr/bin::relative/bin:/usr/bin:/bin/"
	e.Vars["XDG_DATA_DIRS"] = "/opt/share:/usr/share"
	r := RootsFor(e)
	if got := strings.Join(r.PathDirs, " "); got != "/usr/local/bin /usr/bin /bin" {
		t.Errorf("PATH: %q", got)
	}
	has := func(list []string, p string) bool {
		for _, x := range list {
			if x == p {
				return true
			}
		}
		return false
	}
	for _, p := range []string{"/opt/share/applications", "/usr/share/applications", "/var/lib/flatpak/exports/share/applications"} {
		if !has(r.DesktopDirs, p) {
			t.Errorf("no desktop folder %s in %q", p, r.DesktopDirs)
		}
	}
	if has(r.DesktopDirs, "/usr/local/share/applications") {
		t.Error("XDG_DATA_DIRS is set, so the default is not used")
	}
	if r.DpkgInfoDir == "" || r.PacmanLocalDir == "" || len(r.AppFolders) == 0 {
		t.Errorf("roots: %+v", r)
	}
	delete(e.Vars, "XDG_DATA_DIRS")
	if r := RootsFor(e); !has(r.DesktopDirs, "/usr/local/share/applications") || !has(r.DesktopDirs, "/usr/share/applications") {
		t.Errorf("the default of XDG_DATA_DIRS: %q", r.DesktopDirs)
	}
	m := RootsFor(env.NewFakeOS(env.Darwin, t.TempDir()))
	if m.ReceiptsDir != "/var/db/receipts" || m.DpkgInfoDir != "" || len(m.DesktopDirs) != 0 {
		t.Errorf("darwin roots: %+v", m)
	}
}
