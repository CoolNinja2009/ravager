//go:build windows

package apps

import (
	"ravager/internal/env"

	"golang.org/x/sys/windows/registry"
)

var uninstallKeys = []struct {
	root registry.Key
	path string
}{
	{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
}

const packageRepo = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

// ReadSources reads the Uninstall keys and the Store package repository of the registry (read-only). A key that
// cannot be read gives nothing.
func ReadSources(env.Env) Sources {
	var s Sources
	for _, uk := range uninstallKeys {
		k, err := registry.OpenKey(uk.root, uk.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		for _, n := range names {
			sk, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			get := func(v string) string { s, _, _ := sk.GetStringValue(v); return s }
			s.Uninstall = append(s.Uninstall, Uninstall{DisplayName: get("DisplayName"), Publisher: get("Publisher"),
				InstallLocation: get("InstallLocation"), DisplayIcon: get("DisplayIcon"), UninstallString: get("UninstallString")})
			sk.Close()
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, packageRepo, registry.ENUMERATE_SUB_KEYS); err == nil {
		s.PackageKeys, _ = k.ReadSubKeyNames(-1)
		k.Close()
	}
	return s
}
