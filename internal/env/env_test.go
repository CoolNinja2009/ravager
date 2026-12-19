package env

import (
	"strings"
	"testing"
)

func TestNewRealPanicsInTest(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewReal did not panic under go test")
		}
	}()
	NewReal()
}

func TestFakeFolders(t *testing.T) {
	f := NewFakeOS(Windows, `C:\fx`)
	if got := f.Folder(Documents); got != `C:\fx\Users\u\Documents` {
		t.Fatalf("Documents = %q", got)
	}
	if got := f.Getenv("localappdata"); !strings.HasSuffix(got, `AppData\Local`) {
		t.Fatalf("LOCALAPPDATA = %q", got)
	}
}

func TestLongAndShort(t *testing.T) {
	if Host != Windows {
		t.Skip("the package functions use the style of the host; style_test.go checks each style")
	}
	long := Long(`C:\a\b`)
	if long != `\\?\C:\a\b` {
		t.Fatalf("Long = %q", long)
	}
	if Short(long) != `C:\a\b` {
		t.Fatalf("Short = %q", Short(long))
	}
	if Short(Long(`\\srv\share\x`)) != `\\srv\share\x` {
		t.Fatal("UNC round trip failed")
	}
	if Key(`C:\A\B\`) != `c:\a\b` {
		t.Fatalf("Key = %q", Key(`C:\A\B\`))
	}
}

func TestWithin(t *testing.T) {
	if Host != Windows {
		t.Skip("the package functions use the style of the host; style_test.go checks each style")
	}
	if !Within(`C:\A\b\c`, `c:\a`) || !Within(`C:\a`, `C:\A`) {
		t.Fatal("Within false")
	}
	if Within(`C:\ab`, `C:\a`) || Strictly(`C:\a`, `C:\a`) {
		t.Fatal("Within true")
	}
	if !Strictly(`C:\a`, `C:\`) {
		t.Fatal("Strictly of a drive root")
	}
}

func TestMatchName(t *testing.T) {
	if Host != Windows {
		t.Skip("the package functions use the style of the host; style_test.go checks each style")
	}
	cases := []struct {
		p, n string
		ok   bool
	}{
		{"build*", "Build-debug", true},
		{"build*", "bui", false},
		{"*.sln", "App.SLN", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"*", "", true},
		{"Cache", "cache", true},
	}
	for _, c := range cases {
		if MatchName(c.p, c.n) != c.ok {
			t.Errorf("MatchName(%q,%q) != %v", c.p, c.n, c.ok)
		}
	}
}

func TestSegments(t *testing.T) {
	if Host != Windows {
		t.Skip("the package functions use the style of the host; style_test.go checks each style")
	}
	got := Segments(`\\?\C:\a\b\c`)
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("Segments = %v", got)
	}
}

func TestLastAccessFromValue(t *testing.T) {
	for v, want := range map[uint64]bool{0: true, 1: false, 2: true, 3: false, 0x80000000: true, 0x80000001: false,
		0x80000002: true, 0x80000003: false, 4: false, 0x80000004: false} {
		if got := LastAccessFromValue(v); got != want {
			t.Errorf("LastAccessFromValue(%#x) = %v, want %v", v, got, want)
		}
	}
}
