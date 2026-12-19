package trash

import (
	"errors"
	"io/fs"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

const item = "/r/home/u/.cache/thumbnails"

func why(err error) string {
	if err == nil {
		return ""
	}
	return recycle.WhyOf(err)
}

// TestLinuxHomeTrash: the home trash is made when it is missing (Trash, files, info), the .trashinfo file is
// made, written, synced and closed before the one rename, and the check after the move finds the item.
func TestLinuxHomeTrash(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	st, _ := f.Lstat(item)
	r, err := tr.Move(item)
	if err != nil {
		t.Fatal(err)
	}
	home := "/r/home/u/.local/share/Trash"
	if r.BinPath != home+"/files/thumbnails" {
		t.Fatalf("bin path %s", r.BinPath)
	}
	info := home + "/info/thumbnails.trashinfo"
	want := []string{
		"mkdir " + home, "mkdir " + home + "/files", "mkdir " + home + "/info",
		"create " + info, "write " + info, "sync " + info, "close " + info,
		"rename " + item + " " + home + "/files/thumbnails",
	}
	if !reflect.DeepEqual(f.log, want) {
		t.Fatalf("the steps:\n%s\nwant:\n%s", strings.Join(f.log, "\n"), strings.Join(want, "\n"))
	}
	for _, d := range []string{home, home + "/files", home + "/info"} {
		if s, _ := f.Lstat(d); s.Mode&0o777 != 0o700 {
			t.Errorf("%s has the mode %o", d, s.Mode&0o777)
		}
	}
	got := string(f.e[info].data)
	if got != "[Trash Info]\nPath=/r/home/u/.cache/thumbnails\nDeletionDate=2026-12-19T14:30:05\n" {
		t.Fatalf("info file:\n%s", got)
	}
	moved, _ := f.Lstat(r.BinPath)
	if moved.Ino != st.Ino {
		t.Fatal("another inode in the Trash")
	}
	if _, ok := f.e[item+"/a.png"]; ok {
		t.Fatal("a file stayed")
	}
	if _, ok := f.e[r.BinPath+"/a.png"]; !ok {
		t.Fatal("the content did not move")
	}
	ok, err := tr.Record(item, r, time.Time{})
	if !ok || err != nil {
		t.Fatalf("record: %v %v", ok, err)
	}
	// Another path has no record.
	if ok, err := tr.Record("/r/home/u/other", r, time.Time{}); ok || err != nil {
		t.Fatalf("record of another path: %v %v", ok, err)
	}
	f.checkSafe()
}

// TestLinuxFreeName: a name that is taken in files or in info is not used. The names are name, name.2, name.3.
func TestLinuxFreeName(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	home := "/r/home/u/.local/share/Trash"
	f.dir(home+"/files", 1, testUID)
	f.dir(home+"/info", 1, testUID)
	f.file(home+"/files/thumbnails", 1, testUID, "old item without info")
	f.file(home+"/info/thumbnails.2.trashinfo", 1, testUID, "old info without item")
	before := f.e[home+"/files/thumbnails"].st
	r, err := tr.Move(item)
	if err != nil {
		t.Fatal(err)
	}
	if r.BinPath != home+"/files/thumbnails.3" {
		t.Fatalf("bin path %s", r.BinPath)
	}
	if f.e[home+"/files/thumbnails"].st != before || string(f.e[home+"/info/thumbnails.2.trashinfo"].data) != "old info without item" {
		t.Fatal("an old entry of the Trash changed")
	}
	if ok, err := tr.Record(item, r, time.Time{}); !ok || err != nil {
		t.Fatalf("record: %v %v", ok, err)
	}
	f.checkSafe()
}

// TestLinuxNoFreeName: after maxTries names the item stays, and nothing is renamed.
func TestLinuxNoFreeName(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	home := "/r/home/u/.local/share/Trash"
	f.dir(home+"/files", 1, testUID)
	f.dir(home+"/info", 1, testUID)
	// Each name of files exists.
	for i := 1; i <= maxTries; i++ {
		n := "thumbnails"
		if i > 1 {
			n += "." + strconv.Itoa(i)
		}
		f.file(home+"/files/"+n, 1, testUID, "")
	}
	before := f.snapshot()
	_, err := tr.Move(item)
	if why(err) != recycle.WhyMoveFailed || recycle.IsFatal(err) || !strings.Contains(err.Error(), "no free name") {
		t.Fatalf("%v", err)
	}
	if !reflect.DeepEqual(before, f.snapshot()) {
		t.Fatal("the fake changed")
	}
}

// TestLinuxFailures: each failure keeps the item where it is. When the rename fails, the info file that the
// move made is removed. No failure removes or replaces another entry.
func TestLinuxFailures(t *testing.T) {
	home := "/r/home/u/.local/share/Trash"
	info := home + "/info/thumbnails.trashinfo"
	cases := []struct {
		name    string
		spoil   func(f *fakeFS)
		why     string
		text    string
		removed bool // the info file was made and then removed
	}{
		{"the rename fails", func(f *fakeFS) { f.renameErr = errors.New("permission denied") }, recycle.WhyMoveFailed, "permission denied", true},
		{"EXDEV", func(f *fakeFS) { f.renameErr = errXDev }, recycle.WhyMoveFailed, "EXDEV", true},
		{"the file system has no flag for the rename", func(f *fakeFS) {
			f.renameErr = errors.New("the file system cannot rename without a replace, so the item stays")
		}, recycle.WhyMoveFailed, "the item stays", true},
		{"the info file cannot be made", func(f *fakeFS) { f.createErr[info] = errors.New("read-only file system") }, recycle.WhyMoveFailed, "info file", false},
		{"the info file cannot be written", func(f *fakeFS) { f.writeErr = errors.New("no space") }, recycle.WhyMoveFailed, "no space", true},
		{"the info file cannot be synced", func(f *fakeFS) { f.syncErr = errors.New("I/O error") }, recycle.WhyMoveFailed, "I/O error", true},
		{"the trash folder cannot be made", func(f *fakeFS) { f.mkdirErr[home] = errors.New("read-only file system") }, recycle.WhyNoBin, "cannot make", false},
		{"the trash folder is a link", func(f *fakeFS) { f.link(home, 1, testUID) }, recycle.WhyNoBin, "is a link", false},
		{"files is a link", func(f *fakeFS) {
			f.dir(home, 1, testUID)
			f.link(home+"/files", 1, testUID)
		}, recycle.WhyNoBin, "is a link", false},
		{"info is a file", func(f *fakeFS) {
			f.dir(home+"/files", 1, testUID)
			f.file(home+"/info", 1, testUID, "x")
		}, recycle.WhyNoBin, "not a folder", false},
		{"the trash folder belongs to another user", func(f *fakeFS) { f.dir(home, 1, 0) }, recycle.WhyNoBin, "belongs to the user 0", false},
		{"files belongs to another user", func(f *fakeFS) {
			f.dir(home, 1, testUID)
			f.dir(home+"/files", 1, 1001)
		}, recycle.WhyNoBin, "belongs to the user 1001", false},
		{"the data folder is missing", func(f *fakeFS) { delete(f.e, "/r/home/u/.local/share") }, recycle.WhyNoBin, "data folder", false},
		{"the item is a link", func(f *fakeFS) {
			for p := range f.e {
				if strings.HasPrefix(p, item) {
					delete(f.e, p)
				}
			}
			f.link(item, 1, testUID)
		}, recycle.WhyReparse, "link", false},
		{"the item is a mount point", func(f *fakeFS) { f.e[item].st.Dev = 7 }, recycle.WhyMount, "another file system", false},
		{"a network file system", func(f *fakeFS) {
			f.mounts["/r/home"] = MountInfo{Point: "/r/home", Local: false, Type: "nfs4"}
		}, recycle.WhyNotFixed, "nfs4", false},
		{"the name in files cannot be read", func(f *fakeFS) { f.lstatErr[home+"/files/thumbnails"] = fs.ErrPermission }, recycle.WhyNoBin, "cannot read", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, tr, _ := linuxSetup(t)
			c.spoil(f)
			itemBefore := f.e[item]
			_, err := tr.Move(item)
			if why(err) != c.why || recycle.IsFatal(err) || !strings.Contains(err.Error(), c.text) {
				t.Fatalf("%v, want %s with %q", err, c.why, c.text)
			}
			if f.e[item] != itemBefore {
				t.Fatal("the item moved")
			}
			for _, l := range f.log {
				if strings.HasPrefix(l, "rename") {
					t.Fatalf("a rename: %s", l)
				}
			}
			if _, ok := f.e[info]; ok && c.why != recycle.WhyNoBin {
				t.Fatal("the info file stayed")
			}
			if got := len(f.removed) == 1 && f.removed[0] == info; got != c.removed {
				t.Fatalf("removed %v", f.removed)
			}
			f.checkSafe()
		})
	}
}

