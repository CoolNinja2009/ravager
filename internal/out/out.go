// Package out writes the results of the program. The JSON writer makes one JSON object on each line
// (format version 1, see DESIGN.md section 7). The text writer makes a table for people.
package out

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"

	"ravager/internal/env"
)

// Version is the version of the output format.
const Version = 1

// Head starts each JSON object.
type Head struct {
	V    int    `json:"v"`
	Type string `json:"type"`
}

// Hello is the first line of a scan.
type Hello struct {
	Head
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Rules   string `json:"rules"`
	Models  string `json:"models"`
	// OS is the system of the program: windows, darwin or linux.
	OS string `json:"os"`
}

// Progress tells how far the scan is.
type Progress struct {
	Head
	Dirs  int64  `json:"dirs"`
	Files int64  `json:"files"`
	Bytes int64  `json:"bytes"`
	Path  string `json:"path"`
}

// Detail has the fields of an item. A candidate line and an explain line use it.
type Detail struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Files    int64  `json:"files"`
	Group    string `json:"group"`
	Category string `json:"category"`
	// Level is the lowest clean level that includes the item (DESIGN.md section 6).
	Level       string   `json:"level"`
	App         string   `json:"app"`
	Rule        string   `json:"rule"`
	Regenerable bool     `json:"regenerable"`
	Reasons     []string `json:"reasons"`
	Text        string   `json:"text"`
	NewestWrite string   `json:"newest_write"`
	LastUsed    string   `json:"last_used"`
	ScoreSafe   float64  `json:"score_safe"`
	ScoreWant   float64  `json:"score_want"`
	BlockedBy   []string `json:"blocked_by"`
	// Project is the project folder (the folder with the marker) of a candidate from a project detector.
	Project string `json:"project,omitempty"`
	// Shared is the allocated bytes of files that a hard link outside the folder keeps alive. They are not in
	// Size, because a clean does not give them back.
	Shared int64 `json:"shared,omitempty"`
}

// Candidate is one item that the user can get back.
type Candidate struct {
	Head
	Detail
}

// The why codes of a skipped line (DESIGN.md sections 5 and 13.6). reparse and mount are expected and do not
// change the exit code. denied and error do.
const (
	WhyReparse = "reparse" // a link or a reparse point that the scan did not follow
	WhyMount   = "mount"   // the root of another file system below a scanned folder (macOS and Linux)
	WhyDenied  = "denied"
	WhyError   = "error"
)

// Skipped tells that the scan did not read a folder.
type Skipped struct {
	Head
	Path  string `json:"path"`
	Why   string `json:"why"`
	Error string `json:"error,omitempty"`
}

// Done is the last line of a scan.
type Done struct {
	Head
	Candidates  int   `json:"candidates"`
	BytesSafe   int64 `json:"bytes_safe"`
	BytesReview int64 `json:"bytes_review"`
	// BytesBlocked is the size of the candidates that a running process blocks. They are in BytesSafe or
	// BytesReview too.
	BytesBlocked int64 `json:"bytes_blocked"`
	ElapsedMS    int64 `json:"elapsed_ms"`
	Skipped      int   `json:"skipped"`
}

// Explain is the answer of the explain command.
type Explain struct {
	Head
	Path      string  `json:"path"`
	Exists    bool    `json:"exists"`
	Candidate bool    `json:"candidate"`
	Protected bool    `json:"protected"`
	Why       string  `json:"why"`
	Item      *Detail `json:"item,omitempty"`
	// Evidence is the evidence name of an installed app that matched (why app_installed).
	Evidence string `json:"evidence,omitempty"`
}

// RuleLine describes one rule in the output of the rules command.
type RuleLine struct {
	Head
	ID          string   `json:"id"`
	App         string   `json:"app"`
	Category    string   `json:"category"`
	Group       string   `json:"group"`
	Level       string   `json:"level"`
	Regenerable bool     `json:"regenerable"`
	Paths       []string `json:"paths"`
	Running     []string `json:"running"`
	MinAgeDays  int      `json:"min_age_days"`
	Note        string   `json:"note"`
	Source      string   `json:"source"`
	Links       bool     `json:"links,omitempty"`
	RunningApp  bool     `json:"running_app,omitempty"`
}

