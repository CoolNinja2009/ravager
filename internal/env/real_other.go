//go:build !windows

package env

// realFolder uses the variables only. Ravager is a Windows tool: this file keeps the build for other systems.
func realFolder(k Known, getenv func(string) string) string {
	return fallbackFolder(k, getenv)
}
