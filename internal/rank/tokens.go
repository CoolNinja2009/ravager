package rank

import (
	"unicode"
	"unicode/utf8"
)

// The sizes of the name network (DESIGN.md section 9.1). train/tokens.py has the same values.
const (
	Buckets  = 4096
	Dim      = 32
	Segments = 6
	Sample   = 32
	NameMax  = 64 // the runes of a normalised name that count
	Shapes   = 12
)

// Classes are the outputs of the name network, in the order of the model.
var Classes = []string{"cache", "build", "log", "temp", "model_data", "user_work", "app_binary", "config", "other"}

// The special runes of a normalised name.
const (
	hexTok  = '\ue000'
	guidTok = '\ue001'
	edge    = '\ue002'
)

// lower makes one rune lower case. U+0130 stays: its lower case has two runes (the Python code keeps such a
// character as it is).
func lower(r rune) rune {
	if r == 0x130 {
		return r
	}
	return unicode.ToLower(r)
}

func isHex(r rune) bool   { return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' }
func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func guidAt(a []rune, i int) bool {
	if i+36 > len(a) {
		return false
	}
	for k := 0; k < 36; k++ {
		c := a[i+k]
		if k == 8 || k == 13 || k == 18 || k == 23 {
			if c != '-' {
				return false
			}
		} else if !isHex(c) {
			return false
		}
	}
	return i+36 == len(a) || !isHex(a[i+36])
}

// Normalize gives the normalised form of a name: lower case, a GUID becomes one rune, a hex run of 8 or more
// with a digit and a letter becomes one rune, a run of 4 or more digits becomes '#'. At most NameMax runes.
func Normalize(name string) []rune {
	a := []rune(name)
	for i := range a {
		a[i] = lower(a[i])
	}
	out := make([]rune, 0, len(a))
	n := len(a)
	for i := 0; i < n; {
		c := a[i]
		if (i == 0 || !isHex(a[i-1])) && guidAt(a, i) {
			out = append(out, guidTok)
			i += 36
			continue
		}
		if isHex(c) && (i == 0 || !isHex(a[i-1])) {
			j := i
			digit, letter := false, false
			for j < n && isHex(a[j]) {
				if isDigit(a[j]) {
					digit = true
				} else {
					letter = true
				}
				j++
			}
			if j-i >= 8 && digit && letter {
				out = append(out, hexTok)
				i = j
				continue
			}
		}
		if isDigit(c) && (i == 0 || !isDigit(a[i-1])) {
			j := i
			for j < n && isDigit(a[j]) {
				j++
			}
			if j-i >= 4 {
				out = append(out, '#')
				i = j
				continue
			}
		}
		out = append(out, c)
		i++
	}
	if len(out) > NameMax {
		out = out[:NameMax]
	}
	return out
}

func fnv32(b []byte) uint32 {
	h := uint32(2166136261)
	for _, x := range b {
		h ^= uint32(x)
		h *= 16777619
	}
	return h
}

// Trigrams gives the bucket of each character trigram of the normalised name, with an edge mark at each end.
func Trigrams(name string) []int {
	return trigramsOf(Normalize(name))
}

func trigramsOf(norm []rune) []int {
	if len(norm) == 0 {
		return nil
	}
	s := make([]rune, 0, len(norm)+2)
	s = append(s, edge)
	s = append(s, norm...)
	s = append(s, edge)
	out := make([]int, 0, len(s)-2)
	var buf [12]byte
	for k := 0; k+3 <= len(s); k++ {
		b := buf[:0]
		for _, r := range s[k : k+3] {
			b = utf8.AppendRune(b, r)
		}
		out = append(out, int(fnv32(b)%Buckets))
	}
	return out
}

// Extension gives the extension of a file name in lower case, without the dot. A name that starts with the
// only dot, ends with a dot, or has an extension of more than 10 runes has none.
func Extension(name string) string {
	a := []rune(name)
	i := -1
	for k := len(a) - 1; k >= 0; k-- {
		if a[k] == '.' {
			i = k
			break
		}
	}
	if i <= 0 || i == len(a)-1 || len(a)-i-1 > 10 {
		return ""
	}
	e := make([]rune, 0, len(a)-i-1)
	for _, r := range a[i+1:] {
		e = append(e, lower(r))
	}
	return string(e)
}

func hasRune(rs []rune, want ...rune) bool {
	for _, r := range rs {
		for _, w := range want {
			if r == w {
				return true
			}
		}
	}
	return false
}

// ShapeFeatures gives the 12 shape features of a folder: segments are all names of the path (PathSegments),
// files is the sample of file names (at most Sample are used).
func ShapeFeatures(segments, files []string) [Shapes]float64 {
	if len(files) > Sample {
		files = files[:Sample]
	}
	var f [Shapes]float64
	base := ""
	if len(segments) > 0 {
		base = segments[len(segments)-1]
	}
	n := float64(len(files))
	share := func(pred func(i int) bool) float64 {
		if len(files) == 0 {
			return 0
		}
		c := 0
		for i := range files {
			if pred(i) {
				c++
			}
		}
		return float64(c) / n
	}
	norm := make([][]rune, len(files))
	for i, fn := range files {
		norm[i] = Normalize(fn)
	}
	exts := map[string]bool{}
	total := 0
	for _, fn := range files {
		total += min(utf8.RuneCountInString(fn), NameMax)
		if e := Extension(fn); e != "" {
			exts[e] = true
		}
	}
	f[0] = float64(min(utf8.RuneCountInString(base), NameMax)) / 32
	if len(files) > 0 {
		f[1] = float64(total) / n / 32
	}
	f[2] = share(func(i int) bool { return hasRune(norm[i], hexTok, guidTok) })
	f[3] = share(func(i int) bool { return Extension(files[i]) == "" })
	f[4] = float64(len(exts)) / 32
	f[5] = share(func(i int) bool { return hasRune(norm[i], '#') })
	f[6] = n / 32
	f[7] = share(func(i int) bool { return len(files[i]) > 0 && files[i][0] == '.' })
	if hasRune(Normalize(base), hexTok, guidTok, '#') {
		f[8] = 1
	}
	f[9] = share(func(i int) bool {
		for _, r := range files[i] {
			if r >= 'A' && r <= 'Z' {
				return true
			}
		}
		return false
	})
	f[10] = share(func(i int) bool {
		for _, r := range files[i] {
			if r >= 0x80 {
				return true
			}
		}
		return false
	})
	f[11] = float64(min(len(segments), 16)) / 16
	return f
}
