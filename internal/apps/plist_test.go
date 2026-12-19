package apps

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
)

const xmlPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleIdentifier</key>
	<string>com.example.Paintbox</string>
	<key>CFBundleName</key>
	<string>Paintbox</string>
	<key>CFBundleDisplayName</key>
	<string>Paintbox &amp; Co</string>
	<key>LSEnvironment</key>
	<dict>
		<key>CFBundleName</key>
		<string>wrong: nested</string>
	</dict>
	<key>CFBundleURLTypes</key>
	<array><dict><key>CFBundleExecutable</key><string>wrong: nested</string></dict></array>
	<key>LSUIElement</key>
	<true/>
	<key>CFBundleExecutable</key>
	<string>paintbox-bin</string>
</dict>
</plist>`

// bplistObjects makes a binary plist with one top dictionary of string pairs. A string with a character above
// 0x7f becomes a UTF-16 string.
func bplistObjects(pairs [][2]string, offSize, refSize int) []byte {
	var objs [][]byte
	head := func(kind byte, n int) []byte {
		if n < 15 {
			return []byte{kind | byte(n)}
		}
		return []byte{kind | 0x0f, 0x10, byte(n)} // the length is an integer object of 1 byte
	}
	str := func(s string) []byte {
		ascii := true
		for _, r := range s {
			if r > 0x7f {
				ascii = false
			}
		}
		if ascii {
			return append(head(0x50, len(s)), s...)
		}
		u := utf16.Encode([]rune(s))
		b := head(0x60, len(u))
		for _, c := range u {
			b = append(b, byte(c>>8), byte(c))
		}
		return b
	}
	ref := func(i int) []byte {
		b := make([]byte, refSize)
		for k := refSize - 1; k >= 0; k-- {
			b[k] = byte(i)
			i >>= 8
		}
		return b
	}
	n := len(pairs)
	dict := []byte{0xd0 | byte(n)}
	for i := 0; i < n; i++ {
		dict = append(dict, ref(1+i)...)
	}
	for i := 0; i < n; i++ {
		dict = append(dict, ref(1+n+i)...)
	}
	objs = append(objs, dict)
	for _, p := range pairs {
		objs = append(objs, str(p[0]))
	}
	for _, p := range pairs {
		objs = append(objs, str(p[1]))
	}
	out := []byte("bplist00")
	var offs []int
	for _, o := range objs {
		offs = append(offs, len(out))
		out = append(out, o...)
	}
	tableOff := len(out)
	for _, o := range offs {
		b := make([]byte, offSize)
		for k := offSize - 1; k >= 0; k-- {
			b[k] = byte(o)
			o >>= 8
		}
		out = append(out, b...)
	}
	tr := make([]byte, 32)
	tr[6], tr[7] = byte(offSize), byte(refSize)
	binary.BigEndian.PutUint64(tr[8:], uint64(len(objs)))
	binary.BigEndian.PutUint64(tr[16:], 0)
	binary.BigEndian.PutUint64(tr[24:], uint64(tableOff))
	return append(out, tr...)
}

func TestParsePlistXML(t *testing.T) {
	got := ParsePlist([]byte(xmlPlist))
	want := Plist{Identifier: "com.example.Paintbox", Name: "Paintbox", DisplayName: "Paintbox & Co", Executable: "paintbox-bin"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParsePlistXMLBadAndHostile(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"text":          "hello",
		"no dict":       `<plist version="1.0"><string>x</string></plist>`,
		"cut":           xmlPlist[:300],
		"unknown ent":   `<plist><dict><key>CFBundleName</key><string>&xxe;</string></dict></plist>`,
		"charset":       `<?xml version="1.0" encoding="ISO-8859-1"?><plist><dict><key>CFBundleName</key><string>x</string></dict></plist>`,
		"key in string": `<plist><dict><key>CFBundleName<b/></key><string>x</string></dict></plist>`,
	}
	for name, in := range cases {
		got := ParsePlist([]byte(in))
		if name == "cut" {
			if got.Identifier != "com.example.Paintbox" {
				t.Errorf("cut: the names before the cut must stay: %+v", got)
			}
			continue
		}
		if !got.Empty() {
			t.Errorf("%s: got %+v, want no names", name, got)
		}
	}
	// A DOCTYPE with an external entity: the entity is never read.
	dt := `<?xml version="1.0"?><!DOCTYPE plist [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>` +
		`<plist><dict><key>CFBundleName</key><string>Safe</string></dict></plist>`
	if got := ParsePlist([]byte(dt)); got.Name != "Safe" {
		t.Errorf("doctype: %+v", got)
	}
	dt2 := strings.Replace(dt, "<string>Safe</string>", "<string>&xxe;</string>", 1)
	if got := ParsePlist([]byte(dt2)); strings.Contains(got.Name, "root") || got.Name != "" {
		t.Errorf("entity was expanded: %+v", got)
	}
}

func TestParsePlistBinary(t *testing.T) {
	pairs := [][2]string{
		{"CFBundleIdentifier", "com.example.Paintbox"},
		{"CFBundleVersion", "1.2.3"},
		{"CFBundleName", "Paintbox"},
		{"CFBundleDisplayName", "Pa\u00efntbox \u65e5\u672c"}, // UTF-16
		{"CFBundleExecutable", "paintbox-bin"},
	}
	want := Plist{Identifier: "com.example.Paintbox", Name: "Paintbox", DisplayName: "Pa\u00efntbox \u65e5\u672c", Executable: "paintbox-bin"}
	for _, sz := range [][2]int{{1, 1}, {2, 1}, {2, 2}, {4, 3}, {8, 8}} {
		data := bplistObjects(pairs, sz[0], sz[1])
		if got := ParsePlist(data); got != want {
			t.Errorf("offSize %d refSize %d: got %+v", sz[0], sz[1], got)
		}
	}
}

func TestParsePlistBinaryRefusesBadData(t *testing.T) {
	good := bplistObjects([][2]string{{"CFBundleName", "Paintbox"}}, 1, 1)
	// Each cut gives no panic. A cut file has no valid trailer, so it gives no names.
	for n := 0; n < len(good); n++ {
		if got := ParsePlist(good[:n]); !got.Empty() {
			t.Errorf("cut at %d gave %+v", n, got)
		}
	}
	mutate := func(name string, f func(b []byte)) {
		b := append([]byte(nil), good...)
		f(b)
		if got := ParsePlist(b); !got.Empty() {
			t.Errorf("%s: got %+v, want no names", name, got)
		}
	}
	tr := len(good) - 32
	mutate("offset size 0", func(b []byte) { b[tr+6] = 0 })
	mutate("offset size 9", func(b []byte) { b[tr+6] = 9 })
	mutate("ref size 0", func(b []byte) { b[tr+7] = 0 })
	mutate("too many objects", func(b []byte) { binary.BigEndian.PutUint64(b[tr+8:], 1<<62) })
	mutate("top object out of range", func(b []byte) { binary.BigEndian.PutUint64(b[tr+16:], 99) })
	mutate("table offset out of range", func(b []byte) { binary.BigEndian.PutUint64(b[tr+24:], 1<<40) })
	mutate("table offset in the trailer", func(b []byte) { binary.BigEndian.PutUint64(b[tr+24:], uint64(len(b)-4)) })
	mutate("object offset out of range", func(b []byte) { b[len(b)-32-1] = 0xff })
	mutate("dict count too big", func(b []byte) { b[8] = 0xdf; b[9] = 0x13; b[10] = 0xff; b[11] = 0xff })
	mutate("ref out of range", func(b []byte) { b[9] = 77 })
	// A string that claims more bytes than the file has.
	mutate("long key", func(b []byte) { b[8+3] = 0x5e })
	// The limit of the size.
	big := append(append([]byte(nil), good[:len(good)-32]...), bytes.Repeat([]byte{0}, MaxPlistSize)...)
	big = append(big, good[len(good)-32:]...)
	if got := ParsePlist(big); !got.Empty() {
		t.Errorf("a file over 1 MiB gave %+v", got)
	}
	if got := ParsePlist(bytes.Repeat([]byte("<"), MaxPlistSize+1)); !got.Empty() {
		t.Errorf("a text over 1 MiB gave %+v", got)
	}
}

func TestParsePlistRandomDataNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	good := bplistObjects([][2]string{{"CFBundleName", "Paintbox"}, {"CFBundleIdentifier", "a.b.c"}}, 1, 1)
	for i := 0; i < 4000; i++ {
		var b []byte
		switch i % 3 {
		case 0: // random bytes
			b = make([]byte, rng.Intn(200))
			rng.Read(b)
		case 1: // a good file with some random bytes changed
			b = append([]byte(nil), good...)
			for k := 0; k < 1+rng.Intn(4); k++ {
				b[rng.Intn(len(b))] = byte(rng.Intn(256))
			}
		default: // random data with the header of a binary plist and a random trailer
			b = make([]byte, 40+rng.Intn(100))
			rng.Read(b)
			copy(b, "bplist00")
		}
		_ = ParsePlist(b) // must not panic
		if i%3 == 1 {
			_ = ParsePlist(append([]byte("<plist><dict>"), b...))
		}
	}
}
