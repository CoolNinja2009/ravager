// Package rules loads the rule pack (YAML, embedded in the program), checks it, and finds the folders that
// the rules name. A pack that breaks a check is refused as a whole.
package rules

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"ravager/internal/env"
	"ravager/internal/protect"
)

//go:embed pack/*.yaml pack/checks.txt
var embedded embed.FS

// Categories that a rule can have.
var Categories = []string{"build", "shader", "appcache", "pkgcache", "ai", "orphan", "leftover", "stale", "empty", "shortcut", "unknown"}

// Rule is a known location of a regenerable or unused item.
type Rule struct {
	ID          string `yaml:"id"`
	App         string `yaml:"app"`
	Category    string `yaml:"category"`
	Group       string `yaml:"group"`
	Regenerable bool   `yaml:"regenerable"`
	MinAgeDays  int    `yaml:"min_age_days"`
	Note        string `yaml:"note"`
	// Level is the optional clean level (surface, mid, deep, extreme or all). Without it, the category gives
	// the level (DefaultLevel).
	Level string `yaml:"level"`
	// PathSpec, RunningSpec and SourceSpec are the keys paths, running and source as the file has them: for
	// all systems or for each system (DESIGN.md section 13.5). The loader fills Paths, Running and Source from
	// them for the system of the environment.
	PathSpec    PerSystem[[]string] `yaml:"paths"`
	RunningSpec PerSystem[[]string] `yaml:"running"`
	SourceSpec  PerSystem[string]   `yaml:"source"`
	// Proof lists names (wildcards allowed) of files or folders. One of them must be directly in the matched
	// folder, or the folder is not a candidate (why no_proof).
	Proof StringList `yaml:"proof"`
	// Packages is true for a cache of packages of other people. The content check for secret names does not
	// run for such a rule, because a package can have a name such as cookies-1.0. Only the embedded pack can
	// set it.
	Packages bool `yaml:"packages"`
	// Links is true for a folder that can share files with other folders through hard links (a package store).
	// The measure then opens each file for its attributes and puts the files with a link outside the folder in
	// the field shared, not in the size.
	Links bool `yaml:"links"`
	// RunningApp is true when the folder above the matched folder has the name of the app (Electron apps). A
	// process with that name blocks the candidate.
	RunningApp bool `yaml:"running_app"`
	// Late is true for a rule that works after the built-in detectors (a general rule for log folders). Such a rule
	// does not show that an app is known: a folder with only a late match can still be an orphan, and the orphan
	// is then the item.
	Late bool `yaml:"late"`

	// Paths are the paths of the system of the environment, with the variables as the file has them.
	Paths []string `yaml:"-"`
	// Running are the process names of that system.
	Running []string `yaml:"-"`
	// Source is the source of that system: an https URL of a primary source, or "test:<check-id>" (a row of
	// docs/checks.md).
	Source string `yaml:"-"`
	// Patterns are the Paths with the variables expanded. The loader fills them.
	Patterns []string `yaml:"-"`
}

// Project is a project detector. See DESIGN.md section 6.
type Project struct {
	ID       string     `yaml:"id"`
	App      string     `yaml:"app"`
	Marker   StringList `yaml:"marker"`
	Dirs     []string   `yaml:"dirs"`
	Deep     []string   `yaml:"deep"`
	Proof    string     `yaml:"proof"`
	Under    string     `yaml:"under"`
	Category string     `yaml:"category"`
	Group    string     `yaml:"group"`
	Note     string     `yaml:"note"`
	Source   string     `yaml:"source"`
	// Level has the same meaning as in a rule.
	Level string `yaml:"level"`
	// Links has the same meaning as in a rule.
	Links bool `yaml:"links"`
}

// StringList reads a YAML text or a list of texts.
type StringList []string

// UnmarshalYAML accepts one scalar or a sequence.
func (s *StringList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*s = StringList{n.Value}
		return nil
	case yaml.SequenceNode:
		var l []string
		if err := n.Decode(&l); err != nil {
			return err
		}
		*s = l
		return nil
	}
	return fmt.Errorf("line %d: expected a text or a list of texts", n.Line)
}

