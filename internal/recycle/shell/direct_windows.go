//go:build windows

package shell

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// Root gives the root of the volume of a path.
func (s *Shell) Root(path string) (string, error) { return volumeRoot(path) }

const nameChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// binName gives six random characters and the extension of the item, as Windows names an item of the bin.
func binName(path string) (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = nameChars[int(b[i])%len(nameChars)]
	}
	return string(b[:]) + filepath.Ext(path), nil
}

// MoveDirect does what Windows does for an item of the bin: a $I file with the original path, the size and the
// time, then one rename of the item to $R in the folder of the user in $Recycle.Bin. IFileOperation reads all
// files of a folder before its rename, which takes most of the time of a clean.
//
// The folder of the bin must be there: only Windows makes it, with its rights. The $I file comes first, so an end
// of the process between the two steps leaves the item at its place. A $I file without its $R does not show in
// the bin. The rename never copies and never replaces.
func (s *Shell) MoveDirect(path string, size int64) (recycle.Receipt, bool) {
	dir, err := userBin(path)
	if err != nil {
		return recycle.Receipt{}, false
	}
	fi, err := os.Lstat(env.Long(dir))
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return recycle.Receipt{}, false
	}
	if _, err := os.Lstat(env.Long(filepath.Join(dir, "desktop.ini"))); err != nil {
		return recycle.Receipt{}, false // not a bin that Windows made
	}
	rec := recycle.IRecord{Size: size, Deleted: time.Now(), Path: path}
	for range 4 {
		name, err := binName(path)
		if err != nil {
			return recycle.Receipt{}, false
		}
		info, item := filepath.Join(dir, "$I"+name), filepath.Join(dir, "$R"+name)
		if _, err := os.Lstat(env.Long(item)); err == nil {
			continue
		}
		f, err := os.OpenFile(env.Long(info), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return recycle.Receipt{}, false
		}
		_, err = f.Write(rec.Bytes())
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = recycle.RenameNoReplace(path, item)
		}
		if err != nil {
			os.Remove(env.Long(info)) // the $I file of this call, made with O_EXCL
			return recycle.Receipt{}, false
		}
		tellShell(path)
		return recycle.Receipt{BinPath: item}, true
	}
	return recycle.Receipt{}, false
}

var (
	procSHChangeNotify         = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")
	procSHUpdateRecycleBinIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("SHUpdateRecycleBinIcon")
)

// tellShell tells the open windows of File Explorer that the folder of the item changed.
func tellShell(path string) {
	const updateDir, pathW = 0x1000, 0x0005
	if p, err := windows.UTF16PtrFromString(strings.TrimSuffix(filepath.Dir(path), `\`) + `\`); err == nil {
		procSHChangeNotify.Call(updateDir, pathW, uintptr(unsafe.Pointer(p)), 0)
	}
}

// Done updates the icon of the bin after a run.
func (s *Shell) Done() { procSHUpdateRecycleBinIcon.Call() }
