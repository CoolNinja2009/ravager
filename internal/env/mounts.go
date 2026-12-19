package env

import (
	"strconv"
	"strings"
)

// Mount is one line of the Linux file /proc/self/mountinfo (see proc(5)).
type Mount struct {
	ID       int      // the mount ID
	Parent   int      // the ID of the parent mount
	Major    int      // the major number of the device
	Minor    int      // the minor number of the device
	Root     string   // the folder of the file system that is the root of this mount
	Point    string   // the mount point
	Options  string   // the mount options, separated by commas
	Optional []string // the optional fields, for example shared:1
	FSType   string   // the file system type, for example ext4
	Source   string   // the source, for example /dev/sda1
	Super    string   // the super block options, separated by commas
}

// Option tells if the mount options (not the super block options) have the option name.
func (m Mount) Option(name string) bool {
	for _, o := range strings.Split(m.Options, ",") {
		if o == name {
			return true
		}
	}
	return false
}

// ParseMountInfo reads the text of /proc/self/mountinfo. It is a pure function. It removes the octal escapes
// (for example \040 for a space) from the root, the mount point and the source. It skips a line that is not
// valid.
func ParseMountInfo(text string) []Mount {
	var out []Mount
	for _, line := range strings.Split(text, "\n") {
		if m, ok := parseMountLine(line); ok {
			out = append(out, m)
		}
	}
	return out
}

func parseMountLine(line string) (Mount, bool) {
	f := strings.Fields(line)
	sep := -1
	for i := 6; i < len(f); i++ {
		if f[i] == "-" {
			sep = i
			break
		}
	}
	if sep < 0 || len(f) < sep+3 {
		return Mount{}, false
	}
	var m Mount
	var err error
	if m.ID, err = strconv.Atoi(f[0]); err != nil {
		return Mount{}, false
	}
	if m.Parent, err = strconv.Atoi(f[1]); err != nil {
		return Mount{}, false
	}
	maj, min, ok := strings.Cut(f[2], ":")
	if !ok {
		return Mount{}, false
	}
	if m.Major, err = strconv.Atoi(maj); err != nil {
		return Mount{}, false
	}
	if m.Minor, err = strconv.Atoi(min); err != nil {
		return Mount{}, false
	}
	m.Root = unescapeOctal(f[3])
	m.Point = unescapeOctal(f[4])
	m.Options = f[5]
	if sep > 6 {
		m.Optional = append([]string(nil), f[6:sep]...)
	}
	m.FSType = f[sep+1]
	m.Source = unescapeOctal(f[sep+2])
	if len(f) > sep+3 {
		m.Super = f[sep+3]
	}
	return m, true
}

// unescapeOctal changes each escape \NNN (three octal digits, \000 to \377) to its byte.
func unescapeOctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] >= '0' && s[i+1] <= '3' && isOctal(s[i+2]) && isOctal(s[i+3]) {
			sb.WriteByte((s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0'))
			i += 3
			continue
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

func isOctal(c byte) bool { return c >= '0' && c <= '7' }

// FixedMountPoints chooses the mount points that count as fixed drives on Linux. The source of a mount point
// must be a block device (/dev/...), and its file system type must not be squashfs. A mount point at or below a
// folder of the set system (for example /boot and /boot/efi) is left out, but "/" always stays. A mount point
// that comes twice stays one time. It is a pure function: the real environment gives it the text of
// /proc/self/mountinfo and its layout.
func FixedMountPoints(mounts []Mount, l Layout) []string {
	st := StyleOf(Linux)
	system := l.Set(SetSystem)
	var out []string
	seen := map[string]bool{}
	for _, m := range mounts {
		if !strings.HasPrefix(m.Source, "/dev/") || m.FSType == "squashfs" || m.Point == "" {
			continue
		}
		k := st.Key(m.Point)
		if seen[k] {
			continue
		}
		seen[k] = true
		if !st.IsRoot(m.Point) {
			below := false
			for _, s := range system {
				if st.Within(m.Point, s) {
					below = true
					break
				}
			}
			if below {
				continue
			}
		}
		out = append(out, m.Point)
	}
	return out
}
