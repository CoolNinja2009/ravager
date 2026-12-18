package engine

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

// detDownloads marks an entry of Downloads. It can become a stale item or an old installer.
const detDownloads = "downloads"

// orphanPlaces are the known folders whose direct sub folders the orphan detector looks at.
var orphanPlaces = []env.Known{env.AppData, env.LocalAppData, env.LocalLow}

// wants tells if the user wants a category (--category).
func (r *run) wants(cat string) bool {
	return len(r.opts.Categories) == 0 || r.opts.Categories[cat]
}

// evidence builds the list of installed apps one time for the run.
func (r *run) evidence() *apps.Evidence {
	r.evOnce.Do(func() {
		if r.e.Apps != nil {
			r.ev = r.e.Apps(r.procs)
		}
		if r.ev == nil {
			r.ev = &apps.Evidence{}
		}
	})
	return r.ev
}

// allRuleKeys gives the keys of all folders that the rules name, with no limit of the paths of the scan.
func (r *run) allRuleKeys() []string {
	r.keysOnce.Do(func() {
		for i := range r.e.Pack.Rules {
			for _, pat := range r.e.Pack.Rules[i].Patterns {
				for _, p := range rules.Expand(pat, func(string, string) {}) {
					r.ruleKeys = append(r.ruleKeys, env.Key(p))
				}
			}
		}
	})
	return r.ruleKeys
}

// ruleInside tells if a rule names the folder or a folder inside it.
func (r *run) ruleInside(path string) bool {
	k := env.Key(path)
	for _, rk := range r.allRuleKeys() {
		if rk == k || env.Strictly(rk, k) {
			return true
		}
	}
	return false
}

// exactDir lists a folder with the exact reader, or with the reader of a test.
func (e *Engine) exactDir(dir string) ([]scan.Entry, error) {
	if e.ReadDir != nil {
		return e.ReadDir(dir)
	}
	return scan.ReadDirExact(dir)
}

// scanBuiltins runs the orphan detector and the detectors of Downloads (stale items and old installers).
func (r *run) scanBuiltins() {
	var items []item
	if r.wants("orphan") {
		for _, k := range orphanPlaces {
			dir := r.e.Env.Folder(k)
			if dir == "" {
				continue
			}
			entries, _ := r.e.readDir(dir)
			for _, en := range entries {
				p := env.Join(dir, en.Name)
				if en.Err != nil || !en.Dir || en.Reparse || en.Cloud || !r.inScope(p) {
					continue
				}
				items = append(items, item{path: p, origin: protect.FromRule, det: detect.OrphanID})
			}
		}
	}
	if dl := r.e.Env.Folder(env.Downloads); dl != "" && (r.wants("stale") || r.wants("leftover")) {
		entries, _ := r.e.exactDir(dl)
		for _, en := range entries {
			p := env.Join(dl, en.Name)
			if en.Err != nil || en.Reparse || en.Cloud || !r.inScope(p) {
				continue
			}
			it := item{path: p, origin: protect.FromRule, det: detDownloads}
			if !en.Dir {
				en := en
				it.entry = &en
			}
			items = append(items, it)
		}
	}
	work := make(chan item)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range work {
				r.publish(r.evaluate(it))
			}
		}()
	}
	for _, it := range items {
		if r.ctx.Err() != nil {
			break
		}
		work <- it
	}
	close(work)
	wg.Wait()
}

// builtinItem gives the item of a built-in detector for a path that explain gets: a folder directly in an
// orphan place, or an entry directly in Downloads.
func (r *run) builtinItem(path string) (item, bool) {
	parent := env.Key(filepath.Dir(env.Short(path)))
	st, err := scan.Stat(path)
	if err != nil {
		return item{}, false
	}
	if dl := r.e.Env.Folder(env.Downloads); dl != "" && parent == env.Key(dl) {
		it := item{path: path, origin: protect.FromRule, det: detDownloads}
		if !st.Dir {
			entries, _ := r.e.exactDir(filepath.Dir(env.Short(path)))
			name := filepath.Base(env.Short(path))
			found := false
			for _, en := range entries {
				if strings.EqualFold(en.Name, name) && en.Err == nil {
					en := en
					it.entry, found = &en, true
					break
				}
			}
			if !found {
				return item{}, false
			}
		}
		return it, true
	}
	if !st.Dir {
		return item{}, false
	}
	for _, k := range orphanPlaces {
		if p := r.e.Env.Folder(k); p != "" && parent == env.Key(p) {
			return item{path: path, origin: protect.FromRule, det: detect.OrphanID}, true
		}
	}
	return item{}, false
}

