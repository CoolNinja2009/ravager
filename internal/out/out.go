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
	ID          string   `json:"id"`
	Path        string   `json:"path"`
	Kind        string   `json:"kind"`
	Size        int64    `json:"size"`
	Files       int64    `json:"files"`
	Group       string   `json:"group"`
	Category    string   `json:"category"`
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
}

// Candidate is one item that the user can get back.
type Candidate struct {
	Head
	Detail
}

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
	ElapsedMS   int64 `json:"elapsed_ms"`
	Skipped     int   `json:"skipped"`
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
}

// RuleLine describes one rule in the output of the rules command.
type RuleLine struct {
	Head
	ID          string   `json:"id"`
	App         string   `json:"app"`
	Category    string   `json:"category"`
	Group       string   `json:"group"`
	Regenerable bool     `json:"regenerable"`
	Paths       []string `json:"paths"`
	Running     []string `json:"running"`
	MinAgeDays  int      `json:"min_age_days"`
	Note        string   `json:"note"`
	Source      string   `json:"source"`
}

// DetectorLine describes one project detector.
type DetectorLine struct {
	Head
	ID       string   `json:"id"`
	App      string   `json:"app"`
	Category string   `json:"category"`
	Group    string   `json:"group"`
	Markers  []string `json:"markers"`
	Dirs     []string `json:"dirs"`
	Deep     []string `json:"deep"`
	Proof    string   `json:"proof"`
	Under    string   `json:"under"`
	Note     string   `json:"note"`
	Source   string   `json:"source"`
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

// NewHead makes the head of a line.
func NewHead(t string) Head { return Head{V: Version, Type: t} }

// JSON writes one JSON object on each line.
type JSON struct {
	mu     sync.Mutex
	enc    *json.Encoder
	err    error
	onFail func()
}

// NewJSON makes a JSON lines writer. The function onFail runs one time when a write fails (the host closed
// the pipe), so the scan can stop. It can be nil.
func NewJSON(w io.Writer, onFail func()) *JSON {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &JSON{enc: enc, onFail: onFail}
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
func (j *JSON) Hello(h Hello) { h.Head = NewHead("hello"); j.Line(h) }

// Progress writes a progress line.
func (j *JSON) Progress(p Progress) {
	p.Head = NewHead("progress")
	p.Path = env.Short(p.Path)
	j.Line(p)
}

// Candidate writes a candidate line.
func (j *JSON) Candidate(c Candidate) {
	c.Head = NewHead("candidate")
	c.Path = env.Short(c.Path)
	if c.Reasons == nil {
		c.Reasons = []string{}
	}
	if c.BlockedBy == nil {
		c.BlockedBy = []string{}
	}
	j.Line(c)
}

// Skipped writes a skipped line.
func (j *JSON) Skipped(s Skipped) { s.Head = NewHead("skipped"); s.Path = env.Short(s.Path); j.Line(s) }

// Done writes the last line.
func (j *JSON) Done(d Done) { d.Head = NewHead("done"); j.Line(d) }

// Table collects the candidates and writes a table for people when the scan is done.
type Table struct {
	mu      sync.Mutex
	w       io.Writer
	errw    io.Writer
	items   []Candidate
	skipped []Skipped
}

// NewTable makes a table writer. Notes for people go to errw.
func NewTable(w, errw io.Writer) *Table { return &Table{w: w, errw: errw} }

// Hello writes nothing.
func (t *Table) Hello(Hello) {}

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
	tw := tabwriter.NewWriter(t.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SIZE\tGROUP\tCATEGORY\tRULE\tPATH")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", HumanSize(r.size), r.group, r.category, r.rule, r.path)
	}
	tw.Flush()
	fmt.Fprintf(t.w, "\n%d items. Safe: %s. Review: %s. Time: %.1f s.\n", d.Candidates,
		HumanSize(d.BytesSafe), HumanSize(d.BytesReview), float64(d.ElapsedMS)/1000)
	if d.Skipped > 0 {
		fmt.Fprintf(t.errw, "%d folders were not read. Use --json to see which.\n", d.Skipped)
	}
}

type row struct {
	size                        int64
	group, category, rule, path string
}

// rows makes one row for each candidate. Candidates of one project make one row: the project folder, the
// number of folders, the total size and the most cautious group (review is more cautious than safe).
func (t *Table) rows() []row {
	var rows []row
	byProject := map[string]int{}
	count := map[string]int{}
	for _, c := range t.items {
		if c.Project == "" {
			rows = append(rows, row{c.Size, c.Group, c.Category, c.Rule, env.Short(c.Path)})
			continue
		}
		k := env.Key(c.Project)
		i, ok := byProject[k]
		if !ok {
			byProject[k] = len(rows)
			rows = append(rows, row{0, c.Group, c.Category, "", env.Short(c.Project)})
			i = len(rows) - 1
		}
		count[k]++
		rows[i].size += c.Size
		if c.Group == "review" {
			rows[i].group = "review"
		}
	}
	for k, i := range byProject {
		if count[k] == 1 {
			rows[i].rule = "1 folder"
		} else {
			rows[i].rule = fmt.Sprintf("%d folders", count[k])
		}
	}
	return rows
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
		return
	}
	d := e.Item
	fmt.Fprintf(w, "Group:     %s\nCategory:  %s\nRule:      %s\nSize:      %s in %d files\n",
		d.Group, d.Category, d.Rule, HumanSize(d.Size), d.Files)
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
