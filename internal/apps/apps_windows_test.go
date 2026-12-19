//go:build windows

package apps

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
)

// This test needs the paths and the style of Windows, so it stays in a Windows file.
func TestBuildFromAllSources(t *testing.T) {
	root := t.TempDir()
	f := env.NewFake(root)
	mk := func(p string) {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk(filepath.Join(f.Folder(env.ProgramFiles), "Vendor", "Paintbox"))
	mk(filepath.Join(f.Folder(env.ProgramFilesX86), "OldThing"))
	mk(filepath.Join(f.Folder(env.LocalAppData), "Programs", "notepadplus"))
	mk(filepath.Join(f.Folder(env.LocalAppData), "Packages", "Contoso.PhotoMagic_8wekyb3d8bbwe"))
	s := Sources{
		Uninstall: []Uninstall{{DisplayName: "Sound Mixer 3", Publisher: "Acme Audio",
			InstallLocation: `C:\Tools\MixerHome\`, UninstallString: `"C:\Tools\MixerHome\unins000.exe"`}},
		PackageKeys: []string{"Fabrikam.Weather_1.2.3.0_x64__abc"},
	}
	ev := Build(s, f, []string{"Runner.exe"})
	for _, n := range []string{"Vendor", "Paintbox", "OldThing", "notepadplus", "PhotoMagic", "Contoso",
		"Weather", "Sound Mixer", "Acme", "MixerHome", "Runner", "Mixer"} {
		if _, ok := ev.Match(n); !ok {
			t.Errorf("%s is not evidence", n)
		}
	}
	if _, ok := ev.Match("Unrelated"); ok {
		t.Error("Unrelated matched")
	}
}
