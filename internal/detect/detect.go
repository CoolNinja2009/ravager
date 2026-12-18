// Package detect finds the regenerable folders of projects (the project detectors of the rule pack). A
// detector reads the folder listing that the scanner already has. It only checks that files exist: it never
// reads a file.
package detect

import (
	"ravager/internal/env"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

// Anc is the chain of project markers that were seen in the folders above, and in the folder itself.
// The walker passes it down from a folder to its sub folders. It is never changed after it is made.
type Anc struct {
	parent *Anc
	proj   int    // the index of the project in the matcher
	dir    string // the folder with the marker
	marker string // the name of the marker file
}

// Hit is a regenerable folder that a detector found.
type Hit struct {
	Project    *rules.Project
	Name       string // the name of the folder
	Path       string // the full path of the folder
	ProjectDir string // the folder that has the marker
	Marker     string // the name of the marker file
	Proof      string // the name of the proof file, if the detector needs one
}

// Matcher applies the project detectors of a pack.
type Matcher struct {
	projects []rules.Project
	under    []int // the index of the "under" project, or -1
}

// NewMatcher makes a matcher. The pack is checked already, so the references are good.
func NewMatcher(ps []rules.Project) *Matcher {
	m := &Matcher{projects: ps, under: make([]int, len(ps))}
	for i, p := range ps {
		m.under[i] = -1
		for j, q := range ps {
			if p.Under != "" && p.Under == q.ID {
				m.under[i] = j
			}
		}
	}
	return m
}

// has tells if the chain has a marker of project i.
func (a *Anc) has(i int) *Anc {
	for n := a; n != nil; n = n.parent {
		if n.proj == i {
			return n
		}
	}
	return nil
}

// Examine looks at one folder. It returns the regenerable folders in it, and the chain for its sub folders.
func (m *Matcher) Examine(dir string, entries []scan.Entry, anc *Anc) ([]Hit, *Anc) {
	child := anc
	here := make([]string, len(m.projects)) // the marker file of each project in this folder
	for i := range m.projects {
		here[i] = findMarker(m.projects[i].Marker, entries)
	}
	for i := range m.projects {
		if here[i] != "" {
			child = &Anc{parent: child, proj: i, dir: dir, marker: here[i]}
		}
	}
	var hits []Hit
	for i := range m.projects {
		p := &m.projects[i]
		if here[i] != "" && (m.under[i] < 0 || child.has(m.under[i]) != nil) {
			hits = m.matchDirs(hits, p, p.Dirs, dir, dir, here[i], entries)
		}
		if len(p.Deep) > 0 {
			if n := child.has(i); n != nil && (m.under[i] < 0 || child.has(m.under[i]) != nil) {
				hits = m.matchDirs(hits, p, p.Deep, dir, n.dir, n.marker, entries)
			}
		}
	}
	return hits, child
}

func findMarker(patterns []string, entries []scan.Entry) string {
	for _, e := range entries {
		if e.Dir || e.Reparse || e.Err != nil {
			continue
		}
		for _, p := range patterns {
			if env.MatchName(p, e.Name) {
				return e.Name
			}
		}
	}
	return ""
}

func (m *Matcher) matchDirs(hits []Hit, p *rules.Project, names []string, dir, projDir, marker string, entries []scan.Entry) []Hit {
	for _, e := range entries {
		if !e.Dir || e.Reparse || e.Err != nil || !matchAny(names, e.Name) {
			continue
		}
		path := env.Join(dir, e.Name)
		h := Hit{Project: p, Name: e.Name, Path: path, ProjectDir: projDir, Marker: marker}
		if p.Proof != "" {
			pe, err := scan.Stat(env.Join(path, p.Proof))
			if err != nil || pe.Dir || pe.Reparse {
				continue
			}
			h.Proof = p.Proof
		}
		if dup(hits, path) {
			continue
		}
		hits = append(hits, h)
	}
	return hits
}

func dup(hits []Hit, path string) bool {
	for _, h := range hits {
		if h.Path == path {
			return true
		}
	}
	return false
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if env.MatchName(p, name) {
			return true
		}
	}
	return false
}