// TestLinuxRemoveOfInfoFails: the rename fails and the info file cannot be removed. The item stays, and the
// error names the info file.
func TestLinuxRemoveOfInfoFails(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	f.renameErr = errXDev
	f.removeErr = errors.New("read-only file system")
	_, err := tr.Move(item)
	if why(err) != recycle.WhyMoveFailed || recycle.IsFatal(err) || !strings.Contains(err.Error(), "thumbnails.trashinfo cannot be removed") {
		t.Fatalf("%v", err)
	}
	if _, ok := f.e[item]; !ok {
		t.Fatal("the item moved")
	}
}

// TestLinuxAfterCheck: the check after the move fails when the entry in the Trash has another inode, when it
// is gone, when the original path exists again, and when the info file does not name the original path. Each
// failure is fatal and names the path in the Trash.
func TestLinuxAfterCheck(t *testing.T) {
	cases := []struct {
		name  string
		spoil func(f *fakeFS, binPath, info string)
		text  string
	}{
		{"another inode", func(f *fakeFS, b, _ string) { f.e[b].st.Ino = 9999 }, "is not the item"},
		{"another device", func(f *fakeFS, b, _ string) { f.e[b].st.Dev = 2 }, "is not the item"},
		{"the entry is gone", func(f *fakeFS, b, _ string) { delete(f.e, b) }, "cannot read"},
		{"the original path exists", func(f *fakeFS, _, _ string) { f.dir(item, 1, testUID) }, "still exists"},
		{"the info file changed", func(f *fakeFS, _, i string) {
			f.e[i].data = []byte("[Trash Info]\nPath=/somewhere/else\nDeletionDate=2026-12-19T14:30:05\n")
		}, "does not name the original path"},
		{"the info file is gone", func(f *fakeFS, _, i string) { delete(f.e, i) }, "cannot read the info file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, tr, _ := linuxSetup(t)
			r, err := tr.Move(item)
			if err != nil {
				t.Fatal(err)
			}
			c.spoil(f, r.BinPath, "/r/home/u/.local/share/Trash/info/thumbnails.trashinfo")
			ok, err := tr.Record(item, r, time.Time{})
			if ok || !recycle.IsFatal(err) || why(err) != recycle.WhyAfterCheck || !strings.Contains(err.Error(), c.text) ||
				!strings.Contains(err.Error(), r.BinPath) {
				t.Fatalf("%v %v", ok, err)
			}
			f.checkSafe()
		})
	}
}

