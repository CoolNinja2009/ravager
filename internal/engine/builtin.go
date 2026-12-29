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

// lastUsed gives last_used: the newest of the base time (the newest write, and for Downloads the creation time)
// and the access time that counts. An access time counts only when the system records it and it is not on a bulk
// day of the tree (scan/bulk.go) or on a day of extra. A bulk reader is not a use. The reasons are last_access
// when an access time made last_used newer, and bulk_access when an access time was ignored that would have
// made it newer.
func (r *run) lastUsed(base time.Time, days scan.AccessDays, extra map[int64]bool) (time.Time, []string) {
	if !r.e.Env.LastAccessRecorded() || len(days) == 0 {
		return base, nil
	}
	bulk := days.BulkDays()
	for k := range extra {
		bulk[k] = true
	}
	used, newest := days.UsedAccess(bulk)
	last := base
	var reasons []string
	if used.After(last) {
		last = used
		reasons = append(reasons, "last_access")
	}
	if newest.After(last) {
		reasons = append(reasons, "bulk_access")
	}
	return last, reasons
}

// downloadsBulk gives the bulk days of the files directly in Downloads, one time for the run. A file of
// Downloads uses them as its tree, and a folder of Downloads ignores them too.
func (r *run) downloadsBulk() map[int64]bool {
	r.dlOnce.Do(func() {
		days := scan.AccessDays{}
		if dl := r.e.Env.Folder(env.Downloads); dl != "" {
			entries, _ := r.e.exactDir(dl)
			for _, en := range entries {
				if en.Err == nil && !en.Dir && !en.Reparse && !en.Cloud {
					days.Add(scan.TrustedAccess(en.Access, en.Created, en.Changed))
				}
			}
		}
		r.dlBulk = days.BulkDays()
	})
	return r.dlBulk
}

// wants tells if the user wants a category (--category).
func (r *run) wants(cat string) bool {
	return len(r.opts.Categories) == 0 || r.opts.Categories[cat]
}

// evidence builds the list of installed apps one time for the run.
func (r *run) evidence() *apps.Evidence {
	r.evOnce.Do(func() {
		if r.e.shared != nil {
			_, r.ev = r.e.shared.read(r.e, true)
		} else if r.e.Apps != nil {
			r.ev = r.e.Apps(r.procs)
		}
		if r.ev == nil {
			r.ev = &apps.Evidence{}
		}
	})
	return r.ev
}

// evidenceReliable tells if the evidence of the run can say that an app is not installed (apps.Reliable). On
// macOS and Linux an empty list, or a list with a failed main source, gives false: the orphan detector and the
// installer detector then give no candidate.
func (r *run) evidenceReliable() bool {
	return apps.Reliable(r.e.Env.OS(), r.evidence())
}

// allRuleKeys gives the keys of all folders that the rules name, with no limit of the paths of the scan.
func (r *run) allRuleKeys() []string {
	if s := r.e.shared; s != nil {
		s.keys.Do(func() { s.rules = r.readRuleKeys() })
		return s.rules
	}
	return r.readRuleKeys()
}

func (r *run) readRuleKeys() []string {
	r.keysOnce.Do(func() {
		for i := range r.e.Pack.Rules {
			if r.e.Pack.Rules[i].Late {
				continue
			}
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

// scanBuiltins runs the orphan detector and the detectors of Downloads (stale items and old installers). It
// returns the keys of the published folders.
func (r *run) scanBuiltins() []string {
	var items []item
	if r.wants("orphan") {
		for _, dir := range r.e.Env.Folders(env.SetOrphan) {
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
	var mu sync.Mutex
	var done []string
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range work {
				if r.publish(r.evaluate(it)) && it.entry == nil {
					mu.Lock()
					done = append(done, env.Key(it.path))
					mu.Unlock()
				}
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
	return done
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
	for _, p := range r.e.Env.Folders(env.SetOrphan) {
		if p != "" && parent == env.Key(p) {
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
	if (it.entry != nil && it.entry.Mount) || e.isMount(it.path) {
		res.why = scan.WhyMount
		return res
	}
	name := filepath.Base(env.Short(it.path))
	if it.det == detect.NetworkID {
		switch {
		case detect.IsNetworkSkipFor(e.Env.OS(), it.app):
			res.why = "system_folder"
			return res
		case r.ruleNear(it.path):
			res.why = "rule_inside"
			return res
		case it.top:
			if entries, err := e.readDir(it.path); err != nil || hasSubFolder(entries) {
				res.why = "has_sub_folders"
				return res
			}
		}
	}
	if it.det == detect.OrphanID {
		switch {
		case detect.IsSystemFolderFor(e.Env.OS(), name):
			res.why = "system_folder"
			return res
		case r.ruleInside(it.path):
			res.why = "rule_inside"
			return res
		case !r.evidenceReliable():
			// Evidence that is empty or failed must never make an orphan (DESIGN.md section 13.8).
			res.why = "no_evidence"
			return res
		}
		if ev, ok := r.evidence().Match(name); ok {
			res.why, res.evidence = "app_installed", ev
			return res
		}
	}
	var use scan.Usage
	var unread, mounts atomic.Int64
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
		cfg.OnSkip = countSkips(cfg.OnSkip, &unread, &mounts)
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
	base := rec.Newest
	var extraBulk map[int64]bool
	if it.det == detDownloads {
		if use.Created.After(base) {
			base = use.Created // the time of the download
		}
		extraBulk = r.downloadsBulk()
	}
	last, accessReasons := r.lastUsed(base, use.Days, extraBulk)
	d.NewestWrite = rec.Newest.UTC().Format(time.RFC3339)
	d.LastUsed = last.UTC().Format(time.RFC3339)
	idle := ageDays(e.Env.Now(), last)
	lim := r.limits
	d.Group, d.Regenerable = "review", false
	idleReason := "idle_days:" + itoa(idle)
	switch it.det {
	case detect.NetworkID:
		if why := r.evaluateNetwork(d, it.path, it.app, &rec, idle); why != "" {
			res.why = why
			return res
		}
	case detect.OrphanID:
		removed := lim.Removed != "" && (apps.FullName(name, lim.Removed) || idle >= detect.RemovedDays && apps.SameApp(name, lim.Removed))
		if idle < lim.OrphanDays && !removed {
			res.why = "too_new"
			return res
		}
		d.Category, d.Rule, d.App = "orphan", detect.OrphanID, name
		d.Reasons = []string{"detector", "orphan", "no_app", idleReason}
		d.Text = rank.OrphanText(name, idle)
		if removed {
			d.Reasons = append(d.Reasons, "removed")
			d.Text = rank.RemovedText(name, lim.Removed)
		}
	default:
		inst := ""
		if it.entry != nil && detect.IsInstallerNameFor(e.Env.OS(), name) && d.Size >= detect.InstallerMinSize && idle >= detect.InstallerDays {
			if app := detect.InstallerAppFor(e.Env.OS(), name); app != "" {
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
	d.Reasons = append(d.Reasons, accessReasons...)
	if unread.Load() > 0 {
		d.Reasons = append(d.Reasons, "unread_part")
	}
	if mounts.Load() > 0 {
		d.Reasons = append(d.Reasons, ReasonMountInside)
	}
	if it.det != detect.NetworkID && !r.scoreModels(d, it.path, &rec, source{}) {
		d.ScoreSafe, d.ScoreWant = rank.Scores(d.Group, d.Size, idle)
	}
	d.Level = rules.DefaultLevel(d.Category)
	res.protected = e.admit(it.path, protect.FromRule, &rec)
	return res
}
