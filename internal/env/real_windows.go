//go:build windows

package env

import (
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

// realFolder asks Windows for a known folder. It falls back to the variables when Windows gives no answer.
func realFolder(k Known, getenv func(string) string) string {
	if id, ok := folderIDs[k]; ok {
		if p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT); err == nil && p != "" {
			return p
		}
	}
	return fallbackFolder(k, getenv)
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
func realFixedDrives() []string {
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
