package detect

import (
	"strings"
	"testing"

	"ravager/internal/env"
)

// The lists of the built-in detectors for each system. These tests run on each host.

func TestSystemFolderNamesOfEachSystem(t *testing.T) {
	cases := []struct {
		os   env.OS
		name string
		want bool
	}{
		{env.Windows, "Microsoft", true},
		{env.Windows, "com.apple.Safari", false},
		{env.Windows, "Adobe", false},
		{env.Darwin, "com.apple.Safari", true},
		{env.Darwin, "COM.APPLE.dock", true},
		{env.Darwin, "com.docker.docker", true},
		{env.Darwin, "AddressBook", true},
		{env.Darwin, "MobileSync", true},
		{env.Darwin, "Google", true},
		{env.Darwin, "JetBrains", true},
		{env.Darwin, "Homebrew", true},
		{env.Darwin, "org.swift.swiftpm", true},
		{env.Darwin, "Microsoft", false},
		{env.Darwin, "SlackLike", false},
		{env.Linux, "dconf", true},
		{env.Linux, "pulse", true},
		{env.Linux, "google-chrome", true},
		{env.Linux, "mozilla", true},
		{env.Linux, "org.gnome.Nautilus", true},
		{env.Linux, "org.freedesktop.Platform", true},
		{env.Linux, "mesa_shader_cache", true},
		{env.Linux, "pypoetry", true},
		{env.Linux, "keyrings", true},
		{env.Linux, "Microsoft", false},
		{env.Linux, "com.apple.Safari", false},
		{env.Linux, "SlackLike", false},
	}
	for _, c := range cases {
		if got := IsSystemFolderFor(c.os, c.name); got != c.want {
			t.Errorf("IsSystemFolderFor(%s, %q) = %v", c.os, c.name, got)
		}
	}
	// The old function is the function for Windows.
	for _, n := range []string{"Microsoft", "Packages", "Adobe", "dconf", "com.apple.Safari"} {
		if IsSystemFolder(n) != IsSystemFolderFor(env.Windows, n) {
			t.Errorf("IsSystemFolder(%q) is not the answer for Windows", n)
		}
	}
	// A name in a list is in lower case, because the check lowers the case of the name.
	for _, m := range []map[string]bool{systemExact, darwinExact, linuxExact} {
		for n := range m {
			if n != strings.ToLower(n) {
				t.Errorf("the skip name %q is not in lower case", n)
			}
		}
	}
	for _, l := range [][]string{systemPrefix, darwinPrefix, linuxPrefix} {
		for _, n := range l {
			if n != strings.ToLower(n) {
				t.Errorf("the skip prefix %q is not in lower case", n)
			}
		}
	}
}

func TestInstallerExtensionsOfEachSystem(t *testing.T) {
	cases := []struct {
		os   env.OS
		name string
		want bool
	}{
		{env.Windows, "a.exe", true},
		{env.Windows, "a.MSIXBUNDLE", true},
		{env.Windows, "a.dmg", false},
		{env.Windows, "a.deb", false},
		{env.Darwin, "App-1.2.dmg", true},
		{env.Darwin, "App-1.2.DMG", true},
		{env.Darwin, "App.pkg", true},
		{env.Darwin, "a.exe", false},
		{env.Darwin, "a.deb", false},
		{env.Darwin, "a.zip", false},
		{env.Linux, "a.deb", true},
		{env.Linux, "a.rpm", true},
		{env.Linux, "a.DEB", true},
		// An AppImage file is the app itself. A Flatpak or a snap file is not an installer of this list.
		{env.Linux, "a.AppImage", false},
		{env.Linux, "a.appimage", false},
		{env.Linux, "a.APPIMAGE", false},
		{env.Linux, "a.flatpak", false},
		{env.Linux, "a.flatpakref", false},
		{env.Linux, "a.snap", false},
		{env.Linux, "a.exe", false},
		{env.Linux, "a.dmg", false},
		{env.Linux, "a.tar.gz", false},
		{env.Linux, "deb", false},
	}
	for _, c := range cases {
		if got := IsInstallerNameFor(c.os, c.name); got != c.want {
			t.Errorf("IsInstallerNameFor(%s, %q) = %v", c.os, c.name, got)
		}
	}
	if !IsInstallerName("a.MSIXBUNDLE") || IsInstallerName("a.zip") || IsInstallerName("a.dmg") {
		t.Error("IsInstallerName is not the function for Windows")
	}
}