// otherFS gives a fake Linux with a second file system (device 2) at /mnt/data and an item there.
func otherFS(t *testing.T) (*fakeFS, *Trash) {
	f, tr, _ := linuxSetup(t)
	f.dir("/mnt/data", 2, 0)
	f.mounts["/mnt/data"] = MountInfo{Point: "/mnt/data", Local: true, Type: "ext4"}
	f.dir("/mnt/data/proj/node_modules", 2, testUID)
	f.file("/mnt/data/proj/node_modules/x.js", 2, testUID, "x")
	return f, tr
}

const otherItem = "/mnt/data/proj/node_modules"

// TestLinuxTopdirTrash: an item on another file system goes to $topdir/.Trash/$uid when $topdir/.Trash is a
// sticky folder, else to $topdir/.Trash-$uid. Path is relative to $topdir. Never to the home trash.
func TestLinuxTopdirTrash(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fakeFS)
		dir   string
	}{
		{"no .Trash", func(f *fakeFS) {}, "/mnt/data/.Trash-1000"},
		{".Trash with the sticky bit", func(f *fakeFS) {
			f.dir("/mnt/data/.Trash", 2, 0)
			f.e["/mnt/data/.Trash"].st.Mode |= modeSticky | 0o777
		}, "/mnt/data/.Trash/1000"},
		{".Trash without the sticky bit", func(f *fakeFS) { f.dir("/mnt/data/.Trash", 2, 0) }, "/mnt/data/.Trash-1000"},
		{".Trash is a link", func(f *fakeFS) {
			f.link("/mnt/data/.Trash", 2, 0)
			f.e["/mnt/data/.Trash"].st.Mode |= modeSticky
		}, "/mnt/data/.Trash-1000"},
		{".Trash/1000 belongs to another user", func(f *fakeFS) {
			f.dir("/mnt/data/.Trash", 2, 0)
			f.e["/mnt/data/.Trash"].st.Mode |= modeSticky
			f.dir("/mnt/data/.Trash/1000", 2, 1001)
		}, "/mnt/data/.Trash-1000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, tr := otherFS(t)
			c.setup(f)
			v, err := tr.Volume(otherItem)
			if err != nil || !v.Fixed || v.NoBin || !v.NoLimit || v.Source != c.dir {
				t.Fatalf("volume %+v %v", v, err)
			}
			if len(f.log) != 0 {
				t.Fatalf("Volume changed the fake: %v", f.log)
			}
			r, err := tr.Move(otherItem)
			if err != nil {
				t.Fatal(err)
			}
			if r.BinPath != c.dir+"/files/node_modules" {
				t.Fatalf("bin path %s", r.BinPath)
			}
			info := c.dir + "/info/node_modules.trashinfo"
			if v, ok := ParseInfoPath(f.e[info].data); !ok || v != "proj/node_modules" {
				t.Fatalf("path %q", v)
			}
			if ok, err := tr.Record(otherItem, r, time.Time{}); !ok || err != nil {
				t.Fatalf("record %v %v", ok, err)
			}
			for _, l := range f.log {
				if strings.Contains(l, "/r/home") {
					t.Fatalf("the home trash was used: %s", l)
				}
			}
			f.checkSafe()
		})
	}
}

