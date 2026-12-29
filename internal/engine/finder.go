package engine

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/lnk"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

// The finder of empty folders and of broken shortcuts (DESIGN.md section 5b). Its items are always review and never
// regenerable, and only the level "all" shows them. The project walk gives the finder what it sees, so it costs no second
// walk. evaluateFinder looks at the disk again for each item, so scan, explain and clean give the same answer.

// finder collects the folders with no file and the shortcuts that the project walk sees.
type finder struct {
	mu    sync.Mutex
	bare  map[string]bareDir // folders with no file, by key
	links []string
}

type bareDir struct {
	path string
	subs []string // the keys of the sub folders
}

func (r *run) wantsFinder() bool {
	return r.wants(detect.EmptyCategory) || r.wants(detect.ShortcutCategory)
}

// see looks at one folder of the project walk. It is safe for many goroutines.
func (f *finder) see(dir string, entries []scan.Entry, shortcuts bool) {
	bare := true
	var subs, links []string
	for _, en := range entries {
		switch {
		case en.Err != nil || en.Reparse || en.Cloud || en.Mount:
			bare = false
		case en.Dir:
			subs = append(subs, env.Key(env.Join(dir, en.Name)))
		default:
			bare = false
			if shortcuts && isShortcut(en.Name) {
				links = append(links, env.Join(dir, en.Name))
			}
		}
	}
	if !bare && links == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links = append(f.links, links...)
	if bare {
		if f.bare == nil {
			f.bare = map[string]bareDir{}
		}
		f.bare[env.Key(dir)] = bareDir{dir, subs}
	}
}

// empty tells if the walk saw the complete tree of a folder and found no file in it.
func (f *finder) empty(key string, memo map[string]bool) bool {
	if v, ok := memo[key]; ok {
		return v
	}
	d, ok := f.bare[key]
	memo[key] = false // a folder that the walk did not enter is not empty
	for _, s := range d.subs {
		ok = ok && f.empty(s, memo)
	}
	memo[key] = ok
	return ok
}

func isShortcut(name string) bool { return strings.EqualFold(filepath.Ext(name), ".lnk") }

// scanFinder publishes the items of the finder after the project walk.
func (r *run) scanFinder() {
	if !r.wantsFinder() || r.ctx.Err() != nil {
		return
	}
	var items []item
	if r.wants(detect.EmptyCategory) {
		memo := map[string]bool{}
		offered := func(key string) bool {
			d, ok := r.find.bare[key]
			return ok && r.find.empty(key, memo) && r.emptyPlace(d.path)
		}
		for key, d := range r.find.bare {
			// The highest empty folder is the item, not each folder inside it.
			if offered(key) && !offered(env.Key(filepath.Dir(d.path))) {
				items = append(items, item{path: d.path, origin: protect.FromFinder, det: detect.EmptyID})
			}
		}
	}
	if r.wants(detect.ShortcutCategory) && r.e.Env.OS() == env.Windows {
		links := r.find.links
		for _, dir := range r.shortcutFolders() {
			links = append(links, r.linksBelow(dir, 0)...)
		}
		seen := map[string]bool{}
		for _, p := range links {
			if k := env.Key(p); !seen[k] && r.inScope(p) {
				seen[k] = true
				items = append(items, item{path: p, origin: protect.FromFinder, det: detect.ShortcutID})
			}
		}
	}
	sortItems(items)
	r.publishItems(items)
}

// shortcutFolders are the folders of Windows for shortcuts that the project walk does not read: the Start menu of the
// user and of all users, and the desktop of all users. The taskbar and the folder SendTo are not in the list.
func (r *run) shortcutFolders() []string {
	var out []string
	add := func(base, rel string) {
		if base != "" {
			out = append(out, env.Join(base, rel))
		}
	}
	add(r.e.Env.Folder(env.AppData), `Microsoft\Windows\Start Menu`)
	add(r.e.Env.Folder(env.ProgramData), `Microsoft\Windows\Start Menu`)
	add(r.e.Env.Getenv("PUBLIC"), "Desktop")
	return out
}

func (r *run) linksBelow(dir string, depth int) []string {
	if depth > 8 || r.ctx.Err() != nil {
		return nil
	}
	entries, _ := r.e.readDir(dir)
	var out []string
	for _, en := range entries {
		p := env.Join(dir, en.Name)
		switch {
		case en.Err != nil || en.Reparse || en.Cloud:
		case en.Dir:
			out = append(out, r.linksBelow(p, depth+1)...)
		case isShortcut(en.Name):
			out = append(out, p)
		}
	}
	return out
}

