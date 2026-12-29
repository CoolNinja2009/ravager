package lnk

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	want := `C:\Program Files\Старый\app.exe`
	l, err := Parse(Make(want, DriveFixed, ""))
	if err != nil || l.Target != want || l.DriveType != DriveFixed || l.Advertised || l.EnvTarget != "" {
		t.Fatalf("%+v %v", l, err)
	}
	l, err = Parse(Make(`C:\a.exe`, 2, `%ProgramFiles%\a.exe`))
	if err != nil || l.DriveType != 2 || l.EnvTarget != `%ProgramFiles%\a.exe` {
		t.Fatalf("%+v %v", l, err)
	}
	b := Make(`C:\a.exe`, DriveFixed, "")
	binary.LittleEndian.PutUint32(b[20:], binary.LittleEndian.Uint32(b[20:])|hasDarwinID)
	if l, _ = Parse(b); !l.Advertised {
		t.Error("an advertised shortcut is not seen")
	}
	b = Make(`C:\a.exe`, DriveFixed, "")
	binary.LittleEndian.PutUint32(b[20:], isUnicode)
	if _, err = Parse(b[:0x4C]); !errors.Is(err, ErrNoPath) {
		t.Errorf("no link info: %v", err)
	}
}

// TestDamagedFiles: no cut and no changed byte makes a panic.
func TestDamagedFiles(t *testing.T) {
	b := Make(`C:\Folder\a.exe`, DriveFixed, `%TEMP%\a.exe`)
	for n := range b {
		_, _ = Parse(b[:n])
		for _, v := range []byte{0, 0x7F, 0xFF} {
			c := append([]byte{}, b...)
			c[n] = v
			_, _ = Parse(c)
		}
	}
	if _, err := Parse([]byte("text")); !errors.Is(err, ErrFormat) {
		t.Error(err)
	}
}
