//go:build windows

package apps

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Running returns the names of the program files of the processes that run now (for example
// "msedge.exe"). A name is in the list one time. It returns nil when the system gives no list.
func Running() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	seen := map[string]bool{}
	var out []string
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		n := windows.UTF16ToString(pe.ExeFile[:])
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
