// Package lnk reads the target of a shortcut of Windows (a .lnk file, the format MS-SHLLINK). It is pure code: it
// gets the bytes of the file and never uses the disk. It gives a target only when the file tells the complete path of
// a file on a local drive. A shortcut to an app of the Store, to a web page or to an item of the Shell has no such path.
package lnk

import (
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

// MaxSize is the largest file that a caller should read. A shortcut has a few kilobytes.
const MaxSize = 256 << 10

// DriveFixed is the drive type of a fixed drive (GetDriveType).
const DriveFixed = 3

// Link is what a shortcut tells about its target.
type Link struct {
	// Target is the local path of the target.
	Target string
	// EnvTarget is the path with variables (for example %ProgramFiles%\App\a.exe), or an empty text.
	EnvTarget string
	// DriveType is the type of the drive when the shortcut was made.
	DriveType uint32
	// Serial is the serial number of the volume of the target when the shortcut was made. 0: not known.
	Serial uint32
	// Advertised is true for a shortcut of Windows Installer: Windows finds or repairs the target by itself.
	Advertised bool
}

// The errors of Parse.
var (
	ErrFormat = errors.New("lnk: not a shortcut, or a damaged one")
	ErrNoPath = errors.New("lnk: the shortcut has no local path")
)

var clsid = [16]byte{0x01, 0x14, 0x02, 0, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}

const (
	hasIDList   = 1 << 0
	hasLinkInfo = 1 << 1
	stringBits  = 5 // HasName to HasIconLocation: the bits 2 to 6
	isUnicode   = 1 << 7
	hasDarwinID = 1 << 12

	envBlock    = 0xA0000001
	darwinBlock = 0xA0000006
)

// Parse reads a shortcut.
func Parse(b []byte) (Link, error) {
	var l Link
	le := binary.LittleEndian
	if len(b) < 0x4C || le.Uint32(b) != 0x4C || [16]byte(b[4:20]) != clsid {
		return l, ErrFormat
	}
	flags := le.Uint32(b[20:])
	l.Advertised = flags&hasDarwinID != 0
	p := 0x4C
	if flags&hasIDList != 0 {
		if p+2 > len(b) {
			return l, ErrFormat
		}
		p += 2 + int(le.Uint16(b[p:]))
	}
	if flags&hasLinkInfo != 0 {
		if p+4 > len(b) {
			return l, ErrFormat
		}
		n := int(le.Uint32(b[p:]))
		if n < 0x1C || n > len(b)-p {
			return l, ErrFormat
		}
		if err := l.info(b[p : p+n]); err != nil {
			return l, err
		}
		p += n
	}
	for i := 0; i < stringBits; i++ {
		if flags&(4<<i) == 0 {
			continue
		}
		if p+2 > len(b) {
			return l, ErrFormat
		}
		n := int(le.Uint16(b[p:]))
		if flags&isUnicode != 0 {
			n *= 2
		}
		p += 2 + n
	}
	for p+8 <= len(b) {
		n := int(le.Uint32(b[p:]))
		if n < 8 || n > len(b)-p {
			break
		}
		switch block := b[p : p+n]; le.Uint32(block[4:]) {
		case envBlock:
			if len(block) >= 0x314 {
				l.EnvTarget = wide(block[0x10C:0x314])
			}
		case darwinBlock:
			l.Advertised = true
		}
		p += n
	}
	if l.Target == "" {
		return l, ErrNoPath
	}
	return l, nil
}

// info reads the part LinkInfo: the drive and the local path.
func (l *Link) info(b []byte) error {
	le := binary.LittleEndian
	head, flags := le.Uint32(b[4:]), le.Uint32(b[8:])
	if flags&1 == 0 { // no local path: a network folder
		return nil
	}
	at := func(off uint32) ([]byte, bool) {
		if off == 0 || int64(off) >= int64(len(b)) {
			return nil, false
		}
		return b[off:], true
	}
	vol, ok := at(le.Uint32(b[12:]))
	if !ok || len(vol) < 8 {
		return ErrFormat
	}
	l.DriveType = le.Uint32(vol[4:])
	if len(vol) >= 12 {
		l.Serial = le.Uint32(vol[8:])
	}
	if head >= 0x24 && len(b) >= 0x24 {
		base, ok1 := at(le.Uint32(b[0x1C:]))
		suffix, ok2 := at(le.Uint32(b[0x20:]))
		if ok1 && ok2 {
			l.Target = join(wide(base), wide(suffix))
			return nil
		}
	}
	base, ok1 := at(le.Uint32(b[16:]))
	suffix, ok2 := at(le.Uint32(b[24:]))
	if !ok1 || !ok2 {
		return ErrFormat
	}
	bs, ok1 := ascii(base)
	ss, ok2 := ascii(suffix)
	if ok1 && ok2 { // a name in the code page of another PC is not a sure path
		l.Target = join(bs, ss)
	}
	return nil
}

func join(base, suffix string) string {
	if base == "" || suffix == "" || strings.HasSuffix(base, `\`) {
		return base + suffix
	}
	return base + `\` + suffix
}

// wide reads UTF-16 text to its zero.
func wide(b []byte) string {
	var u []uint16
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

// ascii reads text to its zero. ok is false when a byte is not ASCII.
func ascii(b []byte) (s string, ok bool) {
	for i, c := range b {
		if c == 0 {
			return string(b[:i]), true
		}
		if c >= 0x80 {
			return "", false
		}
	}
	return "", false
}
