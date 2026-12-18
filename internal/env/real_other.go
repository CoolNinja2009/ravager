//go:build !windows

package env

// realFolder uses the variables only. Ravager is a Windows tool: this file keeps the build for other systems.
func realFolder(k Known, getenv func(string) string) string {
	return fallbackFolder(k, getenv)
}

// realLastAccess gives false: the setting is a setting of Windows.
func realLastAccess() bool { return false }

// realFixedDrives gives no drive on other systems.
func realFixedDrives() []string { return nil }
