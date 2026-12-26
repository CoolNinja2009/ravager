package out

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"text/tabwriter"

	"ravager/internal/env"
)

// The results of an item of clean.
const (
	ResultCleaned    = "cleaned"
	ResultWouldClean = "would_clean"
	ResultKept       = "kept"
)

// CleanLine is the line of one item of clean (type "clean").
type CleanLine struct {
	Head
	ID   string `json:"id"`
	Path string `json:"path"`
	// Kind, Size, Group and Rule come from the evaluation at clean time. When the item was kept before the
	// evaluation, they come from the line of the file (Size is then 0).
	Kind   string `json:"kind,omitempty"`
	Size   int64  `json:"size"`
	Group  string `json:"group,omitempty"`
	Rule   string `json:"rule,omitempty"`
	Result string `json:"result"` // cleaned, would_clean or kept
	// Why is the code of a kept item.
	Why       string   `json:"why,omitempty"`
	BlockedBy []string `json:"blocked_by"`
	// Error has details for people (for example the HRESULT of Windows).
	Error string `json:"error,omitempty"`
	// Folded is the number of parts that the fold renamed into .ravager-long before the move (or would
	// rename, in a dry run). After a restore from the bin, "ravager unfold <path>" puts them back.
	Folded int `json:"folded,omitempty"`
	// Deleted is true for an item that was deleted permanently (or would be, in a dry run): --delete-safe.
	// There is no bin_path. Error is set when a part of the item is still in the bin.
	Deleted bool `json:"deleted,omitempty"`
	// Left is the bytes that stayed because programs have the files open. Size is then what went.
	Left int64 `json:"left,omitempty"`
	// BinPath is the path of the item in the bin (the Recycle Bin or the Trash), when the bin tells it.
	BinPath string `json:"bin_path,omitempty"`
}

// CleanError is the line that stops a clean run (type "error"): the check after a move failed.
type CleanError struct {
	Head
	Path  string `json:"path"`
	Why   string `json:"why"`
	Error string `json:"error"`
}

// CleanDone is the last line of clean (type "done").
type CleanDone struct {
	Head
	DryRun          bool  `json:"dry_run"`
	Cleaned         int   `json:"cleaned"`
	WouldClean      int   `json:"would_clean"`
	Kept            int   `json:"kept"`
	BytesCleaned    int64 `json:"bytes_cleaned"`
	BytesWouldClean int64 `json:"bytes_would_clean"`
	BytesKept       int64 `json:"bytes_kept"`
	// Stopped is true when an error line stopped the run. The items after it were not processed.
	Stopped   bool  `json:"stopped"`
	ElapsedMS int64 `json:"elapsed_ms"`
}

// CleanSink receives the results of clean.
type CleanSink interface {
	Hello(Hello)
	CleanItem(CleanLine)
	CleanError(CleanError)
	CleanDone(CleanDone)
}

// CleanItem writes the line of an item.
func (j *JSON) CleanItem(c CleanLine) {
	c.Head = NewHead("clean")
	c.Path = j.short(c.Path)
	c.BinPath = j.short(c.BinPath)
	if c.BlockedBy == nil {
		c.BlockedBy = []string{}
	}
	j.Line(c)
}

// CleanError writes the error line.
func (j *JSON) CleanError(c CleanError) {
	c.Head = NewHead("error")
	c.Path = j.short(c.Path)
	j.Line(c)
}

// CleanDone writes the last line of clean.
func (j *JSON) CleanDone(d CleanDone) { d.Head = NewHead("done"); j.Line(d) }

// CleanTable writes the result of clean for people.
type CleanTable struct {
	mu    sync.Mutex
	w     io.Writer
	errw  io.Writer
	items []CleanLine
	os    env.OS // the system of the bin: the hello line sets it, the default is the host
}

// NewCleanTable makes the writer. Errors go to errw at once.
func NewCleanTable(w, errw io.Writer) *CleanTable { return &CleanTable{w: w, errw: errw, os: env.Host} }

// Hello writes nothing. It keeps the system of the line for the name of the bin.
func (t *CleanTable) Hello(h Hello) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if h.OS != "" {
		t.os = env.OS(h.OS)
	}
}

// CleanItem keeps the line for the table.
func (t *CleanTable) CleanItem(c CleanLine) {
	t.mu.Lock()
	t.items = append(t.items, c)
	t.mu.Unlock()
}

// CleanError writes the error.
func (t *CleanTable) CleanError(c CleanError) {
	fmt.Fprintf(t.errw, "STOPPED: %s: %s: %s\n", env.Short(c.Path), c.Why, c.Error)
}

// CleanDone writes the table in the order of the items, and a summary.
func (t *CleanTable) CleanDone(d CleanDone) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tw := tabwriter.NewWriter(t.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "RESULT\tSIZE\tGROUP\tRULE\tPATH\tWHY")
	for _, c := range t.items {
		why := c.Why
		if len(c.BlockedBy) > 0 {
			why += " (" + strings.Join(c.BlockedBy, ", ") + ")"
		}
		if c.Folded > 0 {
			why = strings.TrimSpace(why + fmt.Sprintf(" (folded: %d parts)", c.Folded))
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", c.Result, HumanSize(c.Size), c.Group, c.Rule, env.StyleOf(t.os).Short(c.Path), why)
	}
	tw.Flush()
	if d.DryRun {
		fmt.Fprintf(t.w, "\nDry run: nothing was changed. Would move %d items (%s) to the %s. Kept: %d items.\n",
			d.WouldClean, HumanSize(d.BytesWouldClean), BinName(t.os), d.Kept)
	} else {
		fmt.Fprintf(t.w, "\nMoved %d items (%s) to the %s. Kept: %d items.\n", d.Cleaned, HumanSize(d.BytesCleaned), BinName(t.os), d.Kept)
	}
	if d.Stopped {
		fmt.Fprintln(t.w, "The run stopped after an error. The items after it were not processed.")
	}
	for _, c := range t.items {
		if c.Folded > 0 && c.Result == ResultCleaned {
			fmt.Fprintf(t.w, "Some items were folded because their paths are too long for the %s. If you restore such an item, run \"ravager unfold <folder>\" on it.\n", BinName(t.os))
			break
		}
	}
}
