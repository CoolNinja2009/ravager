package detect

import (
	"testing"

	"ravager/internal/env"
)

func TestIsSystemFolder(t *testing.T) {
	for n, want := range map[string]bool{"Microsoft": true, "MicrosoftEdge": true, "Windows Mail": true,
		"Packages": true, "Temp": true, "Package Cache": true, "CrashDumps": true, "SlackLike": false, "Adobe": false} {
		if got := IsSystemFolder(n); got != want {
			t.Errorf("IsSystemFolder(%q) = %v", n, got)
		}
	}
}

func TestInstallerApp(t *testing.T) {
	for in, want := range map[string]string{
		"Firefox Setup 133.0.3.exe":      "Firefox",
		"LiveApp-Setup-2.3.1.exe":        "LiveApp",
		"Git-2.47.1-64-bit.exe":          "",
		"node-v22.11.0-x64.msi":          "",
		"OBS-Studio-31.0-Windows.exe":    "OBS Studio",
		"python-3.13.1-amd64.exe":        "python",
		"VSCodeUserSetup-x64-1.95.3.exe": "VSCodeUserSetup",
	} {
		if got := InstallerApp(in); got != want {
			t.Errorf("InstallerApp(%q) = %q, want %q", in, got, want)
		}
	}
	if !IsInstallerName("a.MSIXBUNDLE") || IsInstallerName("a.zip") {
		t.Fatal("IsInstallerName")
	}
}

func TestNetworkSkip(t *testing.T) {
	for _, c := range []struct {
		os   env.OS
		name string
		want bool
	}{
		{env.Windows, "Packages", true}, {env.Windows, "Package Cache", true}, {env.Windows, "Microsoft", true},
		{env.Windows, "NVIDIA", false}, {env.Windows, "cache", false}, {env.Windows, "Code", false},
		{env.Darwin, "com.apple.Safari", true}, {env.Darwin, "Code", false},
		{env.Linux, "Trash", true}, {env.Linux, "keyrings", true}, {env.Linux, "org.gnome.Nautilus", true},
		{env.Linux, "nvidia", false},
	} {
		if got := IsNetworkSkipFor(c.os, c.name); got != c.want {
			t.Errorf("IsNetworkSkipFor(%s, %q) = %v", c.os, c.name, got)
		}
	}
}
