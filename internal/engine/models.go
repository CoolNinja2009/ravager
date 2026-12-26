package engine

import (
	"path/filepath"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/scan"
)

// Ranker gives the scores of the models (internal/rank, DESIGN.md section 9). rank.Ranker is the real one.
type Ranker interface {
	Models() string
	Rank(rank.Input) rank.Result
}

// NetworkMin is the smallest probability of a class cache, build, log or temp that makes a folder that only
// the network found a candidate (gate 3 of section 9.3).
const NetworkMin = 0.9

// ReasonModelDoubt is the reason of a safe item that became review because score_safe is less than 0.5 (gate
// 2 of section 9.3).
const ReasonModelDoubt = "model_doubt"

// ReasonFeedback is the reason of a candidate whose score_want used feedback counts of the user (section 9.5).
const ReasonFeedback = "feedback"

// feedbackCounts gives the counts of the feedback for a rule, an app, a category and the parent folder of a path,
// and tells if one of them is more than 0. The counts change score_want only (the ranker gives zeros to the safe
// model).
func (r *run) feedbackCounts(rule, app, category, path string) (c [4]rank.Counts, used bool) {
	if r.e.Feedback == nil {
		return c, false
	}
	pairs := r.e.Feedback.Counts(rule, app, category, env.StyleOf(r.e.Env.OS()).Dir(path))
	for i, p := range pairs {
		c[i] = rank.Counts{Keep: p.Keep, Clean: p.Clean}
		if p.Keep > 0 || p.Clean > 0 {
			used = true
		}
	}
	return c, used
}

// modelsName gives the value of the field "models" of the output.
func (e *Engine) modelsName() string {
	if e.Ranker == nil {
		return rank.Models
	}
	return e.Ranker.Models()
}

// source is what the ranker knows of the source of a candidate.
type source struct {
	rule, regenerable, detector, safe bool
	// packages is true for a rule with packages: true. Its folder holds packages of other people, so names of
	// source code are normal there, and gate 2 does not apply.
	packages bool
}

// rankInput builds the input of the ranker for a measured folder.
func (r *run) rankInput(path string, rec *scan.Rec, src source) rank.Input {
	days := -1.0
	if now := r.e.Env.Now(); !rec.Newest.IsZero() && !rec.Newest.After(now) {
		days = now.Sub(rec.Newest).Hours() / 24
	} else if !rec.Newest.IsZero() {
		days = 0
	}
	return rank.Input{Segments: rank.PathSegments(env.StyleOf(r.e.Env.OS()), r.e.Env.Folder(env.Home), path),
		Sample: rec.Sample, Size: rec.Size, Files: rec.Files, Days: days, Ext: rec.Ext, Rule: src.rule,
		Regenerable: src.regenerable, Detector: src.detector, SourceSafe: src.safe}
}

// scoreModels gives the scores of a candidate from the models and applies gate 2: a safe item with a
// score_safe of less than 0.5 becomes review (reason model_doubt). The models never make an item safe: this
// function only sets the group to review. It returns false when no model is loaded; the caller then uses the
// fixed table.
func (r *run) scoreModels(d *out.Detail, path string, rec *scan.Rec, src source) bool {
	if r.e.Ranker == nil {
		return false
	}
	in := r.rankInput(path, rec, src)
	fb, used := r.feedbackCounts(d.Rule, d.App, d.Category, path)
	in.Feedback = fb
	res := r.e.Ranker.Rank(in)
	d.ScoreSafe, d.ScoreWant = res.Safe, res.Want
	d.Reasons = append(d.Reasons, res.Reasons...)
	if used {
		d.Reasons = append(d.Reasons, ReasonFeedback)
	}
	if d.Group == "safe" && res.Safe < 0.5 && !src.packages {
		d.Group = "review"
		d.Reasons = append(d.Reasons, ReasonModelDoubt)
	}
	return true
}

