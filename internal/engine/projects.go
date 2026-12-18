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
		if home == "" {
			return
		}
		roots = []string{home}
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
		specials[pk][strings.ToLower(filepath.Base(env.Short(p)))] = true
	}
	for k := range matched {
		addSpecial(k)
	}
	addSpecial(e.Env.Folder(env.SystemRoot))
	if defaultMode {
		// Installed apps have node_modules too. Do not read the data folders of apps.
		addSpecial(e.Env.Folder(env.AppData))
		addSpecial(e.Env.Folder(env.LocalAppData))
	}
	homeKey := env.Key(home)

	var mu sync.Mutex
	var hits []detect.Hit
	cfg := r.scanCfg()
	cfg.SkipNames = walkSkipNames
	cfg.Visit = func(d *scan.Dir) scan.Decision {
		anc, _ := d.Inherit.(*detect.Anc)
		hs, child := e.matcher.Examine(d.Path, d.Entries, anc)
		dec := scan.Decision{Child: child}
		if len(hs) > 0 {
			mu.Lock()
			hits = append(hits, hs...)
			mu.Unlock()
			dec.Skip = map[string]bool{}
			for _, h := range hs {
				dec.Skip[strings.ToLower(h.Name)] = true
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
		if defaultMode && k == homeKey {
			if dec.Skip == nil {
				dec.Skip = map[string]bool{}
			}
			for _, en := range d.Entries {
				if en.Dir && (strings.HasPrefix(en.Name, ".") || strings.EqualFold(en.Name, "scoop")) {
					dec.Skip[strings.ToLower(en.Name)] = true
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
			if ageSkipNames[strings.ToLower(filepath.Base(path))] {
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
