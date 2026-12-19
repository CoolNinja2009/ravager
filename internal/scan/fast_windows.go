//go:build windows

package scan

import (
	"os"
	"time"

	"ravager/internal/env"
)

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