// Pack is a set of rules and detectors with a version.
type Pack struct {
	Version string
	// Rules are the rules that are active on the system of the environment.
	Rules    []Rule
	Projects []Project
	// inactive has the ids of the rules that have no path for the system of the environment. The pack keeps
	// them to refuse a duplicate id.
	inactive map[string]bool
}

type file struct {
	Version  string    `yaml:"version"`
	Rules    []Rule    `yaml:"rules"`
	Projects []Project `yaml:"projects"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var versionPattern = regexp.MustCompile(`^\d{4}\.\d{2}\.\d+$`)
var varPattern = regexp.MustCompile(`%([^%]+)%`)

// Loader loads packs. It needs the environment (for the variables) and the guard (for the Protected check).
type Loader struct {
	Env   env.Env
	Guard *protect.Guard
}

// LoadEmbedded loads the pack that is inside the program.
func (l Loader) LoadEmbedded() (*Pack, error) {
	checks, err := ReadChecks(embedded, "pack/checks.txt")
	if err != nil {
		return nil, err
	}
	return l.load(embedded, "pack", true, &strict{checks: checks})
}

// strict tells the loader to require the key source. checks has the ids that "test:" can name.
type strict struct{ checks map[string]bool }

// ReadChecks reads a list of check ids: one id on each line. A line that starts with # is a comment.
func ReadChecks(fsys fs.FS, name string) (map[string]bool, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !idPattern.MatchString(line) {
			return nil, fmt.Errorf("rules: %s: %q is not a check id", name, line)
		}
		out[line] = true
	}
	return out, nil
}

var sourcePattern = regexp.MustCompile(`^(https://[^\s/]+\S*|test:[a-z0-9][a-z0-9-]*)$`)

func (st *strict) checkSource(src string) error {
	if src == "" {
		return errors.New("source is missing")
	}
	if !sourcePattern.MatchString(src) {
		return fmt.Errorf("source %q must be an https URL or test:<check-id>", src)
	}
	if id, ok := strings.CutPrefix(src, "test:"); ok && !st.checks[id] {
		return fmt.Errorf("source %q: the check %q is not in checks.txt", src, id)
	}
	return nil
}

// LoadFS loads all .yaml files of a folder. When needVersion is true, each file must have the same version.
func (l Loader) LoadFS(fsys fs.FS, dir string, needVersion bool) (*Pack, error) {
	return l.load(fsys, dir, needVersion, nil)
}

func (l Loader) load(fsys fs.FS, dir string, needVersion bool, st *strict) (*Pack, error) {
	names, err := fs.Glob(fsys, dir+"/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("rules: no .yaml file in %s", dir)
	}
	p := &Pack{}
	for _, n := range names {
		data, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		one, err := l.parse(data, needVersion, st)
		if err != nil {
			return nil, fmt.Errorf("rules: %s: %w", n, err)
		}
		if err := p.Merge(one); err != nil {
			return nil, fmt.Errorf("rules: %s: %w", n, err)
		}
	}
	if err := p.checkRefs(); err != nil {
		return nil, err
	}
	return p, nil
}

// Parse reads one YAML document and checks all its rules.
func (l Loader) Parse(data []byte, needVersion bool) (*Pack, error) {
	return l.parse(data, needVersion, nil)
}

func (l Loader) parse(data []byte, needVersion bool, st *strict) (*Pack, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if needVersion || f.Version != "" {
		if !versionPattern.MatchString(f.Version) {
			return nil, fmt.Errorf("version %q is not in the form YYYY.MM.N", f.Version)
		}
	}
	p := &Pack{Version: f.Version, Projects: f.Projects}
	host := l.Env.OS()
	cx := newCheckCtx(l)
	ids := map[string]bool{}
	for i := range f.Rules {
		r := &f.Rules[i]
		if err := l.checkRule(cx, r, st != nil); err != nil {
			return nil, fmt.Errorf("rule %q: %w", r.ID, err)
		}
		if st != nil {
			for _, os := range r.ruleSystems(host) {
				if err := st.checkSource(r.sourceFor(os)); err != nil {
					return nil, fmt.Errorf("rule %q: system %s: %w", r.ID, os, err)
				}
			}
		} else if r.Packages {
			return nil, fmt.Errorf("rule %q: only the embedded pack can set packages", r.ID)
		}
		if ids[r.ID] {
			return nil, fmt.Errorf("duplicate id %q", r.ID)
		}
		ids[r.ID] = true
		if len(r.pathsFor(host, host)) == 0 {
			if p.inactive == nil {
				p.inactive = map[string]bool{}
			}
			p.inactive[r.ID] = true
			continue
		}
		p.Rules = append(p.Rules, *r)
	}
	for i := range p.Projects {
		d := &p.Projects[i]
		if err := l.checkProject(cx, d); err != nil {
			return nil, fmt.Errorf("project %q: %w", d.ID, err)
		}
		if st != nil {
			if err := st.checkSource(d.Source); err != nil {
				return nil, fmt.Errorf("project %q: %w", d.ID, err)
			}
		}
		if ids[d.ID] {
			return nil, fmt.Errorf("duplicate id %q", d.ID)
		}
		ids[d.ID] = true
	}
	return p, nil
}

// Merge adds the rules of o to p. It refuses a duplicate id and a different version.
func (p *Pack) Merge(o *Pack) error {
	if o.Version != "" {
		if p.Version != "" && p.Version != o.Version {
			return fmt.Errorf("version %s differs from version %s", o.Version, p.Version)
		}
		p.Version = o.Version
	}
	seen := map[string]bool{}
	for id := range p.inactive {
		seen[id] = true
	}
	for _, r := range p.Rules {
		seen[r.ID] = true
	}
	for _, d := range p.Projects {
		seen[d.ID] = true
	}
	for id := range o.inactive {
		if seen[id] {
			return fmt.Errorf("duplicate id %q", id)
		}
		seen[id] = true
	}
	for _, r := range o.Rules {
		if seen[r.ID] {
			return fmt.Errorf("duplicate id %q", r.ID)
		}
		seen[r.ID] = true
	}
	for _, d := range o.Projects {
		if seen[d.ID] {
			return fmt.Errorf("duplicate id %q", d.ID)
		}
		seen[d.ID] = true
	}
	if len(o.inactive) > 0 && p.inactive == nil {
		p.inactive = map[string]bool{}
	}
	for id := range o.inactive {
		p.inactive[id] = true
	}
	p.Rules = append(p.Rules, o.Rules...)
	p.Projects = append(p.Projects, o.Projects...)
	return p.checkRefs()
}

// checkRefs checks that each "under" names a project of the pack, and that the pack has at most 64 projects.
func (p *Pack) checkRefs() error {
	if len(p.Projects) > 64 {
		return errors.New("a pack can have at most 64 project detectors")
	}
	ids := map[string]bool{}
	for _, d := range p.Projects {
		ids[d.ID] = true
	}
	for _, d := range p.Projects {
		if d.Under != "" && !ids[d.Under] {
			return fmt.Errorf("project %q: under %q is not a project of the pack", d.ID, d.Under)
		}
	}
	return nil
}

// LoadUser loads the user files rules.d\*.yaml of the data folder and adds them to p. A bad file is not
// loaded. The returned errors name the files. A user rule can never make a Protected path a candidate,
// because the same checks run on it.
func (l Loader) LoadUser(p *Pack) []error {
	dir := l.Env.Folder(env.DataDir)
	if dir == "" {
		return nil
	}
	st := env.StyleOf(l.Env.OS())
	dir = st.Join(dir, "rules.d")
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	names, _ := fs.Glob(os.DirFS(dir), "*.yaml")
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		data, err := os.ReadFile(st.Join(dir, n))
		if err != nil {
			errs = append(errs, fmt.Errorf("rules: %s: %w", n, err))
			continue
		}
		one, err := l.Parse(data, false)
		if err == nil {
			one.Version = ""
			err = p.Merge(one)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("rules: %s: %w", n, err))
		}
	}
	return errs
}

