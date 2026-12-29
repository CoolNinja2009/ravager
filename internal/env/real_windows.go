//go:build windows

package env

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var folderIDs = map[Known]*windows.KNOWNFOLDERID{
	Home:            windows.FOLDERID_Profile,
	Desktop:         windows.FOLDERID_Desktop,
	Documents:       windows.FOLDERID_Documents,
	Pictures:        windows.FOLDERID_Pictures,
	Music:           windows.FOLDERID_Music,
	Videos:          windows.FOLDERID_Videos,
	LocalAppData:    windows.FOLDERID_LocalAppData,
	AppData:         windows.FOLDERID_RoamingAppData,
	ProgramData:     windows.FOLDERID_ProgramData,
	ProgramFiles:    windows.FOLDERID_ProgramFiles,
	ProgramFilesX86: windows.FOLDERID_ProgramFilesX86,
	SystemRoot:      windows.FOLDERID_Windows,
	Downloads:       windows.FOLDERID_Downloads,
	LocalLow:        windows.FOLDERID_LocalAppDataLow,
}

// realLayout computes the layout of Windows. The known folders come from the system. When the system gives no
// answer, the layout falls back to the variables of the process.
func realLayout() Layout {
	getenv := func(name string) string {
		v := os.Getenv(name)
		if v == "" && name == "USERPROFILE" {
			v, _ = os.UserHomeDir()
		}
		return v
	}
	known := func(k Known) string {
		id, ok := folderIDs[k]
		if !ok {
			return ""
		}
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		if err != nil {
			return ""
		}
		return p
	}
	return LayoutFor(Windows, Inputs{Getenv: getenv, Known: known, Steam: steamFolder(), Drives: realFixedDrives(Layout{})})
}

// steamFolder reads the folder of Steam that Steam writes to the registry of the user. An empty text: no Steam.
func steamFolder() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, _ := k.GetStringValue("SteamPath")
	return p
}

// Canonical makes a path that the user types absolute and clean. On Windows it does not resolve links.
func Canonical(p string) (string, error) {
	a, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(a), nil
}

// realLastAccess reads NtfsDisableLastAccessUpdate. The low bit 0 means that the system records the last
// access time. The values 0x80000000 to 0x80000003 have the same low bit and a flag (system managed or user
// managed). A missing or other value gives false.
func realLastAccess() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\FileSystem`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("NtfsDisableLastAccessUpdate")
	if err != nil {
		return false
	}
	return LastAccessFromValue(v)
}

// realFixedDrives lists the drives with the type DRIVE_FIXED, as root folders (for example C:\).
func realFixedDrives(_ Layout) []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(p) == windows.DRIVE_FIXED {
			out = append(out, root)
		}
	}
	return out
}
