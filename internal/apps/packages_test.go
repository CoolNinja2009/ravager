package apps

import (
	"reflect"
	"testing"
)

func TestPackageNames(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"bash.list", "bash"},
		{"libc6:amd64.list", "libc6"},
		{"libfoo2:i386.list", "libfoo2"},
		{"bash.md5sums", ""},
		{"bash.list.bak", ""},
		{"", ""},
	} {
		if got := DpkgListName(c.in); got != c.want {
			t.Errorf("DpkgListName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"firefox-126.0-1", "firefox"},
		{"linux-firmware-20240101.abc-1", "linux-firmware"},
		{"lib32-mesa-1:24.1.2-3", "lib32-mesa"},
		{"odd", "odd"},
		{"odd-1", "odd-1"},
	} {
		if got := PacmanName(c.in); got != c.want {
			t.Errorf("PacmanName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"com.example.pkg.Paintbox.bom", "com.example.pkg.Paintbox"},
		{"com.example.pkg.Paintbox.plist", "com.example.pkg.Paintbox"},
		{"com.example.pkg.Paintbox", ""},
		{".DS_Store", ""},
	} {
		if got := ReceiptID(c.in); got != c.want {
			t.Errorf("ReceiptID(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseNameLines(t *testing.T) {
	got := ParseNameLines([]byte("bash\r\n\n gpg-pubkey \n(none)\nvim-minimal\nno-final-newline"))
	want := []string{"bash", "gpg-pubkey", "vim-minimal", "no-final-newline"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if len(ParseNameLines(nil)) != 0 {
		t.Error("nil gives names")
	}
}

func TestIDParts(t *testing.T) {
	if got := IDParts("org.mozilla.firefox"); !reflect.DeepEqual(got, []string{"org", "mozilla", "firefox"}) {
		t.Errorf("got %q", got)
	}
	if IDParts("firefox") != nil || len(IDParts("a..b")) != 2 {
		t.Error("IDParts")
	}
	ev := &Evidence{}
	addID(ev, "org.mozilla.firefox.1.2")
	for _, n := range []string{"mozilla", "firefox", "org.mozilla.firefox"} {
		if _, ok := ev.Match(n); !ok {
			t.Errorf("%s is not evidence", n)
		}
	}
	if _, ok := ev.Match("1"); ok {
		t.Error("a version part is evidence")
	}
}
