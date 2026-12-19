package env

import (
	"reflect"
	"testing"
)

func TestParseMountInfo(t *testing.T) {
	text := `36 35 98:0 /mnt1 /mnt2 rw,noatime master:1 - ext3 /dev/root rw,errors=continue
24 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
50 24 8:3 /sub\134dir /media/my\040disk rw,nosuid shared:2 master:3 - vfat /dev/sdb1 rw,fmask=0022
this line is not valid
x 1 8:2 / / rw - ext4 /dev/sda rw
70 24 8:4 / /no/separator rw shared:4 ext4 /dev/sda4 rw
60 24 7:0 / /snap/core/1 ro,nodev - squashfs /dev/loop0 ro
61 24 0:6 / /proc rw - proc proc
`
	got := ParseMountInfo(text)
	if len(got) != 5 {
		t.Fatalf("got %d mounts: %+v", len(got), got)
	}
	want0 := Mount{ID: 36, Parent: 35, Major: 98, Minor: 0, Root: "/mnt1", Point: "/mnt2", Options: "rw,noatime",
		Optional: []string{"master:1"}, FSType: "ext3", Source: "/dev/root", Super: "rw,errors=continue"}
	if !reflect.DeepEqual(got[0], want0) {
		t.Errorf("mount 0 = %+v", got[0])
	}
	if !got[0].Option("noatime") || got[0].Option("relatime") || !got[1].Option("relatime") {
		t.Error("Option")
	}
	m := got[2]
	if m.Point != "/media/my disk" || m.Root != `/sub\dir` {
		t.Errorf("escapes: point %q, root %q", m.Point, m.Root)
	}
	if !reflect.DeepEqual(m.Optional, []string{"shared:2", "master:3"}) || m.FSType != "vfat" || m.Source != "/dev/sdb1" {
		t.Errorf("mount 2 = %+v", m)
	}
	if got[3].FSType != "squashfs" || got[3].Major != 7 {
		t.Errorf("mount 3 = %+v", got[3])
	}
	if got[4].Point != "/proc" || got[4].Source != "proc" || got[4].Super != "" || got[4].Optional != nil {
		t.Errorf("mount 4 = %+v", got[4])
	}
}

func TestUnescapeOctal(t *testing.T) {
	for in, want := range map[string]string{`a\040b`: "a b", `\011x`: "\tx", `a\\b`: `a\\b`, `end\04`: `end\04`,
		`\134`: `\`, `x\400`: `x\400`} {
		if got := unescapeOctal(in); got != want {
			t.Errorf("unescapeOctal(%q) = %q, want %q", in, got, want)
		}
	}
}
