package apps

import (
	"strings"

	"ravager/internal/env"
)

// The longest process name that the system keeps: Linux cuts comm at 15 bytes (TASK_COMM_LEN is 16 with the
// NUL byte), and macOS cuts p_comm at 16 bytes (MAXCOMLEN).
const (
	linuxCommMax  = 15
	darwinCommMax = 16
)

// RunningMatches tells if a process name matches a name of the key running of a rule. The case is not
// important on Windows and macOS, and it is important on Linux. When the name of the rule is longer than the
// limit of the system, it also matches a process name that is exactly its first bytes up to the limit (the
// system cut the process name). Such a wrong match can only block a clean, so it is on the safe side.
func RunningMatches(os env.OS, want, proc string) bool {
	switch os {
	case env.Linux:
		if want == proc {
			return true
		}
		return len(want) > linuxCommMax && len(proc) == linuxCommMax && want[:linuxCommMax] == proc
	case env.Darwin:
		if strings.EqualFold(want, proc) {
			return true
		}
		return len(want) > darwinCommMax && len(proc) == darwinCommMax && strings.EqualFold(want[:darwinCommMax], proc)
	}
	return strings.EqualFold(want, proc)
}

// NormProc makes a process name comparable for running_app: lower case, no spaces, no ".exe" at the end.
func NormProc(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	return strings.TrimSuffix(s, ".exe")
}

// RunningAppMatches tells if a process blocks the cache of an app (the key running_app). app is the normalised
// name of the app folder (NormProc) and proc is the raw process name. They match when the normalised names are
// equal, or when the folder name has 6 or more characters and the process name starts with it. On Linux a
// process name of exactly 15 bytes can be cut (macOS: 16 bytes): it also matches when the folder name starts
// with it. The last rule can only block more.
func RunningAppMatches(os env.OS, app, proc string) bool {
	np := NormProc(proc)
	if app == "" || np == "" {
		return false
	}
	if np == app || (len([]rune(app)) >= 6 && strings.HasPrefix(np, app)) {
		return true
	}
	max := 0
	switch os {
	case env.Linux:
		max = linuxCommMax
	case env.Darwin:
		max = darwinCommMax
	}
	return max > 0 && len(proc) == max && strings.HasPrefix(app, np)
}