// scanNetwork finds the folders that only the name network knows (gate 3 of section 9.3): the folders one and
// two levels below the orphan places that no rule, detector or Protected path covers, with a class cache,
// build, log or temp of NetworkMin or more. Such a folder is a review candidate with the category unknown. A
// folder two levels below goes first. The folder of an app (one level below) is a candidate only when it has
// no sub folder (hasSubFolder): else the network would offer its settings with its cache.
func (r *run) scanNetwork() {
	if r.e.Ranker == nil || !r.wants("unknown") {
		return
	}
	type sub struct {
		path, name string
	}
	var apps []sub
	for _, place := range r.e.Env.Folders(env.SetOrphan) {
		if place == "" || !r.touches(place) {
			continue
		}
		entries, _ := r.e.readDir(place)
		for _, en := range entries {
			if r.ctx.Err() != nil {
				return
			}
			if en.Err != nil || !en.Dir || en.Reparse || en.Cloud || en.Mount ||
				detect.IsNetworkSkipFor(r.e.Env.OS(), en.Name) {
				continue
			}
			app := env.Join(place, en.Name)
			if !r.touches(app) {
				continue
			}
			apps = append(apps, sub{app, en.Name})
		}
	}
	inOrder(r.ctx, apps, func(a sub) []result {
		app := a.path
		var found []result
		subs, _ := r.e.readDir(app)
		var all scan.Rec
		for _, s := range subs {
			switch {
			case s.Err != nil || s.Reparse || s.Mount:
				continue
			case !s.Dir:
				size := s.Size
				if s.Cloud {
					size = 0
				}
				all.AddFile(s.Name, size, s.Mod)
				continue
			case s.Cloud:
				continue
			}
			p := env.Join(app, s.Name)
			rec, _ := scan.Measure(r.ctx, p, r.scanCfg())
			if r.inScope(p) && r.networkLikely(p, &rec) {
				found = append(found, r.evaluate(item{path: p, origin: protect.FromRule, det: detect.NetworkID, app: a.name}))
			}
		}
		if !hasSubFolder(subs) && r.inScope(app) && r.networkLikely(app, &all) {
			found = append(found, r.evaluate(item{path: app, origin: protect.FromRule, det: detect.NetworkID, app: a.name, top: true}))
		}
		return found
	}, func(res result) { r.publish(res) })
}

// hasSubFolder tells if a listing has a folder (also a link to a folder or an entry that it could not read).
func hasSubFolder(entries []scan.Entry) bool {
	for _, en := range entries {
		if en.Dir || en.Reparse || en.Err != nil {
			return true
		}
	}
	return false
}

// touches tells if a folder and the paths of the scan meet: the folder is in a path, or a path is in it.
func (r *run) touches(dir string) bool {
	if r.inScope(dir) {
		return true
	}
	for _, p := range r.opts.Paths {
		if env.Within(p, dir) {
			return true
		}
	}
	return false
}

// networkLikely is the quick test of a folder before the exact measure: no rule covers it, and the network
// gives a removable class of NetworkMin or more from the record of the fast walk.
func (r *run) networkLikely(path string, rec *scan.Rec) bool {
	if rec.Files == 0 || r.ruleNear(path) || r.hitNear(path) {
		return false
	}
	_, p := r.e.Ranker.Rank(r.rankInput(path, rec, source{})).Removable()
	return p >= NetworkMin
}

// ruleNear tells if a rule names the folder, a folder inside it, or a folder above it.
func (r *run) ruleNear(path string) bool {
	if r.ruleInside(path) {
		return true
	}
	k := env.Key(path)
	for _, rk := range r.allRuleKeys() {
		if env.Strictly(k, rk) {
			return true
		}
	}
	return false
}

// hitNear tells if a published project folder is the folder, is inside it, or is above it.
func (r *run) hitNear(path string) bool {
	k := env.Key(path)
	r.mu.Lock()
	defer r.mu.Unlock()
	for h := range r.allHits {
		if h == k || env.Strictly(h, k) || env.Strictly(k, h) {
			return true
		}
	}
	return false
}

// networkItem gives the item of the network detector for a path that explain gets: a folder one or two levels
// below an orphan place.
func (r *run) networkItem(path string) (item, bool) {
	if r.e.Ranker == nil {
		return item{}, false
	}
	parent := filepath.Dir(env.Short(path))
	grand := filepath.Dir(parent)
	for _, p := range r.e.Env.Folders(env.SetOrphan) {
		if p == "" {
			continue
		}
		switch env.Key(p) {
		case env.Key(parent):
			return item{path: path, origin: protect.FromRule, det: detect.NetworkID, app: filepath.Base(env.Short(path)), top: true}, true
		case env.Key(grand):
			return item{path: path, origin: protect.FromRule, det: detect.NetworkID, app: filepath.Base(parent)}, true
		}
	}
	return item{}, false
}

// evaluateNetwork decides the class part of an item of the network detector after the measure. It returns the
// why code when the item is not a candidate.
func (r *run) evaluateNetwork(d *out.Detail, path, app string, rec *scan.Rec, idle int) string {
	if r.e.Ranker == nil {
		return "no_model"
	}
	in := r.rankInput(path, rec, source{})
	in.Feedback, _ = r.feedbackCounts(detect.NetworkID, app, "unknown", path)
	res := r.e.Ranker.Rank(in)
	class, p := res.Removable()
	if p < NetworkMin {
		return "model_unsure"
	}
	d.Category, d.Rule, d.App = "unknown", detect.NetworkID, app
	d.Reasons = []string{"detector", "network", "class:" + class, "idle_days:" + itoa(idle)}
	d.Reasons = append(d.Reasons, res.Reasons...)
	if _, used := r.feedbackCounts(detect.NetworkID, app, "unknown", path); used {
		d.Reasons = append(d.Reasons, ReasonFeedback)
	}
	d.ScoreSafe, d.ScoreWant = res.Safe, res.Want
	d.Text = rank.NetworkText(class, app)
	return ""
}
