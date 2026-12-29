package engine

import (
	"bufio"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/scan"
)

// Folders that the project walk never enters, whatever the options.
var walkSkipNames = []string{".git", "$recycle.bin", "system volume information"}

// Names of regenerable folders that the age check of a project does not read. They hold many files and
// they are not source files.
var ageSkipNames = map[string]bool{
	"node_modules": true, ".venv": true, "__pycache__": true, ".pytest_cache": true, ".mypy_cache": true,
	".ruff_cache": true, ".gradle": true, ".vs": true, ".next": true, ".nuxt": true,
}

// scanProjects walks the roots, finds the regenerable folders of projects and publishes them.
func (r *run) scanProjects(matched map[string]bool) {
	e := r.e
	roots := r.opts.Paths
	defaultMode := len(roots) == 0
	home := e.Env.Folder(env.Home)
	if defaultMode {
		roots = r.projectRoots()
	} else {
		// A path of the user can be inside an installed app (Program Files, %LOCALAPPDATA%, which holds apps
		// such as app-1.2.3\resources\app) or inside a tool folder of the home (.vscode\extensions). The node_modules, bin and __pycache__ folders there are
		// part of the app, not build output: the project search does not read such a path.
		noWalk := append(append([]string{}, e.Env.Folders(env.SetApps)...), e.Env.Folders(env.SetNoWalk)...)
		roots = withoutAppRoots(env.StyleOf(e.Env.OS()), roots, noWalk, home)
	}
	if len(roots) == 0 {
		return
	}
	// Folders that the walk does not enter: the keys of the parents, with the lower case names.
	specials := map[string]map[string]bool{}
	addSpecial := func(p string) {
		if p == "" {
			return
		}
		pk := env.Key(filepath.Dir(env.Short(p)))
		if specials[pk] == nil {
			specials[pk] = map[string]bool{}
		}
		specials[pk][env.NameKey(filepath.Base(env.Short(p)))] = true
	}
	for k := range matched {
		addSpecial(k)
	}
	// The walk never enters a folder of the set system, with or without paths of the user. A path that the user
	// types can name such a folder too. addSpecial ignores an empty path. A system folder that has a folder of
	// the set allowed below it is a gate: the walk can enter it, but only the way to the allowed folders (see
	// gateSkip).
	st := env.StyleOf(e.Env.OS())
	allowed := e.Env.Folders(env.SetAllowed)
	var gates []string
	for _, p := range e.Env.Folders(env.SetSystem) {
		if hasAllowedBelow(st, p, allowed) {
			gates = append(gates, p)
			continue
		}
		addSpecial(p)
	}
	// The folders of installed apps, in each mode: a path of the user can hold one (C:\ holds Program Files).
	for _, p := range e.Env.Folders(env.SetApps) {
		addSpecial(p)
	}
	// Installed apps have node_modules too. Do not read the folders of the set no_walk: the data folders of
	// apps, the program folders and the system folders. In each mode: a path of the user (C:\, the home) or
	// --all-drives can reach them.
	for _, p := range e.Env.Folders(env.SetNoWalk) {
		addSpecial(p)
	}
	homeKey := env.Key(home)

	var mu sync.Mutex
	var hits []detect.Hit
	cfg := r.scanCfg()
	cfg.SkipNames = walkSkipNames
	finds, shortcuts := r.wantsFinder(), r.wants(detect.ShortcutCategory)
	cfg.Visit = func(d *scan.Dir) scan.Decision {
		if finds {
			r.find.see(d.Path, d.Entries, shortcuts)
		}
		anc, _ := d.Inherit.(*detect.Anc)
		hs, child := e.matcher.Examine(d.Path, d.Entries, anc)
		dec := scan.Decision{Child: child}
		if len(hs) > 0 {
			mu.Lock()
			hits = append(hits, hs...)
			mu.Unlock()
			dec.Skip = map[string]bool{}
			for _, h := range hs {
				dec.Skip[env.NameKey(h.Name)] = true
			}
		}
		if skip := gateSkip(st, gates, allowed, d.Path, d.Entries); len(skip) > 0 {
			if dec.Skip == nil {
				dec.Skip = map[string]bool{}
			}
			for n := range skip {
				dec.Skip[n] = true
			}
		}
		k := env.Key(d.Path)
		if sp := specials[k]; sp != nil {
			if dec.Skip == nil {
				dec.Skip = map[string]bool{}
			}
			for n := range sp {
				dec.Skip[n] = true
			}
		}
		if k == homeKey { // the tool folders of the home (.vscode, .cargo, scoop): in each mode
			if dec.Skip == nil {
				dec.Skip = map[string]bool{}
			}
			for _, en := range d.Entries {
				if en.Dir && (strings.HasPrefix(en.Name, ".") || strings.EqualFold(en.Name, "scoop")) {
					dec.Skip[env.NameKey(en.Name)] = true
				}
			}
		}
		return dec
	}
	_ = scan.Walk(r.ctx, roots, cfg)
	if r.ctx.Err() != nil {
		return
	}
	for _, h := range hits {
		r.allHits[env.Key(h.Path)] = true
	}
	// Evaluate the hits with a few workers: each one measures a folder and can start git.
	work := make(chan detect.Hit)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for h := range work {
				h := h
				r.publish(r.evaluate(item{path: h.Path, origin: protect.FromProject, hit: &h}))
			}
		}()
	}
	for _, h := range hits {
		if r.ctx.Err() != nil {
			break
		}
		work <- h
	}
	close(work)
	wg.Wait()
}

