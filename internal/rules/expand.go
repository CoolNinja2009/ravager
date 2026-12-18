package rules

import (
	"path/filepath"
	"strings"

	"ravager/internal/env"
	"ravager/internal/scan"
)

// Match is a folder that exists and that a rule names.
type Match struct {
	Rule *Rule
	Path string
}

// SkipFunc reports a part of a path that Expand did not use.
type SkipFunc func(path, why string)

// Expand finds the existing folders that a pattern names. It never goes through a reparse point: such a
// folder is reported to skip and is not returned. A wildcard is allowed in each segment.
func Expand(pattern string, skip SkipFunc) []string {
	if skip == nil {
		skip = func(string, string) {}
	}
	pattern = env.Short(pattern)
	vol := filepath.VolumeName(pattern)
	segs := env.Segments(pattern)
	cur := []string{vol + `\`}
	for _, seg := range segs {
		var next []string
		for _, base := range cur {
			next = append(next, step(base, seg, skip)...)
		}
		cur = next
		if len(cur) == 0 {
			return nil
		}
	}
	return cur
}

// step finds the folders called seg in base.
func step(base, seg string, skip SkipFunc) []string {
	if !env.HasWild(seg) {
		p := env.Join(base, seg)
		e, err := scan.Stat(p)
		if err != nil || !e.Dir {
			return nil
		}
		if e.Reparse {
			skip(p, scan.WhyReparse)
			return nil
		}
		return []string{p}
	}
	entries, err := scan.ReadDir(base)
	if err != nil && len(entries) == 0 {
		if skip != nil {
			skip(base, scan.WhyDenied)
		}
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.Dir || e.Err != nil || !env.MatchName(seg, e.Name) {
			continue
		}
		p := env.Join(base, e.Name)
		if e.Reparse {
			skip(p, scan.WhyReparse)
			continue
		}
		out = append(out, p)
	}
	return out
}

// MatchPath tells if a path fits a pattern. It compares the names only and reads no folder.
func MatchPath(pattern, path string) bool {
	ps, ss := env.Segments(pattern), env.Segments(path)
	if len(ps) != len(ss) {
		return false
	}
	if !strings.EqualFold(filepath.VolumeName(env.Short(pattern)), filepath.VolumeName(env.Short(path))) {
		return false
	}
	for i := range ps {
		if !env.MatchName(ps[i], ss[i]) {
			return false
		}
	}
	return true
}

// HasWildLast tells if the last name of a pattern has a wildcard.
func HasWildLast(pattern string) bool {
	segs := env.Segments(pattern)
	return len(segs) > 0 && env.HasWild(segs[len(segs)-1])
}

// Find finds the rule that names a path, or nil. A pattern without a wildcard in its last name wins over a
// pattern with one. This is the same order that scan uses. Else the first rule wins.
func (p *Pack) Find(path string) *Rule {
	for _, wild := range []bool{false, true} {
		for i := range p.Rules {
			for _, pat := range p.Rules[i].Patterns {
				if HasWildLast(pat) == wild && MatchPath(pat, path) {
					return &p.Rules[i]
				}
			}
		}
	}
	return nil
}