// evaluateBuiltin decides an item of a built-in detector. The group is always review and the item is not
// regenerable. The Protected check uses the origin of a rule, so the content check for secret names applies.
func (r *run) evaluateBuiltin(it item) result {
	e := r.e
	res := result{origin: protect.FromRule}
	d := &res.detail
	d.Path, d.Kind, d.ID = it.path, "dir", idOf(it.path)
	if it.entry != nil {
		d.Kind = "file"
	}
	d.BlockedBy = []string{}
	if p := e.admit(it.path, protect.FromRule, nil); p.Protected {
		res.protected = p
		return res
	}
	name := filepath.Base(env.Short(it.path))
	if it.det == detect.OrphanID {
		switch {
		case detect.IsSystemFolder(name):
			res.why = "system_folder"
			return res
		case r.ruleInside(it.path):
			res.why = "rule_inside"
			return res
		}
		if ev, ok := r.evidence().Match(name); ok {
			res.why, res.evidence = "app_installed", ev
			return res
		}
	}
	var use scan.Usage
	var unread atomic.Int64
	if it.entry != nil {
		if it.entry.Reparse || it.entry.Cloud {
			res.why = "reparse"
			if it.entry.Cloud {
				res.why = "online_only"
			}
			return res
		}
		use = scan.FileUsage(*it.entry)
	} else {
		cfg := r.scanCfg()
		base := cfg.OnSkip
		cfg.OnSkip = func(p, why string, err error) {
			if why != scan.WhyReparse {
				unread.Add(1)
			}
			base(p, why, err)
		}
		use, _ = scan.MeasureExact(r.ctx, it.path, cfg, false)
		if r.ctx.Err() != nil {
			res.why = "cancelled"
			return res
		}
	}
	rec := use.Rec
	res.rec = rec
	d.Size, d.Files = use.Alloc, rec.Files
	if rec.Files == 0 {
		res.why = "empty"
		return res
	}
	last := rec.Newest
	accessRecorded := e.Env.LastAccessRecorded()
	if accessRecorded && use.Access.After(last) {
		last = use.Access
	}
	if it.det == detDownloads && use.Created.After(last) {
		last = use.Created // the time of the download
	}
	d.NewestWrite = rec.Newest.UTC().Format(time.RFC3339)
	d.LastUsed = last.UTC().Format(time.RFC3339)
	idle := ageDays(e.Env.Now(), last)
	lim := r.limits
	d.Group, d.Regenerable = "review", false
	idleReason := "idle_days:" + itoa(idle)
	switch it.det {
	case detect.OrphanID:
		if idle < lim.OrphanDays {
			res.why = "too_new"
			return res
		}
		d.Category, d.Rule, d.App = "orphan", detect.OrphanID, name
		d.Reasons = []string{"detector", "orphan", "no_app", idleReason}
		d.Text = rank.OrphanText(name, idle)
	default:
		inst := ""
		if it.entry != nil && detect.IsInstallerName(name) && d.Size >= detect.InstallerMinSize && idle >= detect.InstallerDays {
			if app := detect.InstallerApp(name); app != "" {
				if ev, ok := r.evidence().Match(app); ok {
					inst = ev
				}
			}
		}
		if inst != "" {
			d.Category, d.Rule, d.App = "leftover", detect.InstallerID, inst
			d.Reasons = []string{"detector", "installer", "app_installed", idleReason}
			d.Text = rank.InstallerText(inst)
			break
		}
		switch {
		case idle < lim.StaleDays:
			res.why = "too_new"
			return res
		case d.Size < lim.StaleMinSize:
			res.why = "too_small"
			return res
		}
		d.Category, d.Rule = "stale", detect.StaleID
		d.Reasons = []string{"detector", "stale", idleReason}
		d.Text = rank.StaleText(idle)
	}
	if accessRecorded {
		d.Reasons = append(d.Reasons, "last_access")
	}
	if unread.Load() > 0 {
		d.Reasons = append(d.Reasons, "unread_part")
	}
	d.ScoreSafe, d.ScoreWant = rank.Scores(d.Group, d.Size, idle)
	res.protected = e.admit(it.path, protect.FromRule, &rec)
	return res
}