// withoutAppRoots removes the roots that are inside a folder of the list apps (the folders of installed apps and the
// set no_walk), or inside a folder of the home
// whose name starts with a dot (.vscode, .cursor, .local) or is scoop.
func withoutAppRoots(st env.Style, roots, apps []string, home string) []string {
	var keep []string
	for _, root := range roots {
		inApp := false
		for _, a := range apps {
			if a != "" && st.Within(root, a) {
				inApp = true
				break
			}
		}
		if !inApp && home != "" && st.Strictly(root, home) {
			rel := st.Key(root)[len(st.Key(home)):]
			rel = strings.TrimLeft(rel, st.Sep())
			first := rel
			if i := strings.Index(rel, st.Sep()); i >= 0 {
				first = rel[:i]
			}
			if strings.HasPrefix(first, ".") || strings.EqualFold(first, "scoop") {
				inApp = true
			}
		}
		if !inApp {
			keep = append(keep, root)
		}
	}
	return keep
}

// hasAllowedBelow tells if a folder of the list allowed is strictly below the folder dir.
func hasAllowedBelow(st env.Style, dir string, allowed []string) bool {
	if dir == "" {
		return false
	}
	for _, a := range allowed {
		if a != "" && st.Strictly(a, dir) {
			return true
		}
	}
	return false
}

// gateSkip gives the names of the sub folders that the walk must not enter in the folder dir. It works for a
// folder at or below a gate (a system folder that has an allowed folder below it). In such a folder, the walk
// enters only the sub folders that are, or hold, an allowed folder. A folder at or below an allowed folder, and a
// folder outside the gates, give an empty answer.
func gateSkip(st env.Style, gates, allowed []string, dir string, entries []scan.Entry) map[string]bool {
	if len(gates) == 0 || dir == "" {
		return nil
	}
	inGate := false
	for _, g := range gates {
		if st.Within(dir, g) {
			inGate = true
			break
		}
	}
	if !inGate {
		return nil
	}
	for _, a := range allowed {
		if a != "" && st.Within(dir, a) {
			return nil
		}
	}
	if !hasAllowedBelow(st, dir, allowed) {
		return nil
	}
	skip := map[string]bool{}
	for _, en := range entries {
		if !en.Dir {
			continue
		}
		child := st.Join(dir, en.Name)
		keep := false
		for _, a := range allowed {
			if a != "" && st.Within(a, child) {
				keep = true
				break
			}
		}
		if !keep {
			skip[env.NameKey(en.Name)] = true
		}
	}
	return skip
}

