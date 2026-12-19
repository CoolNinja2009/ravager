package env

import (
	"reflect"
	"testing"
)

func TestNameKey(t *testing.T) {
	cases := []struct {
		os   OS
		in   string
		want string
	}{
		{Windows, "Cache", "cache"},
		{Darwin, "Cache", "cache"},
		{Linux, "Cache", "Cache"},
		{Linux, "cache", "cache"},
	}
	for _, c := range cases {
		if got := StyleOf(c.os).NameKey(c.in); got != c.want {
			t.Errorf("%s NameKey(%q) = %q, want %q", c.os, c.in, got, c.want)
		}
	}
	if got, want := NameKey("AbC"), StyleOf(Host).NameKey("AbC"); got != want {
		t.Errorf("NameKey = %q, want the style of the host: %q", got, want)
	}
}

func layoutWith(os OS, home string, vars map[string]string) Layout {
	all := map[string]string{"HOME": home}
	for k, v := range vars {
		all[k] = v
	}
	return LayoutFor(os, Inputs{Getenv: func(n string) string { return all[n] }, UserDirs: DefaultUserDirs})
}

func TestBaseVariablesThatHoldTheHomeAreNotValid(t *testing.T) {
	names := map[string]Known{"XDG_CACHE_HOME": Cache, "XDG_CONFIG_HOME": Config, "XDG_DATA_HOME": Data,
		"XDG_STATE_HOME": State, "TMPDIR": Temp}
	bad := []string{"/", "/home/u", "/home/u/", "/home", "relative/dir"}
	for name, k := range names {
		def := layoutWith(Linux, "/home/u", nil).Folder(k)
		for _, v := range bad {
			l := layoutWith(Linux, "/home/u", map[string]string{name: v})
			if got := l.Folder(k); got != def {
				t.Errorf("linux %s=%q gives %q, want the default %q", name, v, got, def)
			}
		}
		l := layoutWith(Linux, "/home/u", map[string]string{name: "/data/x"})
		if got := l.Folder(k); got != "/data/x" {
			t.Errorf("linux %s=/data/x gives %q", name, got)
		}
		// A folder below the home folder is valid.
		l = layoutWith(Linux, "/home/u", map[string]string{name: "/home/u/xdg"})
		if got := l.Folder(k); got != "/home/u/xdg" {
			t.Errorf("linux %s below home gives %q", name, got)
		}
	}
	for _, v := range []string{"/", "/Users/u", "/Users"} {
		l := layoutWith(Darwin, "/Users/u", map[string]string{"TMPDIR": v})
		if got := l.Folder(Temp); got != "/tmp" {
			t.Errorf("darwin TMPDIR=%q gives %q, want /tmp", v, got)
		}
		if l.Var("TMPDIR") != "/tmp" {
			t.Errorf("darwin rule variable TMPDIR = %q", l.Var("TMPDIR"))
		}
	}
	// The orphan places never hold the home folder.
	l := layoutWith(Linux, "/home/u", map[string]string{"XDG_CACHE_HOME": "/home", "XDG_DATA_HOME": "/"})
	for _, p := range l.Set(SetOrphan) {
		if p == "/home/u" || p == "/home" || p == "/" {
			t.Errorf("orphan set holds %q", p)
		}
	}
}

func TestHomeBelowVarHomeIsAllowed(t *testing.T) {
	l := layoutWith(Linux, "/var/home/u", nil)
	if !reflect.DeepEqual(l.Set(SetAllowed), []string{"/var/tmp", "/var/home/u"}) {
		t.Errorf("allowed = %q", l.Set(SetAllowed))
	}
	l = layoutWith(Linux, "/home/u", nil)
	if !reflect.DeepEqual(l.Set(SetAllowed), []string{"/var/tmp"}) {
		t.Errorf("allowed = %q", l.Set(SetAllowed))
	}
	// With the root prefix of a test.
	f := NewFakeOS(Linux, "/fx")
	f.Vars["HOME"] = "/fx/var/home/u"
	l = LayoutFor(Linux, Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs, Root: "/fx"})
	if !reflect.DeepEqual(l.Set(SetAllowed), []string{"/fx/var/tmp", "/fx/var/home/u"}) {
		t.Errorf("allowed with a root = %q", l.Set(SetAllowed))
	}
	// /var/home itself is not the home folder of a user.
	l = layoutWith(Linux, "/var/home", nil)
	if !reflect.DeepEqual(l.Set(SetAllowed), []string{"/var/tmp"}) {
		t.Errorf("allowed = %q", l.Set(SetAllowed))
	}
}

const sampleMountInfo = `20 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
21 20 8:1 / /boot rw,relatime shared:2 - ext4 /dev/sda1 rw
22 21 8:3 / /boot/efi rw,relatime shared:3 - vfat /dev/sda3 rw
23 20 8:4 / /home rw,relatime shared:4 - ext4 /dev/sda4 rw
24 20 8:5 / /mnt/data rw,relatime shared:5 - xfs /dev/sdb1 rw
25 20 7:0 / /snap/core/1 ro,nodev,relatime - squashfs /dev/loop0 ro
26 20 0:30 / /tmp rw,nosuid,nodev - tmpfs tmpfs rw
27 20 8:5 / /mnt/data rw,relatime shared:5 - xfs /dev/sdb1 rw
28 20 8:6 / /var/lib/docker rw,relatime - ext4 /dev/sdc1 rw
`

func TestFixedMountPoints(t *testing.T) {
	l := LayoutFor(Linux, SampleInputs(Linux))
	got := FixedMountPoints(ParseMountInfo(sampleMountInfo), l)
	want := []string{"/", "/home", "/mnt/data"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mount points = %q, want %q", got, want)
	}
	// A layout with no system folders leaves only the block devices that are not squashfs.
	got = FixedMountPoints(ParseMountInfo(sampleMountInfo), Layout{OS: Linux})
	want = []string{"/", "/boot", "/boot/efi", "/home", "/mnt/data", "/var/lib/docker"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mount points without system folders = %q, want %q", got, want)
	}
}
