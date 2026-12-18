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
	}
	if !ex.Exists {
		ex.Why = "missing"
		if p := e.admit(path, protect.FromRule, nil); p.Protected {
			ex.Protected, ex.Why = true, p.Why
		}
		return ex
	}
	if part := scan.ReparseInChain(path); part != "" {
		ex.Why = "reparse"
		return ex
	}
	if !found {
		it, found = r.builtinItem(path)
	}
	if !found {
		if p := e.admit(path, protect.FromRule, nil); p.Protected {
			ex.Protected, ex.Why = true, p.Why
		} else {
			ex.Why = "no_rule"
		}
		return ex
	}
	res := r.evaluate(it)
	switch {
	case res.protected.Protected:
		ex.Protected, ex.Why = true, res.protected.Why
	case res.why != "":
		ex.Why, ex.Evidence = res.why, res.evidence
	default:
		ex.Candidate = true
		d := res.detail
		ex.Item = &d
	}
	return ex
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