// TestLinuxNoTopdirTrash: no trash folder is possible on the other file system. The item stays
// (no_recycle_bin), and the home trash is not used.
func TestLinuxNoTopdirTrash(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fakeFS)
		text  string
	}{
		{"the folder cannot be made", func(f *fakeFS) { f.mkdirErr["/mnt/data/.Trash-1000"] = fs.ErrPermission }, "cannot make"},
		{".Trash-1000 is a link", func(f *fakeFS) { f.link("/mnt/data/.Trash-1000", 2, testUID) }, "is a link"},
		{"the mount point has another device", func(f *fakeFS) { f.e["/mnt/data"].st.Dev = 3 }, "is not the file system"},
		{"the mount table does not hold the item", func(f *fakeFS) {
			f.mounts["/mnt/data"] = MountInfo{Point: "/srv", Local: true, Type: "ext4"}
		}, "does not hold"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, tr := otherFS(t)
			c.setup(f)
			_, err := tr.Move(otherItem)
			if why(err) != recycle.WhyNoBin || recycle.IsFatal(err) || !strings.Contains(err.Error(), c.text) {
				t.Fatalf("%v", err)
			}
			if _, ok := f.e[otherItem]; !ok {
				t.Fatal("the item moved")
			}
			for _, l := range f.log {
				if strings.HasPrefix(l, "rename") || strings.Contains(l, "/r/home") {
					t.Fatalf("a change: %s", l)
				}
			}
		})
	}
}

