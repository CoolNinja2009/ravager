package recycle

import (
	"encoding/binary"
	"errors"
	"time"
	"unicode/utf16"
)

// IRecord is the content of a $I file of the Windows Recycle Bin. Windows writes one $I file for each item
// in the bin, next to the $R file or folder that holds the item. Microsoft does not document this format.
// The layout below was compared with the $I files of fixture items on Windows 11 (DESIGN.md section 12,
// item 7):
//
//	offset 0:  int64 version (1: Windows Vista to 8.1, 2: Windows 10 and later)
//	offset 8:  int64 size of the item in bytes
//	offset 16: FILETIME of the move to the bin (UTC)
//	version 1: offset 24: the original path, 260 UTF-16 characters, ended by a zero
//	version 2: offset 24: uint32 length of the path in characters (with the zero), offset 28: the path
type IRecord struct {
	Version int64
	Size    int64
	Deleted time.Time
	Path    string
}

// Bytes gives the content of the $I file of the record, in version 2 (Windows 10 and later).
func (r IRecord) Bytes() []byte {
	u := append(utf16.Encode([]rune(r.Path)), 0)
	b := make([]byte, 28, 28+2*len(u))
	binary.LittleEndian.PutUint64(b[0:], 2)
	binary.LittleEndian.PutUint64(b[8:], uint64(r.Size))
	const epochDiff = 116444736000000000
	binary.LittleEndian.PutUint64(b[16:], uint64(r.Deleted.UnixNano()/100+epochDiff))
	binary.LittleEndian.PutUint32(b[24:], uint32(len(u)))
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

var errBadRecord = errors.New("not a $I record")

// ParseIRecord reads the content of a $I file.
func ParseIRecord(b []byte) (IRecord, error) {
	if len(b) < 24 {
		return IRecord{}, errBadRecord
	}
	var r IRecord
	r.Version = int64(binary.LittleEndian.Uint64(b[0:]))
	r.Size = int64(binary.LittleEndian.Uint64(b[8:]))
	ft := binary.LittleEndian.Uint64(b[16:])
	if ft != 0 {
		// FILETIME counts 100 ns from 1601-01-01.
		const epochDiff = 116444736000000000
		r.Deleted = time.Unix(0, (int64(ft)-epochDiff)*100).UTC()
	}
	var chars []byte
	switch r.Version {
	case 1:
		if len(b) < 24+2 {
			return IRecord{}, errBadRecord
		}
		chars = b[24:]
	case 2:
		if len(b) < 28 {
			return IRecord{}, errBadRecord
		}
		n := int(binary.LittleEndian.Uint32(b[24:]))
		if n <= 0 || 28+2*n > len(b) {
			return IRecord{}, errBadRecord
		}
		chars = b[28 : 28+2*n]
	default:
		return IRecord{}, errBadRecord
	}
	u := make([]uint16, 0, len(chars)/2)
	for i := 0; i+1 < len(chars); i += 2 {
		c := binary.LittleEndian.Uint16(chars[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	if len(u) == 0 {
		return IRecord{}, errBadRecord
	}
	r.Path = string(utf16.Decode(u))
	return r, nil
}