// walked tells if an item of the finder can be at this place: not in a data folder of apps, also not in LocalLow (the
// project walk reads that one), not in a program or system folder, and not in a tool folder of the home (.vscode, scoop).
func (r *run) walked(path string) bool {
	st := env.StyleOf(r.e.Env.OS())
	var closed []string
	for _, s := range []env.Set{env.SetNoWalk, env.SetApps, env.SetSystem, env.SetOrphan} {
		closed = append(closed, r.e.Env.Folders(s)...)
	}
	return len(withoutAppRoots(st, []string{path}, closed, r.e.Env.Folder(env.Home))) == 1
}

// emptyPlace tells if an empty folder at this path can be an item. The folders directly in the home and in the root of a
// drive are not: Windows and programs make them, and some programs need them. A folder in a git working tree is not:
// a build can need it.
func (r *run) emptyPlace(path string) bool {
	parent := env.Key(filepath.Dir(env.Short(path)))
	if parent == env.Key(path) || env.HostStyle().IsRoot(parent) || !r.walked(path) || hasGitAbove(path) {
		return false
	}
	return parent != env.Key(r.e.Env.Folder(env.Home))
}

func (r *run) shortcutPlace(path string) bool {
	for _, d := range r.shortcutFolders() {
		if env.Strictly(env.Key(path), env.Key(d)) {
			return true
		}
	}
	return r.walked(path)
}

// finderItem gives the item of the finder for a path of explain and clean.
func (r *run) finderItem(path string) (item, bool) {
	st, err := scan.Stat(path)
	switch {
	case err != nil:
	case st.Dir && r.emptyPlace(path):
		return item{path: path, origin: protect.FromFinder, det: detect.EmptyID}, true
	case !st.Dir && r.e.Env.OS() == env.Windows && isShortcut(path) && r.shortcutPlace(path):
		return item{path: path, origin: protect.FromFinder, det: detect.ShortcutID}, true
	}
	return item{}, false
}

// evaluateFinder decides an item of the finder from the disk as it is now.
func (r *run) evaluateFinder(it item) result {
	e := r.e
	res := result{origin: it.origin}
	d := &res.detail
	d.Path, d.Kind, d.ID, d.BlockedBy = it.path, "dir", idOf(it.path), []string{}
	if it.det == detect.ShortcutID {
		d.Kind = "file"
	}
	if p := e.admit(it.path, it.origin, nil); p.Protected {
		res.protected = p
		return res
	}
	stat := e.Stat
	if stat == nil {
		stat = scan.Stat
	}
	st, err := stat(it.path)
	switch {
	case err != nil:
		res.why = "missing"
	case st.Reparse:
		res.why = scan.WhyReparse
	case st.Cloud:
		res.why = "online_only"
	case st.Mount:
		res.why = scan.WhyMount
	}
	if res.why != "" {
		return res
	}
	newest := later(st)
	switch it.det {
	case detect.EmptyID:
		if !r.emptyTree(it.path, &newest, 0) {
			res.why = "not_empty"
			return res
		}
		d.Category, d.Rule = detect.EmptyCategory, detect.EmptyID
		d.Reasons, d.Text = []string{"detector", "empty"}, rank.EmptyText()
	default:
		target, why := r.brokenTarget(it.path, st)
		if why != "" {
			res.why = why
			return res
		}
		d.Category, d.Rule, d.Files = detect.ShortcutCategory, detect.ShortcutID, 1
		d.Size = st.Size
		d.Reasons, d.Text = []string{"detector", "broken"}, rank.ShortcutText(target)
		res.rec.Files, res.rec.Size = 1, st.Size
	}
	idle := ageDays(e.Env.Now(), newest)
	if it.det == detect.EmptyID && idle < detect.EmptyDays {
		res.why = "too_new"
		return res
	}
	res.rec.Newest = newest
	d.Group, d.Level = "review", rules.DefaultLevel(d.Category)
	d.NewestWrite = newest.UTC().Format(time.RFC3339)
	d.LastUsed = d.NewestWrite
	d.Reasons = append(d.Reasons, "age_days:"+itoa(idle))
	d.ScoreSafe, d.ScoreWant = rank.Scores(d.Group, d.Size, idle)
	return res
}

