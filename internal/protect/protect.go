// Package protect is the last gate before the output. It tells if a path is Protected. A Protected path is
// never a candidate. The candidate pipeline calls Guard.Check in one place, and no code can skip it.
package protect

import (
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
	// FromFinder is an empty folder or a broken shortcut. It can be inside a folder of user work, because it has no
	// work of the user. All the other rules apply.
	FromFinder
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

// Guard checks paths against the Protected list of DESIGN.md section 3 and section 13.9. It takes its folders
// from the folder sets of the environment and its path style from the system of the environment, so a test on
// one host can make a guard for another system.
type Guard struct {
	st       env.Style
	exact    []string // keys of folders that are Protected themselves
	trees    []string // keys of folders that are Protected with all that they hold
	allowed  []string // keys of exceptions inside a tree: the rule "system" does not protect them
	private  []string // keys of folders with private data, Protected with all that they hold
	userWork []string // keys of the folders of user work
	own      string
	// reviewOnly has keys of folders that can be offered only as review.
	reviewOnly []string
}

// New makes the guard for an environment.
func New(e env.Env) *Guard {
	st := env.StyleOf(e.OS())
	g := &Guard{st: st}
	keys := func(s env.Set) []string {
		var out []string
		for _, p := range e.Folders(s) {
			if p != "" {
				out = append(out, st.Key(p))
			}
		}
		return out
	}
	g.exact = keys(env.SetRoots)
	g.trees = keys(env.SetSystem)
	g.allowed = keys(env.SetAllowed)
	g.private = keys(env.SetPrivate)
	g.userWork = keys(env.SetUserWork)
	g.reviewOnly = keys(env.SetReviewOnly)
	if p := e.Folder(env.DataDir); p != "" {
		g.own = st.Key(p)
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

// vmFolderSuffixes end the name of a folder that holds a virtual machine (vm_disk).
var vmFolderSuffixes = []string{".vmwarevm", ".pvm", ".utm", ".sparsebundle", ".sparseimage"}

// libraryFolderSuffixes end the name of a library of the user (user_work).
var libraryFolderSuffixes = []string{".photoslibrary", ".musiclibrary", ".tvlibrary", ".imovielibrary", ".fcpbundle"}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if env.MatchFold(p, name) {
			return true
		}
	}
	return false
}

// hasSuffix tells if a lower case name ends with one of the lower case suffixes.
func hasSuffix(name string, suffixes []string) bool {
	for _, s := range suffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// isTrashName tells if a lower case name is a trash folder: .trash, .trashes, .trash-<number> or $recycle.bin.
func isTrashName(name string) bool {
	switch name {
	case ".trash", ".trashes", "$recycle.bin":
		return true
	}
	n, ok := strings.CutPrefix(name, ".trash-")
	if !ok || n == "" {
		return false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// within tells if the key k is at or below one of the keys.
func (g *Guard) within(k string, keys []string) bool {
	for _, r := range keys {
		if g.st.Within(k, r) {
			return true
		}
	}
	return false
}

// ReviewOnly tells if a path is at or below a folder that can be offered only as review.
func (g *Guard) ReviewOnly(path string) bool {
	return g.within(g.st.Key(path), g.reviewOnly)
}

// Check tells if a path is Protected.
func (g *Guard) Check(path string, o Origin, c Content) Result {
	if o != FromRule && o != FromProject && o != FromFinder {
		return Result{true, WhyBadOrigin}
	}
	st := g.st
	k := st.Key(path)
	if st.IsRoot(k) {
		return Result{true, WhyRoot}
	}
	for _, r := range g.exact {
		if k == r {
			return Result{true, WhyRoot}
		}
	}
	// A folder of the set allowed (for example /var/tmp) is an exception inside a system folder. The other rules
	// still apply to it.
	if !g.within(k, g.allowed) && g.within(k, g.trees) {
		return Result{true, WhySystem}
	}
	if g.within(k, g.private) {
		return Result{true, WhySecret}
	}
	if g.own != "" && st.Within(k, g.own) {
		return Result{true, WhyOwnData}
	}
	for _, r := range g.userWork {
		if k == r {
			return Result{true, WhyUserWork}
		}
		if st.Strictly(k, r) && o == FromRule {
			return Result{true, WhyUserWork}
		}
	}
	// A folder that holds a Protected folder is Protected too, so a parent is never offered.
	for _, group := range [][]string{g.exact, g.trees, g.private, g.userWork} {
		for _, r := range group {
			if st.Strictly(r, k) {
				return Result{true, WhyContains}
			}
		}
	}
	if g.own != "" && st.Strictly(g.own, k) {
		return Result{true, WhyContains}
	}
	for _, r := range g.reviewOnly {
		if st.Strictly(r, k) {
			return Result{true, WhyContains}
		}
	}
	if why := checkNames(lowerAll(st.Segments(k))); why != "" {
		return Result{true, why}
	}
	if o == FromRule && c.Secrets > 0 {
		return Result{true, WhySecretIn}
	}
	if c.VMDisks > 0 || scan.IsVMDiskName(st.Base(k)) {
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
		case isTrashName(s):
			return WhySystem
		case hasSuffix(s, vmFolderSuffixes):
			return WhyVMDisk
		case hasSuffix(s, libraryFolderSuffixes):
			return WhyUserWork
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

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}
