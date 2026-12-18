package scan

import "time"

// A bulk reader (an antivirus scan, an indexer, a file manager that makes thumbnails) reads many files on one
// day and sets their last access time. That is not a use by a person. These functions find such days.

// Limits of a bulk day: at least BulkMinFiles files and at least BulkMinShare of the files of the tree.
const (
	BulkMinFiles = 10
	BulkMinShare = 0.20
)

// DayAccess counts the files whose last access time is on one day, with the newest access time of that day.
type DayAccess struct {
	Files  int64
	Newest time.Time
}

// AccessDays maps a day number (local calendar days since 1970) to the files accessed on that day.
type AccessDays map[int64]DayAccess

// DayOf gives the local calendar day number of a time.
func DayOf(t time.Time) int64 {
	y, m, d := t.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// Add counts one access time. A zero time is not counted.
func (a AccessDays) Add(t time.Time) {
	if t.IsZero() {
		return
	}
	k := DayOf(t)
	v := a[k]
	v.Files++
	if t.After(v.Newest) {
		v.Newest = t
	}
	a[k] = v
}

// Merge adds the counts of o.
func (a AccessDays) Merge(o AccessDays) {
	for k, w := range o {
		v := a[k]
		v.Files += w.Files
		if w.Newest.After(v.Newest) {
			v.Newest = w.Newest
		}
		a[k] = v
	}
}

// Total gives the number of counted files.
func (a AccessDays) Total() int64 {
	var n int64
	for _, v := range a {
		n += v.Files
	}
	return n
}

// BulkDays gives the bulk days of a tree. A day is a bulk day when it has at least BulkMinFiles files and at
// least BulkMinShare of the files. Two days that follow each other are also bulk days when each has at least
// BulkMinFiles files and the two together reach the share (a scan can cross midnight).
func (a AccessDays) BulkDays() map[int64]bool {
	total := a.Total()
	out := map[int64]bool{}
	if total == 0 {
		return out
	}
	big := func(n int64) bool { return n >= BulkMinFiles && float64(n) >= BulkMinShare*float64(total) }
	for k, v := range a {
		if big(v.Files) {
			out[k] = true
		}
		if w, ok := a[k+1]; ok && v.Files >= BulkMinFiles && w.Files >= BulkMinFiles && big(v.Files+w.Files) {
			out[k], out[k+1] = true, true
		}
	}
	return out
}

// UsedAccess gives the newest access time that is not on a bulk day, and the newest access time of all days.
// used is zero when all days are bulk days.
func (a AccessDays) UsedAccess(bulk map[int64]bool) (used, newest time.Time) {
	for k, v := range a {
		if v.Newest.After(newest) {
			newest = v.Newest
		}
		if !bulk[k] && v.Newest.After(used) {
			used = v.Newest
		}
	}
	return used, newest
}