// DetectorLine describes one project detector.
type DetectorLine struct {
	Head
	ID       string   `json:"id"`
	App      string   `json:"app"`
	Category string   `json:"category"`
	Group    string   `json:"group"`
	Level    string   `json:"level"`
	Markers  []string `json:"markers"`
	Dirs     []string `json:"dirs"`
	Deep     []string `json:"deep"`
	Proof    string   `json:"proof"`
	Under    string   `json:"under"`
	Note     string   `json:"note"`
	Source   string   `json:"source"`
	Links    bool     `json:"links,omitempty"`
}

// BuiltinLine describes one built-in detector (orphan, stale, old-installer) with its thresholds.
type BuiltinLine struct {
	Head
	ID       string           `json:"id"`
	Category string           `json:"category"`
	Group    string           `json:"group"`
	Places   []string         `json:"places"`
	Limits   map[string]int64 `json:"limits"`
	Note     string           `json:"note"`
}

// RulesHead is the first line of the output of the rules command.
type RulesHead struct {
	Head
	Rules     string `json:"rules"`
	RuleCount int    `json:"rule_count"`
	Detectors int    `json:"detector_count"`
}

// Sink receives the results of a scan.
type Sink interface {
	Hello(Hello)
	Progress(Progress)
	Candidate(Candidate)
	Skipped(Skipped)
	Done(Done)
}

// BinName gives the name of the bin of a system for the text for people: "Recycle Bin" on Windows, "Trash" on
// macOS and Linux.
func BinName(os env.OS) string {
	if os == env.Windows {
		return "Recycle Bin"
	}
	return "Trash"
}

// NewHead makes the head of a line.
func NewHead(t string) Head { return Head{V: Version, Type: t} }

// JSON writes one JSON object on each line.
type JSON struct {
	mu     sync.Mutex
	os     env.OS // the system of the paths: the hello line sets it, the default is the host
	enc    *json.Encoder
	err    error
	onFail func()
}

// NewJSON makes a JSON lines writer. The function onFail runs one time when a write fails (the host closed
// the pipe), so the scan can stop. It can be nil.
func NewJSON(w io.Writer, onFail func()) *JSON {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &JSON{enc: enc, onFail: onFail, os: env.Host}
}

// Line writes any object as one line.
func (j *JSON) Line(v any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.err != nil {
		return
	}
	if err := j.enc.Encode(v); err != nil {
		j.err = err
		if j.onFail != nil {
			j.onFail()
		}
	}
}

// Err returns the first write error.
func (j *JSON) Err() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.err
}

// Hello writes the hello line.
func (j *JSON) Hello(h Hello) {
	h.Head = NewHead("hello")
	if h.OS != "" {
		j.mu.Lock()
		j.os = env.OS(h.OS)
		j.mu.Unlock()
	}
	j.Line(h)
}

// short removes the prefix of long paths in the style of the system of the writer.
func (j *JSON) short(p string) string {
	j.mu.Lock()
	st := env.StyleOf(j.os)
	j.mu.Unlock()
	return st.Short(p)
}

// Progress writes a progress line.
func (j *JSON) Progress(p Progress) {
	p.Head = NewHead("progress")
	p.Path = j.short(p.Path)
	j.Line(p)
}

// Candidate writes a candidate line.
func (j *JSON) Candidate(c Candidate) {
	c.Head = NewHead("candidate")
	c.Path = j.short(c.Path)
	if c.Reasons == nil {
		c.Reasons = []string{}
	}
	if c.BlockedBy == nil {
		c.BlockedBy = []string{}
	}
	j.Line(c)
}

// Skipped writes a skipped line.
func (j *JSON) Skipped(s Skipped) { s.Head = NewHead("skipped"); s.Path = j.short(s.Path); j.Line(s) }

// Done writes the last line.
func (j *JSON) Done(d Done) { d.Head = NewHead("done"); j.Line(d) }

