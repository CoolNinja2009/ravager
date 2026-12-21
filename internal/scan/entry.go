package scan

import (
	"time"

	"ravager/internal/env"
)

// Entry is one name in a folder, with the data of the folder listing.
type Entry struct {
	Name    string
	Dir     bool
	Reparse bool      // junction, symbolic link, mount point of Windows or other reparse point
	Cloud   bool      // online-only file: it has no size on the disk
	Size    int64     // the logical size (end of file)
	Mod     time.Time // the last write time
	Err     error     // set when the data of this entry could not be read

	// Alloc is the allocated size on the disk. The fast reader does not know it and gives Size.
	Alloc int64
	// ID is the file ID on the volume. 0 means "not known": an entry with ID 0 is never joined with another.
	ID uint64
	// Access is the last access time. It is a sign of use only when the system records it (see env). On macOS
	// and Linux the exact reader gives the zero time when the access time of the volume is not a sign of use.
	Access time.Time
	// Created is the creation time (for a download: the time of the download).
	Created time.Time
	// Changed is the time of the last change of the file entry, with its data or its times (the change time of
	// NTFS). It is the zero time when the reader does not give it. A copy or a change of times sets it, but a
	// read of the file does not.
	Changed time.Time
	// Exact is true when the exact reader (phase 2) made the entry.
	Exact bool
	// Mount is true when the entry is the root of another file system (macOS and Linux). The walker does not
	// enter it. On Windows it is always false: a volume mount point of Windows is a reparse point.
	Mount bool
	// Links is the number of hard links from the listing. 0 means "not known". The readers of Windows do not
	// get the number from the listing (FindFirstFile and FILE_ID_BOTH_DIR_INFO do not have it), so it is 0
	// there, and the measure opens the file for it (FileLinks).
	Links uint32
}

// ReparseInChain tells which part of the path (from the volume root down to the path) is a reparse point.
// It returns an empty string when no part is. A part that does not exist ends the check.
func ReparseInChain(path string) string {
	st := env.HostStyle()
	p := env.Short(path)
	parts := st.Segments(p)
	cur := st.Volume(p) + st.Sep()
	for _, s := range parts {
		cur = env.Join(cur, s)
		e, err := Stat(cur)
		if err != nil {
			return ""
		}
		if e.Reparse {
			return cur
		}
	}
	return ""
}