func TestInstallerAppOfEachSystem(t *testing.T) {
	cases := []struct {
		os   env.OS
		file string
		want string
	}{
		{env.Windows, "Firefox Setup 133.0.3.exe", "Firefox"},
		{env.Darwin, "Firefox 133.0.3.dmg", "Firefox"},
		{env.Darwin, "LiveApp-2.3.1-macOS-universal.dmg", "LiveApp"},
		{env.Darwin, "LiveApp-2.3.1-arm64.pkg", "LiveApp"},
		{env.Linux, "liveapp_2.3.1_amd64.deb", "liveapp"},
		{env.Linux, "LiveApp-2.3.1-x86_64.AppImage", "LiveApp"},
		{env.Linux, "liveapp-2.3.1.x86_64.rpm", "liveapp"},
		{env.Linux, "liveapp-2.3.1-linux-aarch64.snap", "liveapp"},
		// A word of another system stays in the name.
		{env.Windows, "LiveApp-macos.exe", "LiveApp macos"},
		{env.Darwin, "node-v22.11.0-x64.pkg", ""},
	}
	for _, c := range cases {
		if got := InstallerAppFor(c.os, c.file); got != c.want {
			t.Errorf("InstallerAppFor(%s, %q) = %q, want %q", c.os, c.file, got, c.want)
		}
	}
}

func TestBuiltinPlacesOfEachSystem(t *testing.T) {
	places := func(os env.OS, id string) string {
		for _, b := range BuiltinsFor(os, Thresholds{}) {
			if b.ID == id {
				return strings.Join(b.Places, "  ")
			}
		}
		t.Fatalf("no detector %s", id)
		return ""
	}
	cases := []struct {
		os   env.OS
		id   string
		want string
	}{
		{env.Windows, OrphanID, `%APPDATA%\*  %LOCALAPPDATA%\*  %USERPROFILE%\AppData\LocalLow\*`},
		{env.Windows, StaleID, `Downloads\*`},
		{env.Windows, InstallerID, `Downloads\*.exe  Downloads\*.msi  Downloads\*.msix  Downloads\*.msixbundle  Downloads\*.appx`},
		{env.Darwin, OrphanID, "%HOME%/Library/Application Support/*  %HOME%/Library/Caches/*  %HOME%/Library/Logs/*  " +
			"%HOME%/Library/Saved Application State/*"},
		{env.Darwin, StaleID, "Downloads/*"},
		{env.Darwin, InstallerID, "Downloads/*.dmg  Downloads/*.pkg"},
		{env.Linux, OrphanID, "%XDG_CONFIG_HOME%/*  %XDG_DATA_HOME%/*  %XDG_CACHE_HOME%/*  %XDG_STATE_HOME%/*  " +
			"%HOME%/.var/app/*  %HOME%/snap/*"},
		{env.Linux, StaleID, "Downloads/*"},
		{env.Linux, InstallerID, "Downloads/*.deb  Downloads/*.rpm"},
	}
	for _, c := range cases {
		if got := places(c.os, c.id); got != c.want {
			t.Errorf("%s %s places:\n  %q\nwant\n  %q", c.os, c.id, got, c.want)
		}
	}
	// The places of the orphan detector are the folders of the set orphan in the layout of the system.
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		l := env.LayoutFor(os, env.SampleInputs(os))
		if got, want := len(strings.Split(places(os, OrphanID), "  ")), len(l.Set(env.SetOrphan)); got != want {
			t.Errorf("%s: %d places for %d orphan folders", os, got, want)
		}
	}
	// Builtins gives the list of the host.
	if got, want := len(Builtins(Thresholds{})[2].Places), len(BuiltinsFor(env.Host, Thresholds{})[2].Places); got != want {
		t.Errorf("Builtins: %d places, want %d", got, want)
	}
}