// checkCtx has, for each system, the environment, the guard and the path style that the checks use. The system
// of the loader uses the environment and the guard of the loader. Another system uses a sample environment
// (env.NewFakeOS), so a test on one host checks the paths of the other systems.
type checkCtx struct {
	l     Loader
	cache map[env.OS]*sysCheck
}

type sysCheck struct {
	os    env.OS
	env   env.Env
	guard *protect.Guard
	st    env.Style
}

func newCheckCtx(l Loader) *checkCtx { return &checkCtx{l: l, cache: map[env.OS]*sysCheck{}} }

// sample is the root of the sample environment of a system. A path of Windows needs a drive.
func sampleRoot(os env.OS) string {
	if os == env.Windows {
		return "C:"
	}
	return ""
}

func (c *checkCtx) system(os env.OS) *sysCheck {
	if s, ok := c.cache[os]; ok {
		return s
	}
	s := &sysCheck{os: os, st: env.StyleOf(os)}
	if os == c.l.Env.OS() {
		s.env, s.guard = c.l.Env, c.l.Guard
	} else {
		f := env.NewFakeOS(os, sampleRoot(os))
		s.env, s.guard = f, protect.New(f)
	}
	c.cache[os] = s
	return s
}

// checkRule checks a rule for each system that it names. embedded is true for the embedded pack: it must use
// the map of systems for paths. When the check passes, the rule has the paths, the process names and the source
// of the system of the environment.
func (l Loader) checkRule(cx *checkCtx, r *Rule, embedded bool) error {
	host := l.Env.OS()
	if !idPattern.MatchString(r.ID) {
		return errors.New("the id must have lower case letters, digits and dashes")
	}
	if r.App == "" {
		return errors.New("app is missing")
	}
	if !oneOf(r.Category, Categories) {
		return fmt.Errorf("unknown category %q", r.Category)
	}
	if r.Group != "safe" && r.Group != "review" {
		return fmt.Errorf("the group must be safe or review, not %q", r.Group)
	}
	if r.Group == "safe" && !r.Regenerable {
		return errors.New("a safe rule must have regenerable: true")
	}
	if r.MinAgeDays < 0 {
		return errors.New("min_age_days is negative")
	}
	if err := checkLevel(r.Level); err != nil {
		return err
	}
	if embedded && r.PathSpec.HasPlain {
		return errors.New("paths of the embedded pack must name the systems (windows, darwin, linux or unix)")
	}
	for _, c := range []struct {
		key string
		err error
	}{{"paths", r.PathSpec.Conflict()}, {"running", r.RunningSpec.Conflict()}, {"source", r.SourceSpec.Conflict()}} {
		if c.err != nil {
			return fmt.Errorf("%s: %w", c.key, c.err)
		}
	}
	active := r.ruleSystems(host)
	if len(active) == 0 {
		return errors.New("a rule needs at least one path")
	}
	for _, n := range r.Proof {
		if !env.ValidName(n) || strings.Contains(n, "**") {
			return fmt.Errorf("proof %q is not a plain name or a name with wildcards", n)
		}
	}
	r.Paths, r.Running, r.Source, r.Patterns = nil, nil, "", nil
	for _, os := range active {
		sc := cx.system(os)
		raw := r.pathsFor(os, host)
		var pats []string
		for _, one := range raw {
			if os != env.Windows && strings.Contains(one, `\`) {
				return fmt.Errorf("system %s: path %q: a path of this system must not have a backslash", os, one)
			}
			list, err := expandAll(sc.env, one)
			if err != nil {
				return fmt.Errorf("system %s: path %q: %w", os, one, err)
			}
			for _, pat := range list {
				if err := checkPattern(sc, pat, r.Group == "safe"); err != nil {
					return fmt.Errorf("system %s: path %q: %w", os, one, err)
				}
				pats = append(pats, pat)
			}
		}
		if os == host {
			r.Paths = append([]string{}, raw...)
			r.Patterns = pats
			r.Running = append([]string{}, r.runningFor(os)...)
			r.Source = r.sourceFor(os)
		}
	}
	return nil
}

// steamVar is the one variable with more than one value: the library folders of Steam (env.SetSteam).
const steamVar = "%STEAM_LIBRARY%"

// expandAll is expand for a path that can name each library folder of Steam. A PC with no library gives no path.
func expandAll(e env.Env, raw string) ([]string, error) {
	rest, ok := strings.CutPrefix(raw, steamVar)
	if !ok {
		p, err := expand(e, raw)
		return []string{p}, err
	}
	if strings.Contains(rest, "%") {
		return nil, errors.New("a path with " + steamVar + " cannot have another variable")
	}
	var out []string
	for _, lib := range e.Folders(env.SetSteam) {
		out = append(out, lib+rest)
	}
	return out, nil
}

// expand replaces %VARIABLES% in a path. The value of a variable comes from Env.Var.
func expand(e env.Env, raw string) (string, error) {
	var bad string
	out := varPattern.ReplaceAllStringFunc(raw, func(m string) string {
		v := e.Var(m[1 : len(m)-1])
		if v == "" {
			bad = m
		}
		return v
	})
	if bad != "" {
		return "", fmt.Errorf("the variable %s has no value", bad)
	}
	if strings.Contains(out, "%") {
		return "", errors.New("a % sign is left after the variables are expanded")
	}
	return out, nil
}

// checkPattern checks an expanded path pattern with the style and the guard of one system.
func checkPattern(sc *sysCheck, pat string, safe bool) error {
	st := sc.st
	if !st.IsAbs(pat) {
		return errors.New("the path is not absolute")
	}
	if strings.Contains(pat, "**") {
		return errors.New("** is not allowed")
	}
	segs := st.Segments(pat)
	if len(segs) == 0 {
		return errors.New("the path is a drive root")
	}
	for _, s := range segs {
		if s == ".." || s == "." {
			return errors.New("the path has . or ..")
		}
	}
	// Check the pattern with a plain name in the place of each wildcard segment.
	probe := st.Volume(pat)
	for _, s := range segs {
		if env.HasWild(s) {
			s = "x"
		}
		probe += st.Sep() + s
	}
	if r := sc.guard.Check(probe, protect.FromRule, protect.Content{}); r.Protected {
		return fmt.Errorf("the path is Protected (%s)", r.Why)
	}
	if safe && sc.guard.ReviewOnly(probe) {
		return errors.New("the path can be offered only as review, so the group cannot be safe")
	}
	return nil
}

func (l Loader) checkProject(cx *checkCtx, d *Project) error {
	if !idPattern.MatchString(d.ID) {
		return errors.New("the id must have lower case letters, digits and dashes")
	}
	if len(d.Marker) == 0 {
		return errors.New("marker is missing")
	}
	if len(d.Dirs) == 0 && len(d.Deep) == 0 {
		return errors.New("a detector needs dirs or deep")
	}
	if d.App == "" {
		d.App = d.ID
	}
	if d.Group == "" {
		d.Group = "safe"
	}
	if d.Group != "safe" && d.Group != "review" {
		return fmt.Errorf("the group must be safe or review, not %q", d.Group)
	}
	if !oneOf(d.Category, Categories) {
		return fmt.Errorf("unknown category %q", d.Category)
	}
	if err := checkLevel(d.Level); err != nil {
		return err
	}
	names := append(append(append([]string{}, d.Marker...), d.Dirs...), d.Deep...)
	if d.Proof != "" {
		names = append(names, d.Proof)
	}
	for _, n := range names {
		if !env.ValidName(n) || strings.Contains(n, "**") {
			return fmt.Errorf("%q is not a plain name or a name with wildcards", n)
		}
	}
	// The detectors are the same on the three systems, so each system checks the folder names.
	for _, os := range systems {
		sc := cx.system(os)
		for _, n := range append(append([]string{}, d.Dirs...), d.Deep...) {
			name := strings.ReplaceAll(strings.ReplaceAll(n, "*", "x"), "?", "x")
			probe := sc.st.Join(sc.st.Join(sc.env.Folder(env.Home), "x"), name)
			if r := sc.guard.Check(probe, protect.FromProject, protect.Content{}); r.Protected {
				return fmt.Errorf("system %s: the folder name %q is Protected (%s)", os, n, r.Why)
			}
		}
	}
	return nil
}

func oneOf(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
