// Package feedback keeps the decisions of the user in the file feedback.jsonl of the data folder (DESIGN.md
// section 9.5). A line says keep, clean, keep-always or forget for one path. The last line for a path wins.
//
// The package has two jobs. It makes counts for each rule, app, category and parent folder: the engine gives
// them to the tree model as inputs. It also keeps the exclusion list: a path with the last decision keep-always
// is never a candidate.
//
// The code has no build tag. The path style of the system comes from env.StyleOf, so a test on one host checks
// the three systems. This package is the only one that opens a file with O_APPEND (internal/archtest).
package feedback

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ravager/internal/env"
)

// FileName is the name of the file in the data folder.
const FileName = "feedback.jsonl"

// Version is the version of the line format.
const Version = 1

// The decisions.
const (
	Keep       = "keep"
	Clean      = "clean"
	KeepAlways = "keep-always"
	Forget     = "forget"
)

// ValidDecision tells if a text is one of the four decisions.
func ValidDecision(s string) bool {
	switch s {
	case Keep, Clean, KeepAlways, Forget:
		return true
	}
	return false
}

// Line is one line of the file.
type Line struct {
	V        int    `json:"v"`
	Time     string `json:"time"`
	Decision string `json:"decision"`
	Path     string `json:"path"`
	Rule     string `json:"rule,omitempty"`
	App      string `json:"app,omitempty"`
	Category string `json:"category,omitempty"`
	Group    string `json:"group,omitempty"`
}

// Pair is a count of Keep and Clean decisions.
type Pair struct{ Keep, Clean int }

// Book is the content of the file. A nil *Book is valid and empty: each method works on it.
type Book struct {
	// Bad is the number of lines that Load skipped (not valid JSON, another version, an unknown decision or no path).
	Bad int

	style env.Style
	// last has the last keep, clean or keep-always line of each path, by the style key of the path.
	last map[string]Line
	// excl has the paths with the exclusion list state keep-always, sorted by lower case key.
	excl []exclEntry

	rule, app, category, parent map[string]Pair
}

type exclEntry struct {
	key  string // lower case style key
	line Line
}

// empty makes a book with no line.
func empty(system env.OS) *Book {
	return &Book{style: env.StyleOf(system), last: map[string]Line{}}
}

