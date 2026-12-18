//go:build !windows

package scan

import (
	"io/fs"
	"time"
)

// rawAttr maps the mode bits to the attributes of Windows, so the code compiles and works on other systems.
func rawAttr(fi fs.FileInfo) uint32 {
	var a uint32
	if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		a |= AttrReparse
	}
	if fi.IsDir() {
		a |= AttrDir
	}
	return a
}

// accessTime is not known on other systems.
func accessTime(interface{ Sys() any }) time.Time { return time.Time{} }

// createTime is not known on other systems.
func createTime(interface{ Sys() any }) time.Time { return time.Time{} }
