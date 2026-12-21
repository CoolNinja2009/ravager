//go:build windows

package scan

import (
	"encoding/binary"
	"errors"
	"sync"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// exactList is the exact reader. A test replaces it to make the reader fail.
var exactList = listExact

// ReadDirExact lists a folder with the exact reader (phase 2). Each entry has the allocated size, the last
// access time and the file ID, and no file is opened. When the file system does not support the call, it
// falls back to ReadDir (Alloc = Size, ID = 0, Exact = false). A folder that is a reparse point is refused
// with ErrFolderReparse and no fall back, because the fast reader would follow it. Before the fall back, the
// folder itself is checked again without following a link: when it is a reparse point, or the check fails,
// the error is returned.
func ReadDirExact(path string) ([]Entry, error) {
	es, err := exactList(path)
	if err == nil {
		return es, nil
	}
	if errors.Is(err, ErrFolderReparse) {
		return nil, err
	}
	st, serr := Stat(path)
	switch {
	case serr != nil:
		return nil, serr
	case st.Reparse:
		return nil, ErrFolderReparse
	}
	return ReadDir(path)
}

var dirBufs = sync.Pool{New: func() any { b := make([]byte, 64<<10); return &b }}

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

// Offsets in FILE_ID_BOTH_DIR_INFO.
const (
	offCreate   = 8
	offAccess   = 16
	offWrite    = 24
	offChange   = 32
	offEOF      = 40
	offAlloc    = 48
	offAttr     = 56
	offNameLen  = 60
	offFileID   = 96
	offFileName = 104
)

// listExact opens one handle on the folder and reads FILE_ID_BOTH_DIR_INFO records.
func listExact(path string) ([]Entry, error) {
	p, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY, shareAll, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	var bi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &bi); err != nil {
		return nil, err
	}
	if bi.FileAttributes&AttrReparse != 0 {
		return nil, ErrFolderReparse
	}
	if bi.FileAttributes&AttrDir == 0 {
		return nil, errors.New("not a folder")
	}
	// A file ID is a key only on a file system with hard links. On other file systems the ID can be
	// missing or not stable, so it stays 0 (never joined).
	var flags uint32
	useIDs := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0) == nil &&
		flags&windows.FILE_SUPPORTS_HARD_LINKS != 0
	bp := dirBufs.Get().(*[]byte)
	defer dirBufs.Put(bp)
	buf := *bp
	class := uint32(windows.FileIdBothDirectoryRestartInfo)
	var out []Entry
	for {
		err := windows.GetFileInformationByHandleEx(h, class, &buf[0], uint32(len(buf)))
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			break
		}
		if err != nil {
			return nil, err
		}
		class = windows.FileIdBothDirectoryInfo
		for off := 0; ; {
			rec := buf[off:]
			if len(rec) < offFileName {
				return nil, errors.New("short directory record")
			}
			next := int(binary.LittleEndian.Uint32(rec))
			nameLen := int(binary.LittleEndian.Uint32(rec[offNameLen:]))
			if offFileName+nameLen > len(rec) {
				return nil, errors.New("bad directory record")
			}
			u := make([]uint16, nameLen/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(rec[offFileName+2*i:])
			}
			name := string(utf16.Decode(u))
			if name != "." && name != ".." {
				attr := binary.LittleEndian.Uint32(rec[offAttr:])
				e := Entry{
					Name:    name,
					Dir:     attr&AttrDir != 0,
					Reparse: attr&AttrReparse != 0,
					Cloud:   attr&(AttrOffline|AttrRecallData|AttrRecallOpen) != 0,
					Size:    int64(binary.LittleEndian.Uint64(rec[offEOF:])),
					Alloc:   int64(binary.LittleEndian.Uint64(rec[offAlloc:])),
					Mod:     fileTime(binary.LittleEndian.Uint64(rec[offWrite:])),
					Access:  fileTime(binary.LittleEndian.Uint64(rec[offAccess:])),
					Created: fileTime(binary.LittleEndian.Uint64(rec[offCreate:])),
					Changed: fileTime(binary.LittleEndian.Uint64(rec[offChange:])),
					Exact:   true,
				}
				if id := binary.LittleEndian.Uint64(rec[offFileID:]); useIDs && id != ^uint64(0) {
					e.ID = id
				}
				out = append(out, e)
			}
			if next == 0 {
				break
			}
			off += next
		}
	}
	return out, nil
}

// fileTime converts a FILETIME (100 ns units since 1601) to a time. 0 gives the zero time.
func fileTime(v uint64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	ft := windows.Filetime{LowDateTime: uint32(v), HighDateTime: uint32(v >> 32)}
	return time.Unix(0, ft.Nanoseconds())
}

// FileLinks opens one file for its attributes only (it never reads the content) and gives its number of
// links and its file ID. The file is opened with all share modes and without following a reparse point.
func FileLinks(path string) (links uint32, id uint64, err error) {
	p, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return 0, 0, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, shareAll, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, 0, err
	}
	defer windows.CloseHandle(h)
	var bi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &bi); err != nil {
		return 0, 0, err
	}
	return bi.NumberOfLinks, uint64(bi.FileIndexHigh)<<32 | uint64(bi.FileIndexLow), nil
}

// quietLinkError is true for an error of one file that is expected: the file is in use, access to it is
// denied, or it was removed during the scan. Such a file counts as not shared and gives no skipped line.
func quietLinkError(err error) bool {
	switch {
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION), errors.Is(err, windows.ERROR_ACCESS_DENIED),
		errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND),
		errors.Is(err, windows.ERROR_DELETE_PENDING), errors.Is(err, windows.ERROR_LOCK_VIOLATION):
		return true
	}
	return false
}
