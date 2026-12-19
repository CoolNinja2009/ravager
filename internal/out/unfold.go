package out

import (
	"fmt"
	"io"

	"ravager/internal/env"
)

// UnfoldPart is the line of one part of unfold (type "part").
type UnfoldPart struct {
	Head
	N      int    `json:"n"`
	Path   string `json:"path"`   // the original path of the part
	Result string `json:"result"` // restored, kept or in_place
	Why    string `json:"why,omitempty"`
	Error  string `json:"error,omitempty"`
}

// UnfoldDone is the last line of unfold (type "done").
type UnfoldDone struct {
	Head
	Path     string `json:"path"` // the folder
	Parts    int    `json:"parts"`
	Restored int    `json:"restored"`
	Kept     int    `json:"kept"`
	InPlace  int    `json:"in_place"`
	// Removed is true when the manifest and the folder .ravager-long are gone.
	Removed bool `json:"removed"`
	// Ignored tells about a last line of the manifest that was not complete.
	Ignored   string `json:"ignored,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
}

// UnfoldPart writes the line of a part.
func (j *JSON) UnfoldPart(p UnfoldPart) {
	p.Head = NewHead("part")
	p.Path = j.short(p.Path)
	j.Line(p)
}

// UnfoldDone writes the last line of unfold.
func (j *JSON) UnfoldDone(d UnfoldDone) {
	d.Head = NewHead("done")
	d.Path = j.short(d.Path)
	j.Line(d)
}

// PrintUnfold writes the result of unfold for people. os is the system of the paths.
func PrintUnfold(w io.Writer, os env.OS, parts []UnfoldPart, d UnfoldDone) {
	st := env.StyleOf(os)
	for _, p := range parts {
		if p.Result == "kept" {
			fmt.Fprintf(w, "KEPT      part %d: %s (%s) %s\n", p.N, st.Short(p.Path), p.Why, p.Error)
		}
	}
	fmt.Fprintf(w, "%s: %d parts. Put back: %d. Already in place: %d. Kept in %s: %d.\n",
		st.Short(d.Path), d.Parts, d.Restored, d.InPlace, ".ravager-long", d.Kept)
	if d.Ignored != "" {
		fmt.Fprintf(w, "The manifest has a line that is not complete (%s). The fold stopped there, and its part was not moved.\n", d.Ignored)
	}
	if d.Removed {
		fmt.Fprintln(w, "The folder .ravager-long is removed. The folder is as before the clean.")
	} else {
		fmt.Fprintln(w, "The folder .ravager-long stays, because it still has parts. Make each place free, then run unfold again.")
	}
}
