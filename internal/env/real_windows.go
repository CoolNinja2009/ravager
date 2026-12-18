//go:build windows

package env

import (
	"golang.org/x/sys/windows"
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
