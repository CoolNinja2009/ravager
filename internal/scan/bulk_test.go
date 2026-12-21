package scan

import (
	"testing"
	"time"
)

func TestBulkDays(t *testing.T) {
	base := time.Date(2026, 10, 1, 12, 0, 0, 0, time.Local)
	day := func(n int) time.Time { return base.AddDate(0, 0, n) }
	mk := func(counts map[int]int) AccessDays {
		a := AccessDays{}
		for d, n := range counts {
			for i := 0; i < n; i++ {
				a.Add(day(d).Add(time.Duration(i) * time.Minute))
			}
		}
		return a
	}
	cases := []struct {
		name   string
		counts map[int]int
		used   int // the day of the used access; -1: none
	}{
		{"one bulk day", map[int]int{0: 50, 30: 40}, -1},                 // both days are bulk
		{"one bulk day and a use", map[int]int{0: 90, 20: 1, 30: 3}, 30}, // day 30 has 3 files: no bulk
		{"real use is newer than the bulk", map[int]int{10: 2, 25: 60}, 10},
		{"two joined days", map[int]int{0: 2, 20: 15, 21: 15, 5: 100}, 0}, // 20 and 21: 11 % each, 23 % together
		{"fewer than 10 files", map[int]int{0: 3, 9: 9}, 9},               // 9 files are 75 %, but under 10
		{"all days bulk", map[int]int{0: 30, 1: 30, 40: 40}, -1},          // three bulk days
		{"no access", map[int]int{}, -1},
	}
	for _, c := range cases {
		a := mk(c.counts)
		used, newest := a.UsedAccess(a.BulkDays())
		switch {
		case c.used < 0 && !used.IsZero():
			t.Errorf("%s: used %v, want none", c.name, used)
		case c.used >= 0 && (used.IsZero() || DayOf(used) != DayOf(day(c.used))):
			t.Errorf("%s: used %v, want day %d", c.name, used, c.used)
		}
		if len(c.counts) > 0 && newest.IsZero() {
			t.Errorf("%s: no newest", c.name)
		}
	}
}

func TestTrustedAccess(t *testing.T) {
	base := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	old := base.Add(-72 * time.Hour)
	cases := []struct {
		name                    string
		access, created, change time.Time
		counts                  bool
	}{
		{"a scanner reads a new copy", base.Add(2 * time.Second), base, base, false},
		{"the change time is the arrival", base.Add(5 * time.Minute), old, base, false},
		{"a read long after the arrival", base.Add(2 * time.Hour), old, base, true},
		{"the access time that a copy kept", old, base, base, true},
		{"no arrival time", base, time.Time{}, time.Time{}, true},
		{"no access time", time.Time{}, base, base, false},
	}
	for _, c := range cases {
		got := TrustedAccess(c.access, c.created, c.change)
		if c.counts && !got.Equal(c.access) || !c.counts && !got.IsZero() {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