// projectRoots gives the roots of the project search when the user gave no path: the user profile folder,
// each user-work known folder that is outside the profile (for example Documents on another drive), and with
// --all-drives each fixed drive. A root that does not exist is left out. No root is inside another root: a
// drive root replaces the profile root on that drive (the rules for the profile still apply below it).
func (r *run) projectRoots() []string {
	e := r.e
	home := e.Env.Folder(env.Home)
	var cand []string
	if r.opts.AllDrives {
		cand = append(cand, e.Env.FixedDrives()...)
	}
	if home != "" {
		cand = append(cand, home)
	}
	for _, p := range e.Env.Folders(env.SetUserWork) {
		if p != "" && (home == "" || !env.Within(p, home)) {
			cand = append(cand, p)
		}
	}
	var ok []string
	for _, p := range cand {
		if st, err := scan.Stat(p); err == nil && st.Dir && !st.Reparse {
			ok = append(ok, p)
		}
	}
	return disjoint(env.HostStyle(), ok)
}

// disjoint removes each path that is equal to or inside another path of the list. The order of the rest
// stays.
func disjoint(st env.Style, paths []string) []string {
	var out []string
	for i, p := range paths {
		inside := false
		for k, q := range paths {
			if k == i {
				continue
			}
			if st.Strictly(p, q) || (st.Key(p) == st.Key(q) && k < i) {
				inside = true
				break
			}
		}
		if !inside {
			out = append(out, p)
		}
	}
	return out
}

// projectChecks applies the git check and the 14 day rule to a detector hit. It changes the group to review
// when a check says so, and it returns the reasons to add.
func (r *run) projectChecks(it item, d *out.Detail) []string {
	var reasons []string
	h := it.hit
	switch r.gitState(h.ProjectDir, h.Path) {
	case "git_tracked":
		reasons = append(reasons, "git_tracked")
		d.Group = "review"
	case "git_unknown":
		reasons = append(reasons, "git_unknown")
		d.Group = "review"
	case "git_untracked":
		reasons = append(reasons, "git_untracked")
	}
	if r.projectActive(h.ProjectDir) {
		reasons = append(reasons, "project_active")
		d.Group = "review"
	}
	return reasons
}

// projectActive tells if a source file of the project changed in the last 14 days. The answer is kept for
// each project folder.
func (r *run) projectActive(projectDir string) bool {
	k := env.Key(projectDir)
	r.mu.Lock()
	v := r.active[k]
	if v == nil {
		v = &activeVal{}
		r.active[k] = v
	}
	r.mu.Unlock()
	v.once.Do(func() {
		cutoff := r.e.Env.Now().Add(-ProjectActiveDays * 24 * time.Hour)
		skip := func(path string) bool {
			if ageSkipNames[env.NameKey(filepath.Base(path))] {
				return true
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.allHits[env.Key(path)]
		}
		cfg := r.scanCfg()
		cfg.SkipNames = walkSkipNames
		newest, _ := scan.NewestWrite(r.ctx, projectDir, skip, cutoff, cfg)
		v.val = newest.After(cutoff)
	})
	return v.val
}

// gitState tells what git knows about a folder of a project. It returns:
//
//	""               the project is not in a git working tree
//	"git_tracked"    git tracks at least one file in the folder
//	"git_untracked"  git tracks no file in the folder
//	"git_unknown"    the project is in a working tree but git cannot answer
//
// It does not read file contents. It starts "git ls-files" and stops after the first line.
func (r *run) gitState(projectDir, dir string) string {
	if !hasGitAbove(projectDir) {
		return ""
	}
	gitExe, err := r.e.Env.LookPath("git")
	if err != nil {
		return "git_unknown"
	}
	rel, err := filepath.Rel(env.Short(projectDir), env.Short(dir))
	if err != nil {
		return "git_unknown"
	}
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitExe, "-C", env.Short(projectDir), "ls-files", "--", ":(literal)"+filepath.ToSlash(rel))
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "git_unknown"
	}
	if err := cmd.Start(); err != nil {
		return "git_unknown"
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	if line != "" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "git_tracked"
	}
	if err := cmd.Wait(); err != nil {
		return "git_unknown"
	}
	return "git_untracked"
}

// hasGitAbove tells if the folder or one of its parents has a .git entry.
func hasGitAbove(dir string) bool {
	p := filepath.Clean(env.Short(dir))
	for {
		if _, err := scan.Stat(filepath.Join(p, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}
