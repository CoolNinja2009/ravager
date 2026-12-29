package lnk

import (
	"encoding/binary"
	"unicode/utf16"
)

// MakeSerial is the serial number of the volume in a shortcut of Make.
const MakeSerial = 0x1234ABCD

// Make gives the bytes of a shortcut to a local path. Only tests use it.
func Make(target string, driveType uint32, envTarget string) []byte {
	le := binary.LittleEndian
	w := func(s string) []byte {
		var b []byte
		for _, c := range append(utf16.Encode([]rune(s)), 0) {
			b = le.AppendUint16(b, c)
		}
		return b
	}
	h := make([]byte, 0x4C)
	le.PutUint32(h, 0x4C)
	copy(h[4:], clsid[:])
	le.PutUint32(h[20:], hasLinkInfo|isUnicode)
	vol := make([]byte, 0x11)
	le.PutUint32(vol, 0x11)
	le.PutUint32(vol[4:], driveType)
	le.PutUint32(vol[8:], MakeSerial)
	le.PutUint32(vol[12:], 0x10)
	base := w(target)
	info := make([]byte, 0x24)
	volAt := len(info)
	ansiAt := volAt + len(vol)
	baseAt := ansiAt + 2
	sufAt := baseAt + len(base)
	le.PutUint32(info, uint32(sufAt+2))
	le.PutUint32(info[4:], 0x24)
	le.PutUint32(info[8:], 1)
	le.PutUint32(info[12:], uint32(volAt))
	le.PutUint32(info[16:], uint32(ansiAt))
	le.PutUint32(info[24:], uint32(ansiAt+1))
	le.PutUint32(info[0x1C:], uint32(baseAt))
	le.PutUint32(info[0x20:], uint32(sufAt))
	out := append(append(append(append(append(h, info...), vol...), 0, 0), base...), 0, 0)
	if envTarget != "" {
		b := make([]byte, 0x314)
		le.PutUint32(b, 0x314)
		le.PutUint32(b[4:], envBlock)
		copy(b[8:], envTarget)
		copy(b[0x10C:], w(envTarget))
		out = append(out, b...)
	}
	return append(out, 0, 0, 0, 0)
}
