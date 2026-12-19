// Package protect is the last gate before the output. It tells if a path is Protected. A Protected path is
// never a candidate. The candidate pipeline calls Guard.Check in one place, and no code can skip it.
package protect

import (
	"path/filepath"
	"strings"

	"ravager/internal/env"
	"ravager/internal/scan"
)

// Origin tells where a candidate came from.
type Origin int

const (
	// FromRule is a candidate from a rule of the pack: the strict check.
	FromRule Origin = iota
	// FromProject is a regenerable folder of a project detector. It can be inside a folder of user work.
	FromProject
)

// Why codes.
const (
	WhyRoot      = "root"
	WhySystem    = "system"
	WhyUserWork  = "user_work"
	WhyContains  = "contains_protected"
	WhySecret    = "secret"
	WhyGameSave  = "game_save"
	WhyVMDisk    = "vm_disk"
	WhyGit       = "git"
	WhyAIConfig  = "ai_config"
	WhyOwnData   = "own_data"
	WhySecretIn  = "contains_secret"
	WhyBadOrigin = "unknown_origin"
)

// Result is the answer of the check.
type Result struct {
	Protected bool
	Why       string
}

// Content tells what a candidate folder holds. It comes from the record of the scanner.
type Content struct {
	VMDisks int64 // the number of virtual machine disk files in the tree
	Secrets int64 // the number of files and folders with a secret name in the tree
}

// Guard checks paths against the Protected list of DESIGN.md section 3.
type Guard struct {
	exact    []string // keys of folders that are Protected themselves
	trees    []string // keys of folders that are Protected with all that they hold
	userWork []string // keys of the folders of user work
	own      string
	// reviewOnly has keys of folders that can be offered only as review.
	reviewOnly []string
}

// New makes the guard for an environment.
func New(e env.Env) *Guard {
	g := &Guard{}
	add := func(dst *[]string, k env.Known) {
		if p := e.Folder(k); p != "" {
			*dst = append(*dst, env.Key(p))
		}
	}
	for _, k := range []env.Known{env.Home, env.AppData, env.LocalAppData, env.ProgramData, env.Downloads, env.LocalLow} {
		add(&g.exact, k)
	}
	for _, k := range []env.Known{env.SystemRoot, env.ProgramFiles, env.ProgramFilesX86} {
		add(&g.trees, k)
	}
	for _, k := range env.UserWork {
		add(&g.userWork, k)
	}
	if p := e.Folder(env.DataDir); p != "" {
		g.own = env.Key(p)
	}
	// The virtual environments of Poetry are inside its cache folder.
	if p := e.Folder(env.LocalAppData); p != "" {
		g.reviewOnly = append(g.reviewOnly, env.Key(p+`\pypoetry\Cache\virtualenvs`))
	}
	return g
}

var gameSaveNames = []string{"saved games", "my games", "savedgames", "savegames"}

var aiRoots = []string{".claude", ".codex", ".gemini", ".cursor", ".continue", ".aider*", ".ollama"}

// aiStateNames are names that are Protected at any depth below an AI root: credentials, memory and state.
var aiStateNames = []string{"config.toml", "auth.lock", "cap_sid", ".sandbox-secrets", "installation_id",
	"memories", "memories_*", "*.sqlite", "*.sqlite-*"}

var aiFiles = []string{"claude.md", "agents.md", "gemini.md", ".claude.json", "settings.json", "settings.local.json",
	".credentials.json", "credentials.json", "auth.json"}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if env.MatchFold(p, name) {
			return true
		}
	}
	return false
}

// ReviewOnly tells if a path is at or below a folder that can be offered only as review.
func (g *Guard) ReviewOnly(path string) bool {
	k := env.Key(path)
	for _, r := range g.reviewOnly {
		if k == r || env.Strictly(k, r) {
			return true
		}
	}
	return false
}

// Check tells if a path is Protected.
func (g *Guard) Check(path string, o Origin, c Content) Result {
	if o != FromRule && o != FromProject {
		return Result{true, WhyBadOrigin}
	}
	k := env.Key(path)
	if isDriveRoot(k) {
		return Result{true, WhyRoot}
	}
	for _, r := range g.exact {
		if k == r {
			return Result{true, WhyRoot}
		}
	}
	for _, r := range g.trees {
		if k == r || env.Strictly(k, r) {
			return Result{true, WhySystem}
		}
	}
	if g.own != "" && (k == g.own || env.Strictly(k, g.own)) {
		return Result{true, WhyOwnData}
	}
	for _, r := range g.userWork {
		if k == r {
			return Result{true, WhyUserWork}
		}
		if env.Strictly(k, r) && o != FromProject {
			return Result{true, WhyUserWork}
		}
	}
	// A folder that holds a Protected folder is Protected too, so a parent is never offered.
	for _, group := range [][]string{g.exact, g.trees, g.userWork} {
		for _, r := range group {
			if env.Strictly(r, k) {
				return Result{true, WhyContains}
			}
		}
	}
	if g.own != "" && env.Strictly(g.own, k) {
		return Result{true, WhyContains}
	}
	for _, r := range g.reviewOnly {
		if env.Strictly(r, k) {
			return Result{true, WhyContains}
		}
	}
	if why := checkNames(lowerAll(env.Segments(k))); why != "" {
		return Result{true, why}
	}
	if o == FromRule && c.Secrets > 0 {
		return Result{true, WhySecretIn}
	}
	if c.VMDisks > 0 || scan.IsVMDiskName(filepath.Base(k)) {
		return Result{true, WhyVMDisk}
	}
	return Result{}
}

// checkNames checks the names in a path. It works on lower case segments.
func checkNames(segs []string) string {
	aiAt := -1
	for i, s := range segs {
		switch {
		case s == ".git":
			return WhyGit
		case scan.IsSecretName(s):
			return WhySecret
		case matchAny(gameSaveNames, s):
			return WhyGameSave
		}
		if aiAt < 0 && matchAny(aiRoots, s) {
			aiAt = i
		}
	}
	if n := len(segs); n > 0 {
		last := segs[n-1]
		if matchAny(aiFiles, last) && (aiAt >= 0 || last == ".claude.json" || last == "claude.md" || last == "agents.md" || last == "gemini.md") {
			return WhyAIConfig
		}
		if aiAt == n-1 {
			return WhyAIConfig
		}
		if aiAt >= 0 {
			for _, s := range segs[aiAt+1:] {
				if s == "memory" || matchAny(aiStateNames, s) {
					return WhyAIConfig
				}
			}
			if n-2 == aiAt && strings.HasSuffix(last, ".json") {
				return WhyAIConfig
			}
		}
	}
	return ""
}

func isDriveRoot(key string) bool {
	vol := filepath.VolumeName(key)
	return vol != "" && (key == vol || key == vol+`\`)
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}