// Table collects the candidates and writes a table for people when the scan is done.
type Table struct {
	mu      sync.Mutex
	os      env.OS // the system of the paths: the hello line sets it, the default is the host
	w       io.Writer
	errw    io.Writer
	items   []Candidate
	skipped []Skipped
}

// NewTable makes a table writer. Notes for people go to errw.
func NewTable(w, errw io.Writer) *Table { return NewTableFor(w, errw, env.Host) }

// NewTableFor makes a table writer for the paths of a system.
func NewTableFor(w, errw io.Writer, os env.OS) *Table { return &Table{w: w, errw: errw, os: os} }

// Hello writes nothing. It keeps the system of the line for the paths.
func (t *Table) Hello(h Hello) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if h.OS != "" {
		t.os = env.OS(h.OS)
	}
}

// Progress writes nothing.
func (t *Table) Progress(Progress) {}

// Candidate keeps the candidate for the table.
func (t *Table) Candidate(c Candidate) {
	t.mu.Lock()
	t.items = append(t.items, c)
	t.mu.Unlock()
}

// Skipped keeps the skipped folder for the notes.
func (t *Table) Skipped(s Skipped) {
	t.mu.Lock()
	t.skipped = append(t.skipped, s)
	t.mu.Unlock()
}

// Done writes the table, sorted by size.
func (t *Table) Done(d Done) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rows := t.rows()
	sort.SliceStable(rows, func(i, k int) bool { return rows[i].size > rows[k].size })
	blocked := false
	for _, r := range rows {
		if len(r.blocked) > 0 {
			blocked = true
		}
	}
	tw := tabwriter.NewWriter(t.w, 0, 0, 2, ' ', 0)
	head := "SIZE\tGROUP\tCATEGORY\tRULE\tPATH"
	if blocked {
		head += "\tBLOCKED BY"
	}
	fmt.Fprintln(tw, head)
	for _, r := range rows {
		line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s", HumanSize(r.size), r.group, r.category, r.rule, r.path)
		if blocked {
			line += "\t" + strings.Join(r.blocked, ", ")
		}
		fmt.Fprintln(tw, line)
	}
	tw.Flush()
	fmt.Fprintf(t.w, "\n%d items. Safe: %s. Review: %s. Time: %.1f s.\n", d.Candidates,
		HumanSize(d.BytesSafe), HumanSize(d.BytesReview), float64(d.ElapsedMS)/1000)
	if d.BytesBlocked > 0 {
		fmt.Fprintf(t.w, "Blocked by a process that runs now: %s.\n", HumanSize(d.BytesBlocked))
	}
	unread, links, mounts := 0, 0, 0
	for _, s := range t.skipped {
		switch s.Why {
		case WhyReparse:
			links++
		case WhyMount:
			mounts++
		default:
			unread++
		}
	}
	if unread > 0 {
		fmt.Fprintf(t.errw, "%d folders could not be read. Use --json to see which.\n", unread)
	}
	if links > 0 {
		fmt.Fprintf(t.errw, "%d links (junctions and symbolic links) were not followed.\n", links)
	}
	if mounts > 0 {
		fmt.Fprintf(t.errw, "%d mount points (other file systems) were not entered.\n", mounts)
	}
}

type row struct {
	size                        int64
	group, category, rule, path string
	blocked                     []string // the union of the process names
}

