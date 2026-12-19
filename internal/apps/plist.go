package apps

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxPlistSize is the largest Info.plist that Ravager reads.
const MaxPlistSize = 1 << 20

// Plist holds the names that Ravager takes from an Info.plist.
type Plist struct {
	Identifier  string // CFBundleIdentifier
	Name        string // CFBundleName
	DisplayName string // CFBundleDisplayName
	Executable  string // CFBundleExecutable
}

// Empty tells if the Plist has no name.
func (p Plist) Empty() bool { return p == Plist{} }

// plistKeys are the keys that ParsePlist reads.
var plistKeys = []string{"CFBundleIdentifier", "CFBundleName", "CFBundleDisplayName", "CFBundleExecutable"}

// set stores the value of a key. It ignores a key that is not in the list.
func (p *Plist) set(key, val string) {
	switch key {
	case "CFBundleIdentifier":
		p.Identifier = val
	case "CFBundleName":
		p.Name = val
	case "CFBundleDisplayName":
		p.DisplayName = val
	case "CFBundleExecutable":
		p.Executable = val
	}
}

// ParsePlist reads the names of an Info.plist in the XML format or in the binary format (bplist00). Data that
// it cannot read gives an empty Plist. It never panics and it never reads more than MaxPlistSize bytes.
func ParsePlist(data []byte) (p Plist) {
	defer func() {
		if recover() != nil {
			p = Plist{}
		}
	}()
	if len(data) == 0 || len(data) > MaxPlistSize {
		return Plist{}
	}
	if bytes.HasPrefix(data, []byte("bplist00")) {
		return parseBinaryPlist(data)
	}
	return parseXMLPlist(data)
}

// parseXMLPlist reads the top dictionary of an XML plist. The decoder of encoding/xml has no entity table from
// outside and it does not read a DTD, so the file cannot make it read another file.
func parseXMLPlist(data []byte) Plist {
	var p Plist
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	d.Entity = nil
	d.CharsetReader = nil
	depth := 0 // the depth of dict and array elements below plist
	inTop := false
	key := ""
	for {
		tok, err := d.Token()
		if err != nil {
			return p // io.EOF or a syntax error: keep what we have
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "plist":
			case t.Name.Local == "dict" && depth == 0 && !inTop:
				inTop = true
				depth = 1
			case inTop && depth == 1 && t.Name.Local == "key":
				s, ok := xmlText(d)
				if !ok {
					return p
				}
				key = s
			case inTop && depth == 1 && t.Name.Local == "string":
				s, ok := xmlText(d)
				if !ok {
					return p
				}
				p.set(key, s)
				key = ""
			case inTop && depth == 1:
				// A value that is not a string: skip all of it.
				if err := d.Skip(); err != nil {
					return p
				}
				key = ""
			default:
				if !inTop {
					if err := d.Skip(); err != nil {
						return p
					}
				}
			}
		case xml.EndElement:
			if inTop && depth == 1 && t.Name.Local == "dict" {
				return p // the top dictionary ends
			}
		}
	}
}

// xmlText reads the text of the element that just started, up to its end. It refuses a child element.
func xmlText(d *xml.Decoder) (string, bool) {
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return "", false
		}
		switch t := tok.(type) {
		case xml.CharData:
			if b.Len()+len(t) > 4096 {
				return "", false
			}
			b.Write(t)
		case xml.EndElement:
			return strings.TrimSpace(b.String()), true
		case xml.StartElement:
			return "", false
		}
	}
}

