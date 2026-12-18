package env

import "os"

// fallbackFolder finds a known folder from the variables of the process.
func fallbackFolder(k Known, getenv func(string) string) string {
	home := getenv("USERPROFILE")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	switch k {
	case Home:
		return home
	case Desktop, Documents, Pictures, Music, Videos:
		names := map[Known]string{Desktop: "Desktop", Documents: "Documents", Pictures: "Pictures",
			Music: "Music", Videos: "Videos"}
		return joinNonEmpty(home, names[k])
	case Downloads:
		return joinNonEmpty(home, "Downloads")
	case LocalLow:
		return joinNonEmpty(home, `AppData\LocalLow`)
	case LocalAppData:
		return getenv("LOCALAPPDATA")
	case AppData:
		return getenv("APPDATA")
	case ProgramData:
		return getenv("PROGRAMDATA")
	case ProgramFiles:
		return getenv("PROGRAMFILES")
	case ProgramFilesX86:
		return getenv("PROGRAMFILES(X86)")
	case SystemRoot:
		return getenv("SYSTEMROOT")
	}
	return ""
}

func joinNonEmpty(base, name string) string {
	if base == "" {
		return ""
	}
	return base + `\` + name
}