// TestVolumeLinux: the barriers before the move. Volume only reads.
func TestVolumeLinux(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	v, err := tr.Volume(item)
	if err != nil || !v.Fixed || v.NoBin || !v.NoLimit || v.Source != "/r/home/u/.local/share/Trash" {
		t.Fatalf("%+v %v", v, err)
	}
	if len(f.log) != 0 {
		t.Fatalf("Volume changed the fake: %v", f.log)
	}
	if tr.PathLimit(item) != 0 || tr.Hold() {
		t.Fatal("PathLimit or Hold")
	}
	// No trash folder: NoBin with the reason.
	f.link("/r/home/u/.local/share/Trash", 1, testUID)
	v, err = tr.Volume(item)
	if err != nil || !v.Fixed || !v.NoBin || !strings.Contains(v.Source, "is a link") {
		t.Fatalf("%+v %v", v, err)
	}
	// Through the mover: no_recycle_bin, not fatal.
	if _, err := recycle.New(tr).Check(item, 1<<50); why(err) != recycle.WhyNoBin || recycle.IsFatal(err) {
		t.Fatalf("check: %v", err)
	}
	// A network file system: not fixed.
	f, tr, _ = linuxSetup(t)
	f.mounts["/r"] = MountInfo{Point: "/r", Local: false, Type: "cifs"}
	if _, err := recycle.New(tr).Check(item, 1); why(err) != recycle.WhyNotFixed || !strings.Contains(err.Error(), "cifs") {
		t.Fatalf("check: %v", err)
	}
	// A link and a mount point: the same why codes as the engine.
	f, tr, _ = linuxSetup(t)
	f.e[item].st.Dev = 5
	if _, err := recycle.New(tr).Check(item, 1); why(err) != recycle.WhyMount {
		t.Fatalf("check of a mount point: %v", err)
	}
	f.e[item].st = Stat{Dev: 1, Ino: 5, Uid: testUID, Mode: modeLink}
	if _, err := recycle.New(tr).Check(item, 1); why(err) != recycle.WhyReparse {
		t.Fatalf("check of a link: %v", err)
	}
	// A large item: no size barrier.
	f, tr, _ = linuxSetup(t)
	if out, err := recycle.New(tr).Check(item, 1<<60); err != nil || out.Folded != 0 {
		t.Fatalf("check: %+v %v", out, err)
	}
	if len(f.log) != 0 {
		t.Fatalf("Check changed the fake: %v", f.log)
	}
}

// TestItemHoldsOrIsInTheTrash: an item that holds the trash folder, or is in it, stays.
func TestItemHoldsOrIsInTheTrash(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	f.dir("/r/home/u/.local/share/Trash/files/old", 1, testUID)
	f.dir("/r/home/u/.local/share/Trash/info", 1, testUID)
	for _, p := range []string{"/r/home/u/.local/share", "/r/home/u/.local/share/Trash/files/old"} {
		if _, err := tr.Move(p); why(err) != recycle.WhyNoBin {
			t.Errorf("%s: %v", p, err)
		}
	}
	for _, l := range f.log {
		if strings.HasPrefix(l, "rename") {
			t.Fatalf("a rename: %s", l)
		}
	}
}

