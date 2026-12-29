package engine

import (
	"context"
	"path/filepath"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/scan"
)

// Explain tells why a path is, or is not, a candidate. It uses the same code as Scan, with the default limits.
func (e *Engine) Explain(ctx context.Context, path string) out.Explain {
	return e.ExplainWith(ctx, path, Options{})
}

// ExplainWith is Explain with the limits of the built-in detectors of a scan (o.Limits). The other options
// are not used.
func (e *Engine) ExplainWith(ctx context.Context, path string, o Options) out.Explain {
	ex, _ := e.explain(ctx, path, o)
	return ex
}

// explain is ExplainWith. It also returns the result of the evaluation when the path is a candidate (clean
// needs the logical size of the record).
func (e *Engine) explain(ctx context.Context, path string, o Options) (out.Explain, *result) {
	path = filepath.Clean(env.Short(path))
	r := newRun(e, ctx, Options{Limits: o.Limits})
	ex := out.Explain{Head: out.NewHead("explain"), Path: path}
	if _, err := scan.Stat(path); err == nil {
		ex.Exists = true
	}
	var it item
	found := false
	if rule := e.Pack.Find(path); rule != nil {
		it, found = item{path: path, origin: protect.FromRule, rule: rule}, true
	} else if hit, ok := e.findHit(path); ok {
		it, found = item{path: path, origin: protect.FromProject, hit: &hit}, true
		r.allHits[env.Key(path)] = true
		// The scan knows all the regenerable folders of the project, and the age check of the project does
		// not read them. Find them here too, so explain gives the same group as the scan.
		r.markProjectHits(hit.ProjectDir, e.chainAnc(hit.ProjectDir), 0)
	}
	if !ex.Exists {
		ex.Why = "missing"
		if p := e.admit(path, protect.FromRule, nil); p.Protected {
			ex.Protected, ex.Why = true, p.Why
		}
		return ex, nil
	}
	if part := scan.ReparseInChain(path); part != "" {
		ex.Why = "reparse"
		return ex, nil
	}
	if !found {
		it, found = r.builtinItem(path)
	}
	if !found {
		it, found = r.networkItem(path)
	}
	fit, finds := r.finderItem(path)
	if !found && finds {
		// A folder with a file in it is not a find: then no rule names the path.
		if fres := r.evaluate(fit); explainFinder(&ex, &fres) {
			return ex, &fres
		} else if fres.why != "" && fres.why != "not_empty" {
			ex.Why = fres.why
			return ex, nil
		}
		finds = false
	}
	if !found {
		if p := e.admit(path, protect.FromRule, nil); p.Protected {
			ex.Protected, ex.Why = true, p.Why
		} else if why := r.excludedWhy(path); why != "" {
			ex.Why = why
		} else {
			ex.Why = "no_rule"
		}
		return ex, nil
	}
	res := r.evaluate(it)
	// A folder in an orphan place that is not an orphan can be a find of the network (the scan tries the
	// orphan detector first).
	if it.det == detect.OrphanID && res.why != "" && !res.protected.Protected {
		if nit, ok := r.networkItem(path); ok {
			if nres := r.evaluate(nit); nres.why == "" || nres.protected.Protected {
				res = nres
			}
		}
	}
	// An entry of Downloads can be an empty folder or a broken shortcut.
	if finds && res.why != "" && !res.protected.Protected {
		if fres := r.evaluate(fit); explainFinder(&ex, &fres) {
			return ex, &fres
		}
	}
	switch {
	case res.protected.Protected:
		ex.Protected, ex.Why = true, res.protected.Why
	case res.why != "":
		ex.Why, ex.Evidence = res.why, res.evidence
	default:
		ex.Candidate = true
		d := res.detail
		ex.Item = &d
		return ex, &res
	}
	return ex, nil
}

// findHit asks the project detectors if a path is a regenerable folder. It reads the folders above the
// path, so the detectors that need a parent project (under, deep) work.
func (e *Engine) findHit(path string) (detect.Hit, bool) {
	parent := filepath.Dir(path)
	if parent == path {
		return detect.Hit{}, false
	}
	var chain []string
	for p := parent; ; {
		chain = append([]string{p}, chain...)
		up := filepath.Dir(p)
		if up == p {
			break
		}
		p = up
	}
	var anc *detect.Anc
	for _, dir := range chain {
		entries, _ := e.readDir(dir)
		hits, child := e.matcher.Examine(dir, entries, anc)
		anc = child
		if dir == parent {
			for _, h := range hits {
				if env.Key(h.Path) == env.Key(path) {
					return h, true
				}
			}
		}
	}
	return detect.Hit{}, false
}

// chainAnc runs the detectors on the folders from the volume root down to the parent of dir. It returns the
// state of the ancestors that the detectors need for dir.
func (e *Engine) chainAnc(dir string) *detect.Anc {
	parent := filepath.Dir(dir)
	if parent == dir {
		return nil
	}
	var chain []string
	for p := parent; ; {
		chain = append([]string{p}, chain...)
		up := filepath.Dir(p)
		if up == p {
			break
		}
		p = up
	}
	var anc *detect.Anc
	for _, d := range chain {
		entries, _ := e.readDir(d)
		_, anc = e.matcher.Examine(d, entries, anc)
	}
	return anc
}

// markProjectHits walks a project folder as the project walk of the scan does, and adds each regenerable
// folder that a detector finds to allHits. It does not enter the hits, links and the names of walkSkipNames.
func (r *run) markProjectHits(dir string, anc *detect.Anc, depth int) {
	if depth > 64 || r.ctx.Err() != nil {
		return
	}
	entries, err := r.e.readDir(dir)
	if err != nil {
		return
	}
	hs, child := r.e.matcher.Examine(dir, entries, anc)
	skip := map[string]bool{}
	for _, h := range hs {
		r.allHits[env.Key(h.Path)] = true
		skip[env.NameKey(h.Name)] = true
	}
	for _, en := range entries {
		if !en.Dir || en.Reparse || en.Err != nil || skip[env.NameKey(en.Name)] || protectiveSkip(en.Name) {
			continue
		}
		r.markProjectHits(env.Join(dir, en.Name), child, depth+1)
	}
}

// protectiveSkip tells if the project walk never enters a folder with this name: the names of walkSkipNames and
// the names that the walker never enters (scan.NeverEnter). The case is not important on any system.
func protectiveSkip(name string) bool {
	if scan.NeverEnter(name) {
		return true
	}
	for _, p := range walkSkipNames {
		if env.MatchFold(p, name) {
			return true
		}
	}
	return false
}