// parseBinaryPlist reads the top dictionary of a bplist00 file. It reads only string keys and string values
// (ASCII, UTF-8 and UTF-16) and it checks each offset and each size against the data.
func parseBinaryPlist(data []byte) Plist {
	var p Plist
	const trailerLen = 32
	n := uint64(len(data))
	if n < 8+trailerLen {
		return p
	}
	tr := data[n-trailerLen:]
	offSize := uint64(tr[6])
	refSize := uint64(tr[7])
	numObjects := binary.BigEndian.Uint64(tr[8:16])
	top := binary.BigEndian.Uint64(tr[16:24])
	tableOff := binary.BigEndian.Uint64(tr[24:32])
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 {
		return p
	}
	if numObjects == 0 || numObjects > n || top >= numObjects {
		return p
	}
	if tableOff < 8 || tableOff > n-trailerLen || numObjects*offSize > n-trailerLen-tableOff {
		return p
	}
	r := &bplist{data: data, offSize: offSize, refSize: refSize, numObjects: numObjects, tableOff: tableOff,
		limit: n - trailerLen}
	off, ok := r.objectOffset(top)
	if !ok {
		return p
	}
	count, start, ok := r.dictHeader(off)
	if !ok {
		return p
	}
	// The key refs come first, then the value refs.
	if count > n || count*2*refSize > r.limit-start {
		return p
	}
	for i := uint64(0); i < count; i++ {
		kref, ok1 := r.readUint(start+i*refSize, refSize)
		vref, ok2 := r.readUint(start+(count+i)*refSize, refSize)
		if !ok1 || !ok2 {
			return p
		}
		key, ok := r.stringAt(kref)
		if !ok || !isPlistKey(key) {
			continue
		}
		if val, ok := r.stringAt(vref); ok {
			p.set(key, val)
		}
	}
	return p
}

func isPlistKey(k string) bool {
	for _, w := range plistKeys {
		if k == w {
			return true
		}
	}
	return false
}

// bplist is a reader of the objects of one binary plist.
type bplist struct {
	data       []byte
	offSize    uint64
	refSize    uint64
	numObjects uint64
	tableOff   uint64
	limit      uint64 // the end of the objects: the start of the trailer
}

// readUint reads a big-endian number of size bytes at off. The bytes must be inside the objects.
func (r *bplist) readUint(off, size uint64) (uint64, bool) {
	if size < 1 || size > 8 || off < 8 || off > r.limit || size > r.limit-off {
		return 0, false
	}
	var v uint64
	for _, b := range r.data[off : off+size] {
		v = v<<8 | uint64(b)
	}
	return v, true
}

// objectOffset gives the offset of an object from the offset table.
func (r *bplist) objectOffset(ref uint64) (uint64, bool) {
	if ref >= r.numObjects {
		return 0, false
	}
	off, ok := r.readUint(r.tableOff+ref*r.offSize, r.offSize)
	if !ok || off < 8 || off >= r.limit {
		return 0, false
	}
	return off, true
}

// length reads the size of an object: the low nibble of the marker, or an integer object that follows it.
// It returns the size and the offset of the first byte after the marker (and the integer).
func (r *bplist) length(off uint64) (n, next uint64, ok bool) {
	m := r.data[off]
	n = uint64(m & 0x0f)
	next = off + 1
	if n != 0x0f {
		return n, next, true
	}
	if next >= r.limit {
		return 0, 0, false
	}
	im := r.data[next]
	if im>>4 != 0x1 {
		return 0, 0, false
	}
	size := uint64(1) << (im & 0x0f)
	if size > 8 {
		return 0, 0, false
	}
	v, ok := r.readUint(next+1, size)
	if !ok {
		return 0, 0, false
	}
	return v, next + 1 + size, true
}

// dictHeader gives the number of entries of a dictionary and the offset of its first key ref.
func (r *bplist) dictHeader(off uint64) (count, start uint64, ok bool) {
	if off >= r.limit || r.data[off]>>4 != 0xd {
		return 0, 0, false
	}
	return r.length(off)
}

// stringAt reads the string object with the index ref. Other types of object give false.
func (r *bplist) stringAt(ref uint64) (string, bool) {
	off, ok := r.objectOffset(ref)
	if !ok {
		return "", false
	}
	kind := r.data[off] >> 4
	if kind != 0x5 && kind != 0x6 && kind != 0x7 {
		return "", false
	}
	n, start, ok := r.length(off)
	if !ok || n > 4096 {
		return "", false
	}
	switch kind {
	case 0x5, 0x7: // ASCII, UTF-8: one byte for each character (n counts bytes)
		if n > r.limit-start {
			return "", false
		}
		b := r.data[start : start+n]
		if kind == 0x7 && !utf8.Valid(b) {
			return "", false
		}
		return strings.TrimSpace(strings.ToValidUTF8(string(b), "?")), true
	default: // UTF-16, big-endian: n counts 16-bit units
		if n*2 > r.limit-start {
			return "", false
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.BigEndian.Uint16(r.data[start+uint64(i)*2:])
		}
		return strings.TrimSpace(string(utf16.Decode(u))), true
	}
}
