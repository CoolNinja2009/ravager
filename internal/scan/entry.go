package scan

import (
	"os"
	"time"

	"ravager/internal/env"
)

// Entry is one name in a folder, with the data of the folder listing.
type Entry struct {
	Name    string
	Dir     bool
	Reparse bool      // junction, symbolic link, mount point or other reparse point
	Cloud   bool      // online-only file: it has no size on the disk
	Size    int64     // the logical size (end of file)
	Mod     time.Time // the last write time
	Err     error     // set when the data of this entry could not be read

	// Alloc is the allocated size on the disk. The fast reader does not know it and gives Size.
	Alloc int64
	// ID is the file ID on the volume. 0 means "not known": an entry with ID 0 is never joined with another.
	ID uint64
	// Access is the last access time. It is a sign of use only when the system records it (see env).
	Access time.Time
	// Created is the creation time (for a download: the time of the download).
	Created time.Time
	// Exact is true when the exact reader (phase 2) made the entry.
	Exact bool
}

func entryOf(name string, fi interface {
	Size() int64
	ModTime() time.Time
	Sys() any
}, attr uint32) Entry {
	return Entry{
		Name:    name,
		Dir:     attr&AttrDir != 0,
		Reparse: attr&AttrReparse != 0,
		Cloud:   attr&(AttrOffline|AttrRecallData|AttrRecallOpen) != 0,
		Size:    fi.Size(),
		Mod:     fi.ModTime(),
		Alloc:   fi.Size(),
		Access:  accessTime(fi),
		Created: createTime(fi),
	}
}

// ReadDir lists a folder with the fast reader (phase 1). Alloc is the same as Size and ID is 0. It returns the entries that it could read, also when it returns an error.
func ReadDir(path string) ([]Entry, error) {
	des, err := os.ReadDir(env.Long(path))
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, ierr := de.Info()
		if ierr != nil {
			out = append(out, Entry{Name: de.Name(), Err: ierr})
			continue
		}
		out = append(out, entryOf(de.Name(), fi, rawAttr(fi)))
	}
	return out, err
}

// Stat reads one entry without following a link.
func Stat(path string) (Entry, error) {
	fi, err := os.Lstat(env.Long(path))
	if err != nil {
		return Entry{}, err
	}
	return entryOf(fi.Name(), fi, rawAttr(fi)), nil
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
