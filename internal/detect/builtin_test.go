package detect

import "testing"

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