// Load reads the lines of a file. A line that is not valid is skipped and counted in Book.Bad. The last line can
// miss the newline: it counts when it is valid.
func Load(r io.Reader, system env.OS) (*Book, error) {
	b := empty(system)
	br := bufio.NewReader(r)
	var lines []Line
	for {
		raw, err := br.ReadBytes('\n')
		if text := bytes.TrimSpace(raw); len(text) > 0 {
			// A BOM can only be at the start of the file. Accept it, because an editor can add it.
			text = bytes.TrimPrefix(text, []byte("\xef\xbb\xbf"))
			var l Line
			if json.Unmarshal(text, &l) != nil || l.V != Version || !ValidDecision(l.Decision) || l.Path == "" {
				b.Bad++
			} else {
				lines = append(lines, l)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
	}
	b.build(lines)
	return b, nil
}

// LoadFile reads the file of the data folder of an environment. A missing file, or an environment with no data
// folder, gives an empty book and no error. A file that is a link or a folder is an error.
func LoadFile(e env.Env) (*Book, error) {
	b := empty(e.OS())
	p := filePath(e)
	if p == "" {
		return b, nil
	}
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return b, nil
		}
		return nil, err
	}
	if fi.Mode().Type() != 0 {
		return nil, fmt.Errorf("%s is not a plain file", p)
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Load(f, e.OS())
}

// filePath gives the path of the file, or an empty text when the environment has no data folder.
func filePath(e env.Env) string {
	dir := e.Folder(env.DataDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, FileName)
}

// build makes the counts and the exclusion list. Only the last line of a path counts.
func (b *Book) build(lines []Line) {
	st := b.style
	excl := map[string]exclEntry{}
	for _, l := range lines {
		key := st.Key(l.Path)
		if l.Decision != Forget {
			b.last[key] = l
		}
		// The exclusion list ignores the case on each system (a protective list, DESIGN.md section 13.3).
		ek := strings.ToLower(key)
		switch l.Decision {
		case KeepAlways:
			excl[ek] = exclEntry{ek, l}
		case Forget:
			delete(excl, ek)
		}
	}
	for _, e := range excl {
		b.excl = append(b.excl, e)
	}
	sort.Slice(b.excl, func(i, k int) bool { return b.excl[i].key < b.excl[k].key })

	b.rule, b.app = map[string]Pair{}, map[string]Pair{}
	b.category, b.parent = map[string]Pair{}, map[string]Pair{}
	for _, l := range b.last {
		add := func(m map[string]Pair, k string) {
			if k == "" {
				return
			}
			p := m[k]
			if l.Decision == Clean {
				p.Clean++
			} else {
				p.Keep++ // keep and keep-always
			}
			m[k] = p
		}
		add(b.rule, l.Rule)
		add(b.app, strings.ToLower(l.App))
		add(b.category, l.Category)
		add(b.parent, st.Key(st.Dir(l.Path)))
	}
}

// Counts gives the counts for a rule id, an app name, a category and a parent folder, in this order. An empty
// key gives {0, 0}. The app is compared in lower case. The parent folder is compared by the style key of the
// system, so the case is important on Linux only.
func (b *Book) Counts(rule, app, category, parent string) [4]Pair {
	var c [4]Pair
	if b == nil {
		return c
	}
	if rule != "" {
		c[0] = b.rule[rule]
	}
	if app != "" {
		c[1] = b.app[strings.ToLower(app)]
	}
	if category != "" {
		c[2] = b.category[category]
	}
	if parent != "" {
		c[3] = b.parent[b.style.Key(parent)]
	}
	return c
}

// Excluded tells if a path is on the exclusion list or is inside a path on it. It gives the path of the list.
func (b *Book) Excluded(path string) (string, bool) {
	if b == nil || len(b.excl) == 0 {
		return "", false
	}
	k := strings.ToLower(b.style.Key(path))
	for _, e := range b.excl {
		if b.style.Within(k, e.key) {
			return e.line.Path, true
		}
	}
	return "", false
}

// ContainsExcluded tells if a path on the exclusion list is strictly inside a path. It gives the path of the list.
func (b *Book) ContainsExcluded(path string) (string, bool) {
	if b == nil || len(b.excl) == 0 {
		return "", false
	}
	k := strings.ToLower(b.style.Key(path))
	for _, e := range b.excl {
		if b.style.Strictly(e.key, k) {
			return e.line.Path, true
		}
	}
	return "", false
}

// Listed tells if the path itself (not a path inside it) is on the exclusion list.
func (b *Book) Listed(path string) bool {
	if b == nil {
		return false
	}
	k := strings.ToLower(b.style.Key(path))
	for _, e := range b.excl {
		if e.key == k {
			return true
		}
	}
	return false
}

// Exclusions gives the lines of the exclusion list, sorted by path.
func (b *Book) Exclusions() []Line {
	if b == nil {
		return nil
	}
	out := make([]Line, 0, len(b.excl))
	for _, e := range b.excl {
		out = append(out, e.line)
	}
	return out
}

// Append writes one line to the file of the data folder. It makes the folder when it is missing. It refuses a
// file that is a link, a reparse point or a folder. The line has the version, and the time of the environment when
// the line has none. The file opens with O_APPEND and the mode 0o600, and the line goes in one write.
func Append(e env.Env, l Line) error {
	if !ValidDecision(l.Decision) {
		return fmt.Errorf("feedback: %q is not a decision", l.Decision)
	}
	if l.Path == "" {
		return errors.New("feedback: the line has no path")
	}
	p := filePath(e)
	if p == "" {
		return errors.New("feedback: the environment has no data folder")
	}
	l.V = Version
	if l.Time == "" {
		l.Time = e.Now().UTC().Format(time.RFC3339)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(l); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data := buf.Bytes()
	fi, err := os.Lstat(p)
	switch {
	case err == nil:
		if fi.Mode().Type() != 0 {
			return fmt.Errorf("feedback: %s is not a plain file", p)
		}
		// A last line without a newline (a write that stopped) must not join the new line.
		if fi.Size() > 0 && !endsWithNewline(p, fi.Size()) {
			data = append([]byte("\n"), data...)
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// endsWithNewline reads the last byte of a file. A read error counts as "yes": the append then writes the line
// as it is.
func endsWithNewline(p string, size int64) bool {
	f, err := os.Open(p)
	if err != nil {
		return true
	}
	defer f.Close()
	var one [1]byte
	if _, err := f.ReadAt(one[:], size-1); err != nil {
		return true
	}
	return one[0] == '\n'
}