// TestDarwinHomeTrash: ~/.Trash takes the item. A name that exists gets a number before the extension.
func TestDarwinHomeTrash(t *testing.T) {
	f, tr, _ := darwinSetup(t)
	f.file("/r/Users/u/.Trash/setup.dmg", 1, testUID, "old")
	f.file("/r/Users/u/.Trash/setup 2.dmg", 1, testUID, "old")
	p := "/r/Users/u/Downloads/setup.dmg"
	st, _ := f.Lstat(p)
	r, err := tr.Move(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.BinPath != "/r/Users/u/.Trash/setup 3.dmg" {
		t.Fatalf("bin path %s", r.BinPath)
	}
	if f.e[r.BinPath].st.Ino != st.Ino || string(f.e["/r/Users/u/.Trash/setup.dmg"].data) != "old" {
		t.Fatal("wrong entry")
	}
	want := []string{"rename " + p + " /r/Users/u/.Trash/setup 3.dmg"}
	if !reflect.DeepEqual(f.log, want) {
		t.Fatalf("steps %v", f.log)
	}
	if len(f.created) != 0 {
		t.Fatal("macOS has no info file")
	}
	if ok, err := tr.Record(p, r, time.Time{}); !ok || err != nil {
		t.Fatalf("record %v %v", ok, err)
	}
	// After-check: another inode is fatal and names the path in the Trash.
	f.e[r.BinPath].st.Ino = 1
	if ok, err := tr.Record(p, r, time.Time{}); ok || !recycle.IsFatal(err) || !strings.Contains(err.Error(), r.BinPath) {
		t.Fatalf("record %v %v", ok, err)
	}
	// A folder.
	r, err = tr.Move("/r/Users/u/Library/Caches/com.x")
	if err != nil || r.BinPath != "/r/Users/u/.Trash/com.x" {
		t.Fatalf("%+v %v", r, err)
	}
}

// TestDarwinPrivacy: macOS refuses the read of a name in the Trash (no Full Disk Access). Nothing moves, and
// the error tells the user what to do.
func TestDarwinPrivacy(t *testing.T) {
	for _, perm := range []error{fs.ErrPermission} {
		f, tr, _ := darwinSetup(t)
		p := "/r/Users/u/Downloads/setup.dmg"
		f.lstatErr["/r/Users/u/.Trash/setup.dmg"] = perm
		v, err := tr.Volume(p)
		if err != nil || !v.NoBin || !strings.Contains(v.Source, "Full Disk Access") {
			t.Fatalf("volume %+v %v", v, err)
		}
		_, err = tr.Move(p)
		if why(err) != recycle.WhyNoBin || recycle.IsFatal(err) || !strings.Contains(err.Error(), "Full Disk Access") {
			t.Fatalf("%v", err)
		}
		if len(f.log) != 0 {
			t.Fatalf("a change: %v", f.log)
		}
		// The refusal comes for the second name only (the first name exists).
		f, tr, _ = darwinSetup(t)
		f.file("/r/Users/u/.Trash/setup.dmg", 1, testUID, "old")
		f.lstatErr["/r/Users/u/.Trash/setup 2.dmg"] = perm
		if _, err := tr.Move(p); why(err) != recycle.WhyNoBin || !strings.Contains(err.Error(), "Full Disk Access") {
			t.Fatalf("%v", err)
		}
		if len(f.log) != 0 {
			t.Fatalf("a change: %v", f.log)
		}
	}
}

// TestDarwinTrashFolders: ~/.Trash is never made; <volume>/.Trashes/<uid> is used only when .Trashes exists,
// and only <uid> is made.
func TestDarwinTrashFolders(t *testing.T) {
	p := "/r/Users/u/Downloads/setup.dmg"
	f, tr, _ := darwinSetup(t)
	delete(f.e, "/r/Users/u/.Trash")
	if _, err := tr.Move(p); why(err) != recycle.WhyNoBin || !strings.Contains(err.Error(), "does not make it") {
		t.Fatalf("%v", err)
	}
	if len(f.log) != 0 {
		t.Fatalf("a change: %v", f.log)
	}
	// ~/.Trash is a link or belongs to another user.
	f, tr, _ = darwinSetup(t)
	f.link("/r/Users/u/.Trash", 1, testUID)
	if _, err := tr.Move(p); why(err) != recycle.WhyNoBin {
		t.Fatalf("link: %v", err)
	}
	f, tr, _ = darwinSetup(t)
	f.e["/r/Users/u/.Trash"].st.Uid = 0
	if _, err := tr.Move(p); why(err) != recycle.WhyNoBin {
		t.Fatalf("owner: %v", err)
	}
	// Another volume without .Trashes.
	f, tr, _ = darwinSetup(t)
	f.dir("/Volumes/USB", 2, testUID)
	f.mounts["/Volumes/USB"] = MountInfo{Point: "/Volumes/USB", Local: true, Type: "apfs"}
	f.dir("/Volumes/USB/cache", 2, testUID)
	if _, err := tr.Move("/Volumes/USB/cache"); why(err) != recycle.WhyNoBin || !strings.Contains(err.Error(), ".Trashes does not exist") {
		t.Fatalf("%v", err)
	}
	if len(f.log) != 0 {
		t.Fatalf("a change: %v", f.log)
	}
	// With .Trashes: .Trashes/1000 is made, and the item goes there.
	f.dir("/Volumes/USB/.Trashes", 2, 0)
	r, err := tr.Move("/Volumes/USB/cache")
	if err != nil || r.BinPath != "/Volumes/USB/.Trashes/1000/cache" {
		t.Fatalf("%+v %v", r, err)
	}
	want := []string{"mkdir /Volumes/USB/.Trashes/1000", "rename /Volumes/USB/cache /Volumes/USB/.Trashes/1000/cache"}
	if !reflect.DeepEqual(f.log, want) {
		t.Fatalf("steps %v", f.log)
	}
	if ok, err := tr.Record("/Volumes/USB/cache", r, time.Time{}); !ok || err != nil {
		t.Fatalf("record %v %v", ok, err)
	}
	// A network volume: not fixed.
	f, tr, _ = darwinSetup(t)
	f.mounts["/r/Users"] = MountInfo{Point: "/r/Users", Local: false, Type: "smbfs"}
	if _, err := tr.Move(p); why(err) != recycle.WhyNotFixed {
		t.Fatalf("%v", err)
	}
}

// TestTrashRefusesWindows: the Trash does not work for a Windows environment.
func TestTrashRefusesWindows(t *testing.T) {
	tr := newTrash(newFakeFS(t), env.NewFakeOS(env.Windows, `C:\r`), testUID)
	if _, err := tr.Move(`C:\r\x`); why(err) != recycle.WhyNoBin {
		t.Fatalf("%v", err)
	}
	if _, err := tr.Volume(`C:\r\x`); err == nil {
		t.Fatal("volume")
	}
}

func TestEncodePath(t *testing.T) {
	cases := map[string]string{
		"/home/u/a b/c%d":      "/home/u/a%20b/c%25d",
		"proj/node_modules":    "proj/node_modules",
		"/x/Grüße/#?&=+;":      "/x/Gr%C3%BC%C3%9Fe/%23%3F%26%3D%2B%3B",
		"/a/~user/.cache-v1_2": "/a/~user/.cache-v1_2",
		"/a/\n\\":              "/a/%0A%5C",
	}
	for in, want := range cases {
		if got := EncodePath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestInfoText(t *testing.T) {
	loc := time.FixedZone("X", 2*3600)
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, loc)
	got := InfoText("/a%20b", when)
	want := "[Trash Info]\nPath=/a%20b\nDeletionDate=" + when.In(time.Local).Format("2006-01-02T15:04:05") + "\n"
	if got != want {
		t.Fatalf("%q", got)
	}
	if v, ok := ParseInfoPath([]byte(got)); !ok || v != "/a%20b" {
		t.Fatalf("parse %q %v", v, ok)
	}
	// The first Path wins, other lines are ignored, CRLF is accepted.
	if v, ok := ParseInfoPath([]byte("[Trash Info]\r\nX=1\r\nPath=a\r\nPath=b\r\n")); !ok || v != "a" {
		t.Fatalf("parse %q %v", v, ok)
	}
	for _, bad := range []string{"", "Path=a\n", "[Trash]\nPath=a\n", "[Trash Info]\nDeletionDate=x\n"} {
		if _, ok := ParseInfoPath([]byte(bad)); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestDarwinName(t *testing.T) {
	cases := []struct {
		base string
		i    int
		want string
	}{
		{"setup.dmg", 1, "setup.dmg"},
		{"setup.dmg", 2, "setup 2.dmg"},
		{"a.tar.gz", 3, "a.tar 3.gz"},
		{"cache", 2, "cache 2"},
		{".npm", 2, ".npm 2"},
		{".config.old", 2, ".config 2.old"},
	}
	for _, c := range cases {
		if got := DarwinName(c.base, c.i); got != c.want {
			t.Errorf("%s %d: %q, want %q", c.base, c.i, got, c.want)
		}
	}
}

func TestMountFor(t *testing.T) {
	ms := env.ParseMountInfo(strings.Join([]string{
		"22 1 8:1 / / rw,relatime - ext4 /dev/sda1 rw",
		"30 22 8:2 / /home rw,relatime - ext4 /dev/sda2 rw",
		"31 22 0:40 / /mnt/nas rw - nfs4 nas:/x rw",
		"32 30 8:3 / /home rw,relatime - xfs /dev/sda3 rw",
		"33 22 8:4 / /home2 rw - ext4 /dev/sda4 rw",
	}, "\n"))
	cases := map[string]string{"/home/u/x": "xfs", "/home2/x": "ext4", "/mnt/nas/a": "nfs4", "/usr/lib": "ext4", "/home": "xfs"}
	for p, want := range cases {
		m, ok := MountFor(ms, p)
		if !ok || m.FSType != want {
			t.Errorf("%s: %+v", p, m)
		}
	}
	if LocalType("nfs4") || LocalType("fuse.sshfs") || !LocalType("ext4") || !LocalType("btrfs") || !LocalType("tmpfs") {
		t.Error("LocalType")
	}
}

// TestFileWithAnotherDevice: on overlayfs a regular file can have another device number than its folder. It
// is not a mount point, but the device check of the trash folder keeps it (no_recycle_bin). Nothing changes.
func TestFileWithAnotherDevice(t *testing.T) {
	f, tr, _ := linuxSetup(t)
	p := item + "/a.png"
	f.e[p].st.Dev = 9
	before := f.snapshot()
	_, err := tr.Move(p)
	if why(err) != recycle.WhyNoBin || recycle.IsFatal(err) {
		t.Fatalf("%v", err)
	}
	if !reflect.DeepEqual(before, f.snapshot()) || len(f.log) != 0 {
		t.Fatalf("a change: %v", f.log)
	}
}
