package scan

import (
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"ravager/internal/env"
)

// These tests run the decisions of the readers of macOS and Linux (stat.go) on each host.

func TestEntryOfStatKinds(t *testing.T) {
	mt := time.Unix(1_700_000_000, 5)
	at := time.Unix(1_700_100_000, 0)
	ct := time.Unix(1_700_200_000, 0)
	dir := statInfo{Mode: modeDir | 0o755, Dev: 7}
	reg := statInfo{Mode: modeReg | 0o644, Dev: 7, Ino: 42, Nlink: 3, Size: 1000, Blocks: 8, Mtime: mt, Atime: at, Ctime: ct}
	for _, c := range []struct {
		name    string
		s       statInfo
		exact   bool
		atimeOK bool
		want    Entry
	}{
		{"file fast", reg, false, false,
			Entry{Name: "file fast", Size: 1000, Alloc: 1000, Mod: mt, Created: ct, Links: 3}},
		{"file exact", reg, true, true,
			Entry{Name: "file exact", Size: 1000, Alloc: 4096, ID: 42, Mod: mt, Created: ct, Access: at, Links: 3, Exact: true}},
		{"file exact, no atime", reg, true, false,
			Entry{Name: "file exact, no atime", Size: 1000, Alloc: 4096, ID: 42, Mod: mt, Created: ct, Links: 3, Exact: true}},
		{"folder", statInfo{Mode: modeDir | 0o700, Dev: 7, Nlink: 2, Size: 4096, Blocks: 8, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "folder", Dir: true, Mod: mt, Created: ct, Links: 2, Exact: true}},
		{"link", statInfo{Mode: modeLink | 0o777, Dev: 7, Nlink: 1, Size: 12, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "link", Reparse: true, Mod: mt, Created: ct, Links: 1, Exact: true}},
		{"socket", statInfo{Mode: 0xC000 | 0o600, Dev: 7, Nlink: 1, Size: 99, Blocks: 8, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "socket", Mod: mt, Created: ct, Links: 1, Exact: true}},
		{"pipe", statInfo{Mode: 0x1000 | 0o600, Dev: 7, Nlink: 1, Mtime: mt, Ctime: ct}, false, false,
			Entry{Name: "pipe", Mod: mt, Created: ct, Links: 1}},
		{"device", statInfo{Mode: 0x2000 | 0o600, Dev: 7, Nlink: 1, Size: 5, Mtime: mt, Ctime: ct}, false, false,
			Entry{Name: "device", Mod: mt, Created: ct, Links: 1}},
		{"online-only file", statInfo{Mode: modeReg | 0o644, Dev: 7, Nlink: 1, Size: 5000, Flags: sfDataless, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "online-only file", Cloud: true, Size: 5000, Mod: mt, Created: ct, Links: 1, Exact: true}},
		{"online-only folder", statInfo{Mode: modeDir | 0o755, Dev: 7, Nlink: 2, Flags: sfDataless, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "online-only folder", Dir: true, Cloud: true, Reparse: true, Mod: mt, Created: ct, Links: 2, Exact: true}},
		{"mount point", statInfo{Mode: modeDir | 0o755, Dev: 9, Nlink: 2, Mtime: mt, Ctime: ct}, true, false,
			Entry{Name: "mount point", Dir: true, Mount: true, Mod: mt, Created: ct, Links: 2, Exact: true}},
	} {
		got := entryOfStat(c.name, c.s, dir, c.exact, c.atimeOK)
		if got != c.want {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestIsMountPoint(t *testing.T) {
	dir := statInfo{Mode: modeDir, Dev: 1, MntID: 20, HasMntID: true}
	for _, c := range []struct {
		name string
		s    statInfo
		dir  statInfo
		want bool
	}{
		{"same device", statInfo{Mode: modeDir, Dev: 1}, dir, false},
		{"other device", statInfo{Mode: modeDir, Dev: 2}, dir, true},
		{"a link is never a mount point", statInfo{Mode: modeLink, Dev: 2}, dir, false},
		{"mount root bit (a bind mount of the same device)", statInfo{Mode: modeDir, Dev: 1, MountRoot: true, MountRootKnown: true}, dir, true},
		{"mount root bit known and clear", statInfo{Mode: modeDir, Dev: 1, MountRootKnown: true, MntID: 20, HasMntID: true}, dir, false},
		{"other mount ID", statInfo{Mode: modeDir, Dev: 1, MntID: 21, HasMntID: true}, dir, true},
		{"mount ID of the folder not known", statInfo{Mode: modeDir, Dev: 1, MntID: 21, HasMntID: true}, statInfo{Mode: modeDir, Dev: 1}, false},
		{"automount point", statInfo{Mode: modeDir, Dev: 1, AutoMount: true}, dir, true},
		{"a file on another device, no mount root bit (an old kernel, macOS)", statInfo{Mode: modeReg, Dev: 3}, dir, true},
		{"a file on another device, bit known and clear (overlayfs)", statInfo{Mode: modeReg, Dev: 3, MountRootKnown: true}, dir, false},
		{"a folder on another device, bit known and clear (a Btrfs subvolume)", statInfo{Mode: modeDir, Dev: 3, MountRootKnown: true}, dir, true},
		{"a file with the mount root bit (a bind mount of a file)", statInfo{Mode: modeReg, Dev: 1, MountRootKnown: true, MountRoot: true}, dir, true},
		{"a file with another mount ID, bit known and clear", statInfo{Mode: modeReg, Dev: 1, MountRootKnown: true, MntID: 21, HasMntID: true}, dir, true},
		{"a file with the same mount ID on another device, bit known and clear", statInfo{Mode: modeReg, Dev: 3, MountRootKnown: true, MntID: 20, HasMntID: true}, dir, false},
	} {
		if got := isMountPoint(c.s, c.dir); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestCreationTime(t *testing.T) {
	b := time.Unix(1_600_000_000, 0)
	c := time.Unix(1_700_000_000, 0)
	for _, x := range []struct {
		name string
		s    statInfo
		want time.Time
	}{
		{"birth time given", statInfo{Btime: b, HasBtime: true, Ctime: c}, b},
		{"no birth time (Linux without stx_btime): the change time", statInfo{Btime: b, Ctime: c}, c},
		{"birth time 0 (macOS without a birth time): the change time", statInfo{HasBtime: false, Ctime: c}, c},
		{"birth time flag with a zero time", statInfo{HasBtime: true, Ctime: c}, c},
	} {
		if got := creationTime(x.s); !got.Equal(x.want) {
			t.Errorf("%s: got %v", x.name, got)
		}
	}
}

func TestAtimeUsableMac(t *testing.T) {
	for flags, want := range map[uint32]bool{
		0:                           false, // the default of APFS
		mntStrictAtime:              true,
		mntNoAtime:                  false,
		mntStrictAtime | mntNoAtime: false,
		mntStrictAtime | 0x1000:     true, // MNT_LOCAL does not change it
	} {
		if got := atimeUsableMac(flags); got != want {
			t.Errorf("flags %#x: got %v", flags, got)
		}
	}
}

const sampleMountInfo = `22 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
23 22 8:3 / /home rw,noatime shared:2 - ext4 /dev/sda3 rw
24 23 0:40 / /home/u/.cache rw,nosuid,nodev shared:3 - tmpfs tmpfs rw
25 22 8:4 / /mnt/data rw,relatime - xfs /dev/sdb1 rw
26 25 8:5 / /mnt/data rw,noatime - xfs /dev/sdc1 rw
27 22 8:6 / /mnt/my\040disk rw,relatime - ext4 /dev/sdd1 rw
`

func TestAtimeUsableLinux(t *testing.T) {
	mounts := env.ParseMountInfo(sampleMountInfo)
	for path, want := range map[string]bool{
		"/":                  true,  // relatime
		"/usr/lib":           true,  // the root mount
		"/home":              false, // noatime
		"/home/u/Downloads":  false, // inside /home
		"/home/u/.cache/pip": true,  // tmpfs without noatime: strictatime
		"/home/u/.cachex":    false, // not inside /home/u/.cache
		"/mnt/data/x":        false, // the second mount on /mnt/data is on top (noatime)
		"/mnt/my disk/a":     true,  // an escaped space
		"/HOME/u":            true,  // Linux is case-sensitive: this is below "/"
	} {
		if got := atimeUsableLinux(mounts, path); got != want {
			t.Errorf("%s: got %v", path, got)
		}
	}
	if atimeUsableLinux(nil, "/home") {
		t.Error("no mounts (the file could not be read) must give false")
	}
	m, ok := mountOf(mounts, "/home/u/.cache/pip")
	if !ok || m.Point != "/home/u/.cache" || m.FSType != "tmpfs" {
		t.Errorf("mountOf: %+v %v", m, ok)
	}
}

func TestParseLastUsed(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	val := func(sec, nsec uint64) []byte {
		b := make([]byte, 16)
		binary.LittleEndian.PutUint64(b, sec)
		binary.LittleEndian.PutUint64(b[8:], nsec)
		return b
	}
	if got, ok := parseLastUsed(val(1_700_000_000, 250), now); !ok || !got.Equal(time.Unix(1_700_000_000, 250)) {
		t.Errorf("valid value: %v %v", got, ok)
	}
	for name, b := range map[string][]byte{
		"empty":           nil,
		"8 bytes":         val(1_700_000_000, 0)[:8],
		"17 bytes":        append(val(1_700_000_000, 0), 0),
		"future":          val(1_800_000_001, 0),
		"zero":            val(0, 0),
		"negative":        val(^uint64(0), 0),
		"nanoseconds 1e9": val(1_700_000_000, 1_000_000_000),
	} {
		if got, ok := parseLastUsed(b, now); ok {
			t.Errorf("%s: accepted as %v", name, got)
		}
	}
}

func TestNeedsLastUsed(t *testing.T) {
	for _, c := range []struct {
		s    statInfo
		want bool
	}{
		{statInfo{Mode: modeReg}, true},
		{statInfo{Mode: modeReg, Flags: sfDataless}, false},
		{statInfo{Mode: modeDir}, false},
		{statInfo{Mode: modeLink}, false},
		{statInfo{Mode: 0xC000}, false},
	} {
		if got := needsLastUsed(c.s); got != c.want {
			t.Errorf("%+v: got %v", c.s, got)
		}
	}
}

func TestAtimeCacheDecidesOneTimeForEachDevice(t *testing.T) {
	var c atimeCache
	calls := map[uint64]int{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(dev uint64) {
			defer wg.Done()
			got := c.get(dev, func() bool {
				mu.Lock()
				calls[dev]++
				mu.Unlock()
				return dev == 1
			})
			if got != (dev == 1) {
				t.Errorf("device %d: got %v", dev, got)
			}
		}(uint64(i % 3))
	}
	wg.Wait()
	for dev, n := range calls {
		if n != 1 {
			t.Errorf("device %d: %d lookups", dev, n)
		}
	}
}

// TestWalkerDoesNotEnterAMountPoint gives the walker a fake reader with a mount point below the start folder.
// The walker writes a skipped line with the why mount, does not enter it, and does not count it as a read
// error. The measure does not count its files.
func TestWalkerDoesNotEnterAMountPoint(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	write(t, filepath.Join(root, "own.bin"), 10)
	tree := map[string][]Entry{
		root: {{Name: "own.bin", Size: 10, Alloc: 10, Exact: true},
			{Name: "mnt", Dir: true, Mount: true, Exact: true},
			{Name: "sock", Mount: true, Exact: true},
			{Name: "sub", Dir: true, Exact: true}},
		filepath.Join(root, "sub"): {{Name: "x.bin", Size: 5, Alloc: 5, Exact: true}},
		filepath.Join(root, "mnt"): {{Name: "other.bin", Size: 9000, Alloc: 9000, Exact: true}},
	}
	read := func(p string) ([]Entry, error) {
		es, ok := tree[p]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return es, nil
	}
	var mu sync.Mutex
	var skipped []string
	stats := &Stats{}
	cfg := Config{ReadDir: read, Stats: stats, OnSkip: func(p, why string, _ error) {
		mu.Lock()
		skipped = append(skipped, why+":"+filepath.Base(p))
		mu.Unlock()
	}}
	u, err := MeasureExact(context.Background(), root, cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(skipped)
	if len(skipped) != 2 || skipped[0] != "mount:mnt" || skipped[1] != "mount:sock" {
		t.Errorf("skipped: %v", skipped)
	}
	if u.Rec.Files != 2 || u.Alloc != 15 || u.Rec.Dirs != 1 {
		t.Errorf("usage: files %d alloc %d dirs %d", u.Rec.Files, u.Alloc, u.Rec.Dirs)
	}
	if stats.ReadErrors.Load() != 0 || stats.Mounts.Load() != 2 {
		t.Errorf("read errors %d, mounts %d", stats.ReadErrors.Load(), stats.Mounts.Load())
	}
	if !Expected(WhyMount) || !Expected(WhyReparse) || Expected(WhyDenied) || Expected(WhyError) {
		t.Error("Expected")
	}
}

// TestMeasureUsesTheLinksOfTheReader: a reader that gives the number of links (macOS and Linux) needs no
// FileLinks call. A file with more links than names in the tree goes to Shared.
func TestMeasureUsesTheLinksOfTheReader(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	tree := map[string][]Entry{
		root: {{Name: "a", Size: 100, Alloc: 100, ID: 5, Links: 2, Exact: true},
			{Name: "b", Size: 100, Alloc: 100, ID: 5, Links: 2, Exact: true},
			{Name: "c", Size: 30, Alloc: 30, ID: 6, Links: 3, Exact: true},
			{Name: "d", Size: 7, Alloc: 7, ID: 8, Links: 1, Exact: true}},
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	read := func(p string) ([]Entry, error) { return tree[p], nil }
	// The files do not exist, so a FileLinks call would fail and count a link error.
	u, err := MeasureExact(context.Background(), root, Config{ReadDir: read, Stats: &Stats{}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if u.Alloc != 107 || u.Shared != 30 || u.LinkErrors != 0 {
		t.Errorf("alloc %d shared %d link errors %d", u.Alloc, u.Shared, u.LinkErrors)
	}
	// Without the key links, nothing is shared: the IDs only join the names.
	u, _ = MeasureExact(context.Background(), root, Config{ReadDir: read, Stats: &Stats{}}, false)
	if u.Alloc != 137 || u.Shared != 0 {
		t.Errorf("without links: alloc %d shared %d", u.Alloc, u.Shared)
	}
}

// TestFinalPathKeys is the pure part of step 4 of the clean on macOS and Linux: the clean compares the key of
// the final path with the key of the path (env.Key, the style of the host). On macOS F_GETPATH gives the path
// with the links resolved (/private/var, not /var). env.Canonical and the layout resolve the links of the
// parents, so a canonical path has the key of its final path. A path through the link /var does not: such an
// item is kept (reparse), which is safe.
func TestFinalPathKeys(t *testing.T) {
	mac, lin := env.StyleOf(env.Darwin), env.StyleOf(env.Linux)
	for _, c := range []struct {
		st          env.Style
		path, final string
		same        bool
	}{
		{mac, "/private/var/folders/ab/T/cache", "/private/var/folders/ab/T/cache", true},
		{mac, "/private/var/folders/ab/T/Cache", "/private/var/folders/ab/T/cache", true}, // macOS: case is not important
		{mac, "/private/tmp/x/", "/private/tmp/x", true},
		{mac, "/var/folders/ab/T/cache", "/private/var/folders/ab/T/cache", false},
		{mac, "/tmp/x", "/private/tmp/x", false},
		{lin, "/home/u/.cache/pip", "/home/u/.cache/pip", true},
		{lin, "/home/u/.cache/Pip", "/home/u/.cache/pip", false}, // Linux: case is important
		{lin, "/home/u/link/pip", "/srv/data/pip", false},
	} {
		if got := c.st.Key(c.path) == c.st.Key(c.final); got != c.same {
			t.Errorf("%s: %s and %s: same key %v", c.st.OS(), c.path, c.final, got)
		}
	}
}