// rows makes the rows of the table. Candidates of one project make one row when there are two or more: the
// project folder, the total size, the detector ids and the number of folders. Candidates with no project that
// have the same parent folder, the same app and the same group also make one row when there are two or more.
// A file and an item with no app are never joined. All other candidates have one row each. The group of a joined row is the most cautious one.
func (t *Table) rows() []row {
	type bucket struct {
		items []Candidate
		path  string // the project folder or the parent folder
		proj  bool
	}
	st := env.StyleOf(t.os)
	var order []string
	buckets := map[string]*bucket{}
	for _, c := range t.items {
		var key, path string
		proj := c.Project != ""
		switch {
		case proj:
			key, path = "p|"+st.Key(c.Project), st.Short(c.Project)
		case c.Kind == "file" || c.App == "":
			// A file, or an item with no app (a stale entry): one row each.
			key, path = "c|"+st.Key(c.Path), st.Short(c.Path)
		default:
			parent := st.Dir(st.Short(c.Path))
			key = "d|" + st.Key(parent) + "|" + strings.ToLower(c.App) + "|" + c.Group
			path = parent
		}
		if buckets[key] == nil {
			buckets[key] = &bucket{path: path, proj: proj}
			order = append(order, key)
		}
		buckets[key].items = append(buckets[key].items, c)
	}
	var rows []row
	for _, k := range order {
		bk := buckets[k]
		if len(bk.items) == 1 {
			c := bk.items[0]
			rows = append(rows, row{c.Size, c.Group, c.Category, c.Rule, st.Short(c.Path), union(nil, c.BlockedBy)})
			continue
		}
		r := row{group: bk.items[0].Group, category: bk.items[0].Category, path: bk.path}
		ids := map[string]bool{}
		for _, c := range bk.items {
			r.size += c.Size
			if c.Group == "review" {
				r.group = "review"
			}
			ids[c.Rule] = true
			r.blocked = union(r.blocked, c.BlockedBy)
		}
		var list []string
		for id := range ids {
			list = append(list, id)
		}
		sort.Strings(list)
		switch {
		case !bk.proj && len(list) == 1:
			r.rule = list[0]
		case !bk.proj:
			r.rule = bk.items[0].App
		case len(list) > 2:
			r.rule = list[0] + "+" + list[1] + "..."
		default:
			r.rule = strings.Join(list, "+")
		}
		r.rule += fmt.Sprintf(" (%d folders)", len(bk.items))
		rows = append(rows, r)
	}
	return rows
}

// union adds the names of b to a that a does not have (case not important) and sorts the result.
func union(a, b []string) []string {
	for _, n := range b {
		found := false
		for _, x := range a {
			if strings.EqualFold(x, n) {
				found = true
				break
			}
		}
		if !found {
			a = append(a, n)
		}
	}
	sort.Slice(a, func(i, k int) bool { return strings.ToLower(a[i]) < strings.ToLower(a[k]) })
	return a
}

// HumanSize writes a size in bytes in a short form.
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// PrintExplain writes an explain answer for people.
func PrintExplain(w io.Writer, e Explain) {
	fmt.Fprintf(w, "Path:      %s\n", env.Short(e.Path))
	fmt.Fprintf(w, "Exists:    %v\n", e.Exists)
	fmt.Fprintf(w, "Candidate: %v\n", e.Candidate)
	if e.Protected {
		fmt.Fprintf(w, "Protected: yes (%s)\n", e.Why)
		return
	}
	if e.Item == nil {
		fmt.Fprintf(w, "Why not:   %s\n", e.Why)
		if e.Evidence != "" {
			fmt.Fprintf(w, "Installed: %s\n", e.Evidence)
		}
		return
	}
	d := e.Item
	fmt.Fprintf(w, "Kind:      %s\nGroup:     %s\nCategory:  %s\nRule:      %s\nSize:      %s in %d files\n",
		d.Kind, d.Group, d.Category, d.Rule, HumanSize(d.Size), d.Files)
	if d.Shared > 0 {
		fmt.Fprintf(w, "Shared:    %s (hard links outside the folder keep these files)\n", HumanSize(d.Shared))
	}
	fmt.Fprintf(w, "Last used: %s\n", d.LastUsed)
	if len(d.BlockedBy) > 0 {
		fmt.Fprintf(w, "Blocked:   %s runs now\n", strings.Join(d.BlockedBy, ", "))
	}
	fmt.Fprintf(w, "Scores:    safe %.2f, want %.2f\nReasons:   %s\n%s\n", d.ScoreSafe, d.ScoreWant,
		strings.Join(d.Reasons, ", "), d.Text)
}

// Discard is a sink that drops everything.
type Discard struct{}

// Hello drops the line.
func (Discard) Hello(Hello) {}

// Progress drops the line.
func (Discard) Progress(Progress) {}

// Candidate drops the line.
func (Discard) Candidate(Candidate) {}

// Skipped drops the line.
func (Discard) Skipped(Skipped) {}

// Done drops the line.
func (Discard) Done(Done) {}