// emptyTree tells if a folder and all the folders in it have no file, no link and no part that cannot be read. A link
// is not entered: it is an entry, so the folder is not empty.
func (r *run) emptyTree(dir string, newest *time.Time, depth int) bool {
	if depth > 64 || r.ctx.Err() != nil {
		return false
	}
	entries, err := r.e.readDir(dir)
	if err != nil {
		return false
	}
	for _, en := range entries {
		if en.Err != nil || !en.Dir || en.Reparse || en.Cloud || en.Mount {
			return false
		}
		if t := later(en); t.After(*newest) {
			*newest = t
		}
		p := env.Join(dir, en.Name)
		// A Protected name (Saved Games) keeps the folder that holds it.
		if r.e.admit(p, protect.FromFinder, nil).Protected || !r.emptyTree(p, newest, depth+1) {
			return false
		}
	}
	return true
}

// brokenTarget reads a shortcut and gives its target when the target is gone. It gives a why code in each other case:
// the target exists, the shortcut does not tell a local path, or the drive of the target is not here now.
func (r *run) brokenTarget(path string, st scan.Entry) (target, why string) {
	if st.Size > lnk.MaxSize {
		return "", "no_target"
	}
	b, err := readSmall(path)
	if err != nil {
		return "", "no_target"
	}
	l, err := lnk.Parse(b)
	if err != nil || l.Advertised || l.DriveType != lnk.DriveFixed || !env.IsAbs(l.Target) || strings.ContainsAny(l.Target, "%*?") {
		return "", "no_target"
	}
	if l.Serial == 0 {
		return "", "no_target" // nobody can tell which disk it was
	}
	here := false
	for _, d := range r.e.Env.FixedDrives() {
		if env.Within(l.Target, d) {
			// A different disk can have the drive letter now: a USB hard disk is a fixed drive too.
			serial, ok := r.e.VolumeSerial(d)
			here = ok && serial == l.Serial
		}
	}
	if !here {
		return "", "drive_missing"
	}
	names := []string{l.Target}
	if l.EnvTarget != "" {
		p, ok := r.expandVars(l.EnvTarget)
		if !ok {
			return "", "no_target"
		}
		names = append(names, p)
	}
	// A program of 32 bits can write the other name of the program folder.
	pf, x86 := r.e.Env.Folder(env.ProgramFiles), r.e.Env.Folder(env.ProgramFilesX86)
	for _, n := range names {
		for _, pair := range [][2]string{{pf, x86}, {x86, pf}} {
			if pair[0] != "" && pair[1] != "" && env.Strictly(env.Key(n), env.Key(pair[0])) {
				names = append(names, env.Join(pair[1], n[len(pair[0])+1:]))
			}
		}
	}
	for _, n := range names {
		if _, err := scan.Stat(n); !errors.Is(err, os.ErrNotExist) {
			return "", "target_exists" // or nobody can tell
		}
		if linkAbove(n) {
			return "", "drive_missing" // the folder is on a different disk, which can be away
		}
	}
	return l.Target, ""
}

// linkAbove tells if a folder above a missing path is a link or a mount point, or if nobody can tell. The search goes up
// from the path, so it sees each folder that exists.
func linkAbove(path string) bool {
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		if env.HostStyle().IsRoot(env.Key(p)) || filepath.Dir(p) == p {
			return false
		}
		st, err := scan.Stat(p)
		if err == nil && (st.Reparse || st.Mount || st.Cloud) || err != nil && !errors.Is(err, os.ErrNotExist) {
			return true
		}
	}
}

// later gives the newer of the write time and the creation time. A tool that extracts or copies a folder keeps the
// old write time.
func later(st scan.Entry) time.Time {
	if st.Created.After(st.Mod) {
		return st.Created
	}
	return st.Mod
}

// expandVars replaces %NAME% in a path. It fails when a variable has no value.
func (r *run) expandVars(p string) (string, bool) {
	parts := strings.Split(p, "%")
	if len(parts)%2 == 0 {
		return "", false
	}
	for i := 1; i < len(parts); i += 2 {
		if parts[i] = r.e.Env.Getenv(parts[i]); parts[i] == "" {
			return "", false
		}
	}
	p = strings.Join(parts, "")
	return p, env.IsAbs(p)
}

// readSmall reads a shortcut. This is the only place where Ravager reads the content of a file of the user.
func readSmall(path string) ([]byte, error) {
	f, err := os.Open(env.Long(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, lnk.MaxSize))
}

func explainFinder(ex *out.Explain, res *result) bool {
	if res.protected.Protected || res.why != "" {
		return false
	}
	d := res.detail
	ex.Candidate, ex.Item, ex.Protected, ex.Why = true, &d, false, ""
	return true
}
